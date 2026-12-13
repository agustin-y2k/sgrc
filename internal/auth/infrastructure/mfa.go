package infrastructure

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agustin-y2k/sgrc/internal/auth/application"
	"github.com/agustin-y2k/sgrc/internal/shared/autorizacion"
	"github.com/agustin-y2k/sgrc/internal/shared/middleware"
	"github.com/agustin-y2k/sgrc/internal/shared/pgtransaccion"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const vigenciaDesafioMFA = 3 * time.Minute

// GestionMFA es el adaptador PostgreSQL/WebAuthn. Las claves privadas nunca
// llegan al servidor: sólo se almacenan credenciales públicas y contadores.
type GestionMFA struct {
	pool     *pgxpool.Pool
	sesiones *GestionSesiones
	web      *webauthn.WebAuthn
	ahora    func() time.Time
}

var _ application.GestorMFA = (*GestionMFA)(nil)

func NuevaGestionMFA(pool *pgxpool.Pool, sesiones *GestionSesiones, origen string) (*GestionMFA, error) {
	u, err := url.Parse(origen)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("FRONTEND_ORIGIN debe identificar un único origen para MFA")
	}
	ip := net.ParseIP(u.Hostname())
	if ip != nil {
		return nil, errors.New("MFA requiere un nombre de dominio en FRONTEND_ORIGIN; para desarrollo usá http://localhost")
	}
	local := u.Scheme == "http" && u.Hostname() == "localhost"
	if u.Scheme != "https" && !local {
		return nil, errors.New("MFA requiere HTTPS; HTTP sólo está permitido en loopback")
	}
	if pool == nil || sesiones == nil {
		return nil, errors.New("MFA requiere persistencia y sesiones de servidor")
	}
	config := &webauthn.Config{
		RPID: u.Hostname(), RPDisplayName: "SGRC", RPOrigins: []string{u.Scheme + "://" + u.Host},
		RPAllowCrossOrigin: false, AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{UserVerification: protocol.VerificationRequired, ResidentKey: "preferred"},
		Timeouts: webauthn.TimeoutsConfig{
			Login:        webauthn.TimeoutConfig{Enforce: true, Timeout: vigenciaDesafioMFA},
			Registration: webauthn.TimeoutConfig{Enforce: true, Timeout: vigenciaDesafioMFA},
		},
	}
	web, err := webauthn.New(config)
	if err != nil {
		return nil, fmt.Errorf("configurando WebAuthn: %w", err)
	}
	return &GestionMFA{pool: pool, sesiones: sesiones, web: web, ahora: time.Now}, nil
}

type usuarioWebAuthn struct {
	id           []byte
	nombre       string
	credenciales []webauthn.Credential
}

func (u usuarioWebAuthn) WebAuthnID() []byte                         { return u.id }
func (u usuarioWebAuthn) WebAuthnName() string                       { return u.nombre }
func (u usuarioWebAuthn) WebAuthnDisplayName() string                { return u.nombre }
func (u usuarioWebAuthn) WebAuthnCredentials() []webauthn.Credential { return u.credenciales }

type sesionMFA struct {
	creada       time.Time
	verificada   *time.Time
	recuperacion bool
	iniciada     *time.Time
	rol          string
}

func (g *GestionMFA) bloquearSesion(ctx context.Context, ref application.ReferenciaSesion) (sesionMFA, error) {
	var s sesionMFA
	err := pgtransaccion.Con(ctx, g.pool).QueryRow(ctx, `SELECT s.creada_en,
 CASE WHEN s.mfa_recuperacion OR EXISTS(SELECT 1 FROM mfa_credencial c WHERE c.id=s.mfa_credencial_id AND c.usuario_id=u.id AND c.rp_id=$3)
      THEN s.mfa_verificada_en END,s.mfa_recuperacion,u.mfa_iniciada_en,u.rol
 FROM sesion s JOIN usuario u ON u.id=s.usuario_id
 WHERE s.id=$1 AND s.usuario_id=$2 AND s.revocada_en IS NULL AND s.vence_en>now()
 AND s.ultimo_uso>now()-interval '15 minutes' AND s.creada_en>now()-interval '8 hours'
 AND s.version_sesion=u.version_sesion AND u.estado='APROBADA' AND NOT s.debe_cambiar_password
 FOR UPDATE OF u,s`, ref.SesionID, ref.UsuarioID, g.web.Config.RPID).Scan(&s.creada, &s.verificada, &s.recuperacion, &s.iniciada, &s.rol)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, middleware.ErrSesionNoVigente
	}
	if err != nil {
		return s, err
	}
	if !autorizacion.RequiereMFA(s.rol) {
		return s, application.ErrMFAInvalida
	}
	return s, nil
}

func (g *GestionMFA) cargarUsuario(ctx context.Context, usuarioID string) (usuarioWebAuthn, error) {
	id, err := uuid.Parse(usuarioID)
	if err != nil {
		return usuarioWebAuthn{}, application.ErrMFAInvalida
	}
	u := usuarioWebAuthn{id: append([]byte(nil), id[:]...)}
	if err := pgtransaccion.Con(ctx, g.pool).QueryRow(ctx, `SELECT nombre||' '||apellido FROM usuario WHERE id=$1`, usuarioID).Scan(&u.nombre); err != nil {
		return u, err
	}
	rows, err := pgtransaccion.Con(ctx, g.pool).Query(ctx, `SELECT credential_id,datos,user_handle FROM mfa_credencial WHERE usuario_id=$1 AND rp_id=$2 ORDER BY id`, usuarioID, g.web.Config.RPID)
	if err != nil {
		return u, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, datos, handle []byte
		if err := rows.Scan(&id, &datos, &handle); err != nil {
			return u, err
		}
		var credencial webauthn.Credential
		if err := json.Unmarshal(datos, &credencial); err != nil || !bytes.Equal(credencial.ID, id) || !bytes.Equal(handle, u.id) {
			return u, errors.New("la credencial MFA almacenada no es válida")
		}
		u.credenciales = append(u.credenciales, credencial)
	}
	return u, rows.Err()
}

func (g *GestionMFA) Estado(ctx context.Context, ref application.ReferenciaSesion) (application.EstadoMFA, error) {
	estado := application.EstadoMFA{Credenciales: []application.CredencialMFA{}}
	var rol string
	var iniciada, verificada *time.Time
	err := g.pool.QueryRow(ctx, `SELECT u.rol,u.mfa_iniciada_en,
 CASE WHEN EXISTS(SELECT 1 FROM mfa_credencial c WHERE c.id=s.mfa_credencial_id AND c.usuario_id=u.id AND c.rp_id=$3)
      THEN s.mfa_verificada_en END,s.mfa_recuperacion
 FROM sesion s JOIN usuario u ON u.id=s.usuario_id
 WHERE s.id=$1 AND s.usuario_id=$2 AND s.revocada_en IS NULL AND s.vence_en>now()
 AND u.estado='APROBADA' AND u.version_sesion=s.version_sesion`, ref.SesionID, ref.UsuarioID, g.web.Config.RPID).Scan(&rol, &iniciada, &verificada, &estado.Recuperacion)
	if errors.Is(err, pgx.ErrNoRows) {
		return estado, middleware.ErrSesionNoVigente
	}
	if err != nil {
		return estado, err
	}
	estado.Requerida, estado.Configurada = autorizacion.RequiereMFA(rol), iniciada != nil
	estado.Verificada = middleware.MFAValidaEn(&middleware.Claims{SesionID: ref.SesionID, MFAVerificadaEn: verificada, MFARecuperacion: estado.Recuperacion}, g.ahora())
	estado.Reciente = middleware.MFARecienteEn(&middleware.Claims{SesionID: ref.SesionID, MFAVerificadaEn: verificada, MFARecuperacion: estado.Recuperacion}, g.ahora())
	if !estado.Requerida {
		return estado, nil
	}
	rows, err := g.pool.Query(ctx, `SELECT id::text,nombre,creada_en,ultimo_uso FROM mfa_credencial WHERE usuario_id=$1 ORDER BY creada_en,id`, ref.UsuarioID)
	if err != nil {
		return estado, err
	}
	defer rows.Close()
	for rows.Next() {
		var credencial application.CredencialMFA
		if err := rows.Scan(&credencial.ID, &credencial.Nombre, &credencial.CreadaEn, &credencial.UltimoUso); err != nil {
			return estado, err
		}
		estado.Credenciales = append(estado.Credenciales, credencial)
	}
	return estado, rows.Err()
}

func (g *GestionMFA) permiteRegistro(ref application.ReferenciaSesion, s sesionMFA) error {
	ahora := g.ahora()
	if s.iniciada == nil {
		if s.creada.Before(ahora.Add(-5*time.Minute)) || s.creada.After(ahora.Add(30*time.Second)) {
			return application.ErrMFAPrimariaRecienteNecesaria
		}
		return nil
	}
	if s.recuperacion && s.verificada != nil && !s.verificada.Before(ahora.Add(-5*time.Minute)) && !s.verificada.After(ahora.Add(30*time.Second)) {
		return nil
	}
	if !middleware.MFARecienteEn(&middleware.Claims{SesionID: ref.SesionID, MFAVerificadaEn: s.verificada, MFARecuperacion: s.recuperacion}, ahora) {
		return application.ErrMFARecienteNecesaria
	}
	return nil
}

func (g *GestionMFA) iniciar(ctx context.Context, ref application.ReferenciaSesion, registro bool) (application.DesafioMFA, error) {
	var resultado application.DesafioMFA
	err := pgtransaccion.Ejecutar(ctx, g.pool, func(ctx context.Context) error {
		s, err := g.bloquearSesion(ctx, ref)
		if err != nil {
			return err
		}
		u, err := g.cargarUsuario(ctx, ref.UsuarioID)
		if err != nil {
			return err
		}
		var opciones any
		var sesion *webauthn.SessionData
		proposito := "verificacion"
		if registro {
			if err := g.permiteRegistro(ref, s); err != nil {
				return err
			}
			if len(u.credenciales) >= 10 {
				return application.ErrMFALimiteCredenciales
			}
			proposito = "registro"
			opciones, sesion, err = g.web.BeginRegistration(u, webauthn.WithExclusions(webauthn.Credentials(u.credenciales).CredentialDescriptors()))
		} else {
			if s.recuperacion || len(u.credenciales) == 0 {
				return application.ErrMFAInvalida
			}
			opciones, sesion, err = g.web.BeginLogin(u, webauthn.WithUserVerification(protocol.VerificationRequired))
		}
		if err != nil {
			return err
		}
		resultado.ID = uuid.NewString()
		resultado.Opciones, err = json.Marshal(opciones)
		if err != nil {
			return err
		}
		datos, err := json.Marshal(sesion)
		if err != nil {
			return err
		}
		q := pgtransaccion.Con(ctx, g.pool)
		if _, err := q.Exec(ctx, `DELETE FROM mfa_desafio WHERE vence_en<now() OR (sesion_id=$1 AND proposito=$2)`, ref.SesionID, proposito); err != nil {
			return err
		}
		_, err = q.Exec(ctx, `INSERT INTO mfa_desafio(id,usuario_id,sesion_id,proposito,datos,vence_en) VALUES($1,$2,$3,$4,$5,$6)`, resultado.ID, ref.UsuarioID, ref.SesionID, proposito, datos, g.ahora().Add(vigenciaDesafioMFA))
		return err
	})
	return resultado, err
}

func (g *GestionMFA) IniciarRegistro(ctx context.Context, ref application.ReferenciaSesion) (application.DesafioMFA, error) {
	return g.iniciar(ctx, ref, true)
}

func (g *GestionMFA) IniciarVerificacion(ctx context.Context, ref application.ReferenciaSesion) (application.DesafioMFA, error) {
	return g.iniciar(ctx, ref, false)
}

func (g *GestionMFA) consumirDesafio(ctx context.Context, ref application.ReferenciaSesion, id, proposito string) (webauthn.SessionData, error) {
	var sesion webauthn.SessionData
	if _, err := uuid.Parse(id); err != nil {
		return sesion, application.ErrMFADesafioVencido
	}
	var datos []byte
	// Se consume fuera de la transacción de verificación: un intento fallido
	// tampoco permite reutilizar este desafío con otra respuesta.
	err := g.pool.QueryRow(ctx, `DELETE FROM mfa_desafio WHERE id=$1 AND usuario_id=$2 AND sesion_id=$3 AND proposito=$4 AND vence_en>now() RETURNING datos`, id, ref.UsuarioID, ref.SesionID, proposito).Scan(&datos)
	if errors.Is(err, pgx.ErrNoRows) {
		return sesion, application.ErrMFADesafioVencido
	}
	if err != nil {
		return sesion, err
	}
	if err := json.Unmarshal(datos, &sesion); err != nil || sesion.UserVerification != protocol.VerificationRequired {
		return sesion, application.ErrMFAInvalida
	}
	return sesion, nil
}

func (g *GestionMFA) CompletarRegistro(ctx context.Context, ref application.ReferenciaSesion, desafioID, nombre string, respuesta json.RawMessage) (application.ResultadoMFA, error) {
	var resultado application.ResultadoMFA
	nombre = strings.TrimSpace(nombre)
	if nombre == "" || utf8.RuneCountInString(nombre) > 100 || len(respuesta) > 131072 {
		return resultado, application.ErrMFAInvalida
	}
	sesion, err := g.consumirDesafio(ctx, ref, desafioID, "registro")
	if err != nil {
		return resultado, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(respuesta)
	if err != nil {
		return resultado, application.ErrMFAInvalida
	}
	err = pgtransaccion.Ejecutar(ctx, g.pool, func(ctx context.Context) error {
		s, err := g.bloquearSesion(ctx, ref)
		if err != nil {
			return err
		}
		if err := g.permiteRegistro(ref, s); err != nil {
			return err
		}
		u, err := g.cargarUsuario(ctx, ref.UsuarioID)
		if err != nil {
			return err
		}
		if len(u.credenciales) >= 10 {
			return application.ErrMFALimiteCredenciales
		}
		credencial, err := g.web.CreateCredential(u, sesion, parsed)
		if err != nil || credencial == nil || !credencial.Flags.UserVerified {
			return application.ErrMFAInvalida
		}
		datos, err := json.Marshal(credencial)
		if err != nil {
			return err
		}
		id := uuid.NewString()
		q := pgtransaccion.Con(ctx, g.pool)
		if _, err := q.Exec(ctx, `INSERT INTO mfa_credencial(id,usuario_id,credential_id,datos,nombre,rp_id,user_handle) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, ref.UsuarioID, credencial.ID, datos, nombre, g.web.Config.RPID, u.id); err != nil {
			return err
		}
		if _, err := q.Exec(ctx, `UPDATE usuario SET mfa_iniciada_en=COALESCE(mfa_iniciada_en,now()) WHERE id=$1`, ref.UsuarioID); err != nil {
			return err
		}
		resultado = application.ResultadoMFA{}
		if s.iniciada == nil || s.recuperacion {
			resultado.CodigosRecuperacion, err = g.generarCodigos(ctx, ref.UsuarioID)
			if err != nil {
				return err
			}
		}
		resultado.Sesion, err = g.rotarSesion(ctx, ref, &id, false)
		if err != nil {
			return err
		}
		return g.auditar(ctx, ref.UsuarioID, "MFA_CREDENCIAL_REGISTRADA", &id)
	})
	return resultado, err
}

func (g *GestionMFA) CompletarVerificacion(ctx context.Context, ref application.ReferenciaSesion, desafioID string, respuesta json.RawMessage) (application.ResultadoMFA, error) {
	var resultado application.ResultadoMFA
	if len(respuesta) > 131072 {
		return resultado, application.ErrMFAInvalida
	}
	sesion, err := g.consumirDesafio(ctx, ref, desafioID, "verificacion")
	if err != nil {
		return resultado, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(respuesta)
	if err != nil {
		return resultado, application.ErrMFAInvalida
	}
	err = pgtransaccion.Ejecutar(ctx, g.pool, func(ctx context.Context) error {
		s, err := g.bloquearSesion(ctx, ref)
		if err != nil {
			return err
		}
		if s.recuperacion {
			return application.ErrMFAInvalida
		}
		u, err := g.cargarUsuario(ctx, ref.UsuarioID)
		if err != nil {
			return err
		}
		credencial, err := g.web.ValidateLogin(u, sesion, parsed)
		if err != nil || credencial == nil || !credencial.Flags.UserVerified || credencial.Authenticator.CloneWarning {
			return application.ErrMFAInvalida
		}
		datos, err := json.Marshal(credencial)
		if err != nil {
			return err
		}
		var id string
		err = pgtransaccion.Con(ctx, g.pool).QueryRow(ctx, `UPDATE mfa_credencial SET datos=$3,ultimo_uso=now() WHERE usuario_id=$1 AND credential_id=$2 RETURNING id::text`, ref.UsuarioID, credencial.ID, datos).Scan(&id)
		if err != nil {
			return err
		}
		resultado.Sesion, err = g.rotarSesion(ctx, ref, &id, false)
		if err != nil {
			return err
		}
		return g.auditar(ctx, ref.UsuarioID, "MFA_VERIFICADA", &id)
	})
	return resultado, err
}

func (g *GestionMFA) generarCodigos(ctx context.Context, usuarioID string) ([]string, error) {
	q := pgtransaccion.Con(ctx, g.pool)
	if _, err := q.Exec(ctx, `DELETE FROM mfa_codigo_recuperacion WHERE usuario_id=$1`, usuarioID); err != nil {
		return nil, err
	}
	codigos := make([]string, 10)
	for i := range codigos {
		azar := make([]byte, 20)
		if _, err := rand.Read(azar); err != nil {
			return nil, err
		}
		codigos[i] = "rc1." + base64.RawURLEncoding.EncodeToString(azar)
		if _, err := q.Exec(ctx, `INSERT INTO mfa_codigo_recuperacion(usuario_id,codigo_hash) VALUES($1,$2)`, usuarioID, hashSesion(codigos[i])); err != nil {
			return nil, err
		}
	}
	return codigos, nil
}

func (g *GestionMFA) Recuperar(ctx context.Context, ref application.ReferenciaSesion, codigo string) (application.ResultadoMFA, error) {
	var resultado application.ResultadoMFA
	codigo = strings.TrimSpace(codigo)
	if !strings.HasPrefix(codigo, "rc1.") || len(codigo) != 31 {
		return resultado, application.ErrMFAInvalida
	}
	err := pgtransaccion.Ejecutar(ctx, g.pool, func(ctx context.Context) error {
		s, err := g.bloquearSesion(ctx, ref)
		if err != nil {
			return err
		}
		if s.creada.Before(g.ahora().Add(-5*time.Minute)) || s.creada.After(g.ahora().Add(30*time.Second)) {
			return application.ErrMFAPrimariaRecienteNecesaria
		}
		q := pgtransaccion.Con(ctx, g.pool)
		tag, err := q.Exec(ctx, `UPDATE mfa_codigo_recuperacion SET usado_en=now() WHERE usuario_id=$1 AND codigo_hash=$2 AND usado_en IS NULL`, ref.UsuarioID, hashSesion(codigo))
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return application.ErrMFAInvalida
		}
		if _, err := q.Exec(ctx, `UPDATE sesion SET revocada_en=now() WHERE usuario_id=$1 AND id<>$2 AND revocada_en IS NULL`, ref.UsuarioID, ref.SesionID); err != nil {
			return err
		}
		if _, err := q.Exec(ctx, `DELETE FROM mfa_credencial WHERE usuario_id=$1`, ref.UsuarioID); err != nil {
			return err
		}
		if _, err := q.Exec(ctx, `DELETE FROM mfa_desafio WHERE usuario_id=$1`, ref.UsuarioID); err != nil {
			return err
		}
		resultado.Sesion, err = g.rotarSesion(ctx, ref, nil, true)
		if err != nil {
			return err
		}
		return g.auditar(ctx, ref.UsuarioID, "MFA_RECUPERACION_INICIADA", nil)
	})
	return resultado, err
}

func (g *GestionMFA) EliminarCredencial(ctx context.Context, ref application.ReferenciaSesion, credencialID string) error {
	if _, err := uuid.Parse(credencialID); err != nil {
		return application.ErrMFAInvalida
	}
	return pgtransaccion.Ejecutar(ctx, g.pool, func(ctx context.Context) error {
		s, err := g.bloquearSesion(ctx, ref)
		if err != nil {
			return err
		}
		if s.recuperacion || !middleware.MFARecienteEn(&middleware.Claims{SesionID: ref.SesionID, MFAVerificadaEn: s.verificada}, g.ahora()) {
			return application.ErrMFARecienteNecesaria
		}
		var total int
		q := pgtransaccion.Con(ctx, g.pool)
		if err := q.QueryRow(ctx, `SELECT count(*) FROM mfa_credencial WHERE usuario_id=$1`, ref.UsuarioID).Scan(&total); err != nil {
			return err
		}
		if total <= 1 {
			return application.ErrMFAUltimaCredencial
		}
		tag, err := q.Exec(ctx, `DELETE FROM mfa_credencial WHERE usuario_id=$1 AND id=$2`, ref.UsuarioID, credencialID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return application.ErrMFAInvalida
		}
		if _, err := q.Exec(ctx, `UPDATE sesion SET revocada_en=now() WHERE usuario_id=$1 AND id<>$2 AND revocada_en IS NULL`, ref.UsuarioID, ref.SesionID); err != nil {
			return err
		}
		return g.auditar(ctx, ref.UsuarioID, "MFA_CREDENCIAL_ELIMINADA", &credencialID)
	})
}

// RenovarCodigos no renueva la prueba de MFA ni el vencimiento de sesión.
func (g *GestionMFA) RenovarCodigos(ctx context.Context, ref application.ReferenciaSesion) ([]string, error) {
	var codigos []string
	err := pgtransaccion.Ejecutar(ctx, g.pool, func(ctx context.Context) error {
		s, err := g.bloquearSesion(ctx, ref)
		if err != nil {
			return err
		}
		if !middleware.MFARecienteEn(&middleware.Claims{SesionID: ref.SesionID, MFAVerificadaEn: s.verificada, MFARecuperacion: s.recuperacion}, g.ahora()) {
			return application.ErrMFARecienteNecesaria
		}
		codigos, err = g.generarCodigos(ctx, ref.UsuarioID)
		if err != nil {
			return err
		}
		if _, err := pgtransaccion.Con(ctx, g.pool).Exec(ctx, `UPDATE sesion SET revocada_en=now() WHERE usuario_id=$1 AND id<>$2 AND revocada_en IS NULL`, ref.UsuarioID, ref.SesionID); err != nil {
			return err
		}
		return g.auditar(ctx, ref.UsuarioID, "MFA_CODIGOS_RENOVADOS", nil)
	})
	return codigos, err
}

func (g *GestionMFA) rotarSesion(ctx context.Context, ref application.ReferenciaSesion, credencialID *string, recuperacion bool) (application.SesionEmitida, error) {
	var resultado application.SesionEmitida
	if pgtransaccion.DeContexto(ctx) == nil {
		return resultado, errors.New("la elevación de sesión requiere una transacción")
	}
	azar := make([]byte, 32)
	if _, err := rand.Read(azar); err != nil {
		return resultado, err
	}
	resultado.Token = "s1." + base64.RawURLEncoding.EncodeToString(azar)
	q := pgtransaccion.Con(ctx, g.pool)
	err := q.QueryRow(ctx, `UPDATE sesion SET token_hash=$3,ultimo_uso=now(),mfa_verificada_en=now(),mfa_credencial_id=$4,mfa_recuperacion=$5
 WHERE id=$1 AND usuario_id=$2 AND revocada_en IS NULL AND vence_en>now()
 RETURNING vence_en,recordarme`, ref.SesionID, ref.UsuarioID, hashSesion(resultado.Token), credencialID, recuperacion).Scan(&resultado.Expira, &resultado.Recordarme)
	if errors.Is(err, pgx.ErrNoRows) {
		return resultado, middleware.ErrSesionNoVigente
	}
	if err != nil {
		return resultado, err
	}
	resultado.CSRF = g.sesiones.TokenCSRF(resultado.Token)
	return resultado, nil
}

func (g *GestionMFA) auditar(ctx context.Context, usuarioID, accion string, credencialID *string) error {
	// El contexto transaccional ya lleva actor e IP verificados. No se copian
	// desafíos, claves, nombres de dispositivos ni códigos de recuperación.
	_, err := pgtransaccion.Con(ctx, g.pool).Exec(ctx, `INSERT INTO public.audit_log(usuario_id,accion,entidad,entidad_id,ip_origen)
 VALUES($1,$2,'mfa',$3,NULLIF(current_setting('sgrc.ip',true),'')::inet)`, usuarioID, accion, credencialID)
	return err
}
