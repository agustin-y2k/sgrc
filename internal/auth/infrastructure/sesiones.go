package infrastructure

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/agustin-y2k/sgrc/internal/auth/application"
	"github.com/agustin-y2k/sgrc/internal/shared/audit"
	"github.com/agustin-y2k/sgrc/internal/shared/autorizacion"
	"github.com/agustin-y2k/sgrc/internal/shared/middleware"
	"github.com/agustin-y2k/sgrc/internal/shared/pgtransaccion"
	"github.com/agustin-y2k/sgrc/internal/shared/trazabilidad"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Sólo esta implementación conoce PostgreSQL. La capa HTTP y el middleware
// dependen de contratos, no de conexiones o tablas.
type GestionSesiones struct {
	seguridad       audit.RegistroSeguridad
	pool            *pgxpool.Pool
	secret          []byte
	NombreCookie    string
	RelyingPartyID  string
	Segura          bool
	Idle, IdleAdmin time.Duration
}

func (g *GestionSesiones) ConSeguridad(registro audit.RegistroSeguridad) *GestionSesiones {
	g.seguridad = registro
	return g
}

func NuevaGestionSesiones(pool *pgxpool.Pool, secret []byte, origen string) (*GestionSesiones, error) {
	u, err := url.Parse(origen)
	if err != nil {
		return nil, errors.New("FRONTEND_ORIGIN inválido")
	}
	segura := u.Scheme == "https"
	ip := net.ParseIP(u.Hostname())
	httpLocal := u.Scheme == "http" && (u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback()))
	if !segura && !httpLocal {
		return nil, errors.New("las sesiones de navegador requieren HTTPS; HTTP sólo está permitido en loopback local")
	}
	nombre := "__Host-sgrc_session"
	if !segura {
		nombre = "sgrc_session_local"
	}
	return &GestionSesiones{pool: pool, secret: secret, NombreCookie: nombre, RelyingPartyID: u.Hostname(), Segura: segura, Idle: 30 * time.Minute, IdleAdmin: 15 * time.Minute}, nil
}

func hashSesion(token string) []byte { h := sha256.Sum256([]byte(token)); return h[:] }

func (g *GestionSesiones) TokenCSRF(token string) string {
	h := hmac.New(sha256.New, g.secret)
	_, _ = h.Write([]byte("csrf:sgrc:" + token))
	return "csrf." + base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

func (g *GestionSesiones) Validar(ctx context.Context, token string) (*middleware.Claims, error) {
	if !strings.HasPrefix(token, "s1.") || len(token) != 46 {
		return nil, middleware.ErrSesionNoVigente
	}
	claims := &middleware.Claims{}
	var creada, vence time.Time
	err := pgtransaccion.Con(ctx, g.pool).QueryRow(ctx, `UPDATE public.sesion s SET ultimo_uso=now() FROM public.usuario u
	 WHERE s.token_hash=$1 AND u.id=s.usuario_id AND s.revocada_en IS NULL AND s.vence_en>now()
	 AND s.ultimo_uso>now()-make_interval(secs => CASE WHEN u.rol IN ('ADMIN','OPERADOR','AUDITOR') THEN $2::double precision ELSE $3::double precision END)
	 AND (u.rol NOT IN ('ADMIN','OPERADOR','AUDITOR') OR s.creada_en>now()-interval '8 hours')
	 RETURNING s.usuario_id::text,s.version_sesion,s.debe_cambiar_password,s.recordarme,s.creada_en,s.vence_en,s.id::text,
 CASE WHEN s.mfa_recuperacion OR EXISTS(SELECT 1 FROM public.mfa_credencial c WHERE c.id=s.mfa_credencial_id AND c.usuario_id=s.usuario_id AND c.rp_id=$4)
      THEN s.mfa_verificada_en END,s.mfa_recuperacion`,
		hashSesion(token), g.IdleAdmin.Seconds(), g.Idle.Seconds(), g.RelyingPartyID).Scan(&claims.UserID, &claims.VersionSesion, &claims.DebeCambiarPassword, &claims.Recordarme, &creada, &vence, &claims.SesionID, &claims.MFAVerificadaEn, &claims.MFARecuperacion)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, middleware.ErrSesionNoVigente
	}
	if err != nil {
		return nil, err
	}
	claims.IssuedAt = jwt.NewNumericDate(creada)
	claims.ExpiresAt = jwt.NewNumericDate(vence)
	return claims, nil
}

// El JWT de application es un resultado interno: no sale al navegador. La
// credencial publicada es opaca y su hash se registra antes de responder.
func (g *GestionSesiones) Emitir(ctx context.Context, firmado, anterior string, reemplazo bool) (application.SesionEmitida, error) {
	c := &middleware.Claims{}
	t, err := jwt.ParseWithClaims(firmado, c, func(*jwt.Token) (any, error) { return g.secret, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil || !t.Valid {
		return application.SesionEmitida{}, errors.New("no se pudo emitir la sesión")
	}
	azar := make([]byte, 32)
	if _, err := rand.Read(azar); err != nil {
		return application.SesionEmitida{}, err
	}
	credencial := "s1." + base64.RawURLEncoding.EncodeToString(azar)
	ahora := time.Now().UTC()
	creada, vence := ahora, c.ExpiresAt.Time
	limite := 12 * time.Hour
	if c.Recordarme {
		limite = 7 * 24 * time.Hour
	}
	if autorizacion.RequiereMFA(c.Rol) {
		limite = 8 * time.Hour
		c.Recordarme = false
	}
	if tope := ahora.Add(limite); vence.After(tope) {
		vence = tope
	}
	err = pgtransaccion.EjecutarUnaVez(ctx, g.pool, func(ctx context.Context) error {
		q := pgtransaccion.Con(ctx, g.pool)
		if reemplazo {
			var usuario string
			var anteriorVence time.Time
			err := q.QueryRow(ctx, `SELECT usuario_id::text,creada_en,vence_en FROM public.sesion WHERE token_hash=$1 AND revocada_en IS NULL AND vence_en>now() FOR UPDATE`, hashSesion(anterior)).Scan(&usuario, &creada, &anteriorVence)
			if err != nil || usuario != c.UserID {
				return middleware.ErrSesionNoVigente
			}
			if vence.After(anteriorVence) {
				vence = anteriorVence
			}
		}
		consulta := `INSERT INTO public.sesion(token_hash,usuario_id,version_sesion,debe_cambiar_password,recordarme,creada_en,ultimo_uso,vence_en)
 SELECT $1,id,$3,$4,$5,$6,$7,$8 FROM public.usuario WHERE id=$2 AND estado='APROBADA' AND version_sesion=$3 RETURNING id::text`
		parametros := []any{hashSesion(credencial), c.UserID, c.VersionSesion, c.DebeCambiarPassword, c.Recordarme, creada, ahora, vence}
		if reemplazo {
			consulta = `UPDATE public.sesion s SET token_hash=$1,version_sesion=$3,debe_cambiar_password=$4,
 recordarme=$5,creada_en=$6,ultimo_uso=$7,vence_en=$8,
 mfa_verificada_en=NULL,mfa_credencial_id=NULL,mfa_recuperacion=false
 FROM public.usuario u WHERE s.token_hash=$9 AND s.usuario_id=$2 AND u.id=s.usuario_id
 AND s.revocada_en IS NULL AND s.vence_en>now() AND u.estado='APROBADA' AND u.version_sesion=$3 RETURNING s.id::text`
			parametros = append(parametros, hashSesion(anterior))
		}
		var sesionID string
		if err := q.QueryRow(ctx, consulta, parametros...).Scan(&sesionID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return middleware.ErrSesionNoVigente
			}
			return err
		}
		if anterior != "" {
			if _, err := q.Exec(ctx, `UPDATE public.sesion SET revocada_en=now() WHERE token_hash=$1 AND revocada_en IS NULL`, hashSesion(anterior)); err != nil {
				return err
			}
		}
		if _, err := q.Exec(ctx, `DELETE FROM public.sesion WHERE vence_en<now()-interval '7 days' OR revocada_en<now()-interval '7 days'`); err != nil {
			return err
		}
		if g.seguridad != nil {
			accion := audit.LoginAceptado
			if reemplazo {
				accion = audit.PasswordCambiada
			}
			return g.seguridad.RegistrarSeguridad(trazabilidad.ConSesion(ctx, sesionID), audit.EventoSeguridad{
				ActorID: c.UserID, Accion: accion, Resultado: audit.Exito, EntidadID: sesionID, Codigo: "sesion"})
		}
		return nil
	})
	if err != nil {
		return application.SesionEmitida{}, err
	}
	return application.SesionEmitida{Token: credencial, CSRF: g.TokenCSRF(credencial), Expira: vence, Recordarme: c.Recordarme}, nil
}

func (g *GestionSesiones) Revocar(ctx context.Context, token string) error {
	return pgtransaccion.EjecutarUnaVez(ctx, g.pool, func(ctx context.Context) error {
		var usuario, id string
		err := pgtransaccion.Con(ctx, g.pool).QueryRow(ctx, `SELECT usuario_id::text,id::text FROM sesion WHERE token_hash=$1 AND revocada_en IS NULL FOR UPDATE`, hashSesion(token)).Scan(&usuario, &id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return g.RevocarID(ctx, usuario, id)
	})
}

func (g *GestionSesiones) Listar(ctx context.Context, usuario, token string) ([]application.SesionPublica, error) {
	rows, err := pgtransaccion.Con(ctx, g.pool).Query(ctx, `SELECT s.id::text,s.creada_en,s.ultimo_uso,s.vence_en,s.token_hash=$2
 FROM public.sesion s JOIN public.usuario u ON u.id=s.usuario_id
 WHERE s.usuario_id=$1 AND s.revocada_en IS NULL AND s.vence_en>now()
 AND u.estado='APROBADA' AND s.version_sesion=u.version_sesion
 AND s.ultimo_uso>now()-make_interval(secs => CASE WHEN u.rol IN ('ADMIN','OPERADOR','AUDITOR') THEN $3::double precision ELSE $4::double precision END)
 AND (u.rol NOT IN ('ADMIN','OPERADOR','AUDITOR') OR s.creada_en>now()-interval '8 hours')
 ORDER BY s.creada_en DESC`, usuario, hashSesion(token), g.IdleAdmin.Seconds(), g.Idle.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	resultado := []application.SesionPublica{}
	for rows.Next() {
		var s application.SesionPublica
		if err := rows.Scan(&s.ID, &s.CreadaEn, &s.UltimoUso, &s.VenceEn, &s.Actual); err != nil {
			return nil, err
		}
		resultado = append(resultado, s)
	}
	return resultado, rows.Err()
}

func (g *GestionSesiones) RevocarID(ctx context.Context, usuario, id string) error {
	return pgtransaccion.EjecutarUnaVez(ctx, g.pool, func(ctx context.Context) error {
		tag, err := pgtransaccion.Con(ctx, g.pool).Exec(ctx, `UPDATE public.sesion SET revocada_en=now() WHERE usuario_id=$1 AND id=$2 AND revocada_en IS NULL`, usuario, id)
		if err != nil {
			return fmt.Errorf("revocando sesión: %w", err)
		}
		if tag.RowsAffected() != 0 && g.seguridad != nil {
			return g.seguridad.RegistrarSeguridad(ctx, audit.EventoSeguridad{ActorID: usuario, Accion: audit.SesionRevocada, Resultado: audit.Exito, EntidadID: id, Codigo: "sesion"})
		}
		return nil
	})
}
