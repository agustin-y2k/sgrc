//go:build integration

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	authapp "github.com/agustin-y2k/sgrc/internal/auth/application"
	authdomain "github.com/agustin-y2k/sgrc/internal/auth/domain"
	authinfra "github.com/agustin-y2k/sgrc/internal/auth/infrastructure"
	authhttp "github.com/agustin-y2k/sgrc/internal/auth/interfaces/http"
	evidencia "github.com/agustin-y2k/sgrc/internal/evidencia/application"
	infra "github.com/agustin-y2k/sgrc/internal/evidencia/infrastructure"
	"github.com/agustin-y2k/sgrc/internal/shared/audit"
	"github.com/agustin-y2k/sgrc/internal/shared/middleware"
	"github.com/agustin-y2k/sgrc/internal/shared/pgtransaccion"
	"github.com/agustin-y2k/sgrc/internal/shared/security"
	"github.com/agustin-y2k/sgrc/internal/shared/trazabilidad"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAuditoriaSeguridad_AtomicidadPermisosYEntrega(t *testing.T) {
	ctx, cancelar := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancelar()
	_, admin, dsn := postgresOperacional(t, ctx)
	r := rolesPrueba("evidencia")
	r.Auditoria, r.PasswordAuditoria = "auditor_evidencia", strings.Repeat("w", 40)
	t.Setenv("DB_AUDIT_USER", r.Auditoria)
	runtime := prepararRolesPrueba(t, dsn, r, false)
	worker, err := pgxpool.New(ctx, credencialesDSN(t, dsn, r.Auditoria, r.PasswordAuditoria))
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	if err := verificarRolDeAuditoria(ctx, worker); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`SELECT detalle,ip_origen FROM public.audit_log`, `UPDATE public.usuario SET nombre='alterado'`, `INSERT INTO public.audit_log(usuario_id,accion,entidad) VALUES('00000000-0000-0000-0000-000000000000','FALSO','seguridad')`,
		`DELETE FROM public.audit_log`, `TRUNCATE public.auditoria_envio`, `UPDATE public.auditoria_envio SET datos='alterado'::bytea`, `CREATE TEMP TABLE audit_log(id int)`,
	} {
		if _, err := worker.Exec(ctx, sql); err == nil {
			t.Fatalf("el worker obtuvo permiso para %s", sql)
		}
	}
	for _, sql := range []string{`DELETE FROM public.auditoria_envio`, `UPDATE public.auditoria_envio SET confirmado_en=now()`, `INSERT INTO public.auditoria_aviso(id,regla,agrupacion,ventana,datos) VALUES(gen_random_uuid(),'FALSA','x',now(),'x')`, `CREATE TEMP TABLE audit_log(id int)`} {
		if _, err := runtime.Exec(ctx, sql); err == nil {
			t.Fatalf("la API obtuvo permiso para %s", sql)
		}
	}
	ejecutarCierreSQL(t, admin, `GRANT UPDATE(datos) ON public.auditoria_envio TO auditor_evidencia`)
	if err := verificarRolDeAuditoria(ctx, worker); err == nil {
		t.Fatal("no se detectó un permiso por columna para modificar la evidencia")
	}
	ejecutarCierreSQL(t, admin, `REVOKE UPDATE(datos) ON public.auditoria_envio FROM auditor_evidencia`)
	if err := verificarRolDeAuditoria(ctx, worker); err != nil {
		t.Fatal(err)
	}

	// Con una sola conexión, los adaptadores deben compartir la transacción.
	config := runtime.Config()
	config.MaxConns = 1
	unica, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer unica.Close()
	auditor := audit.NewPostgresAuditor(unica)
	actor := "00000000-0000-0000-0000-000000000001"
	objetivo := uuid.NewString()
	ejecutarCierreSQL(t, runtime, `INSERT INTO usuario(id,nombre,apellido,email,password_hash,rol,estado) VALUES($1,'Admin','Prueba','admin@prueba.test','hash','ADMIN','APROBADA'),($2,'Docente','Prueba','docente@prueba.test','hash','DOCENTE','APROBADA')`, actor, objetivo)
	priv, err := trazabilidad.NuevaPrivacidad([]byte(strings.Repeat("p", 40)))
	if err != nil {
		t.Fatal(err)
	}
	observador := middleware.NuevaAuditoriaSeguridad(auditor, priv)
	secret := []byte(strings.Repeat("s", 40))
	firmador := authinfra.NewJWTFirmador(secret, time.Hour, time.Hour)
	repoAuth := authinfra.NewPostgresRepo(unica)
	svc := authapp.NewService(repoAuth, nil, security.HashPassword, security.VerifyPassword, firmador.Firmar, uuid.NewString, authinfra.GenerarPasswordTemporal, authinfra.GenerarCodigoRecuperacion, time.Now, nil, nil, nil, true).ConAuditor(auditor)
	h := authhttp.NewHandler(svc, auditor, "", "")
	aut := middleware.Autenticacion{Secret: secret, Sesiones: sesionPerfilDeTest{verificada: true}, Vigente: authinfra.NewVerificadorCuentaVigente(unica).Vigente, ExigirMFA: true,
		OperacionAuditada: func(ctx context.Context, fn func(context.Context) error) error {
			return pgtransaccion.EjecutarUnaVez(ctx, unica, fn)
		}, RegistrarOperacion: observador.ConfirmarOperacion}
	app := fiber.New()
	app.Use(observador.Observar())
	authhttp.RegisterRoutes(app, h, aut)
	peticion := func(esperado int) {
		t.Helper()
		req := httptest.NewRequest("PATCH", "/api/auth/usuarios/"+objetivo+"/rol", strings.NewReader(`{"rol":"OPERADOR"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req, 15000)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != esperado {
			b, _ := io.ReadAll(resp.Body)
			t.Fatalf("estado=%d, esperado=%d, cuerpo=%s", resp.StatusCode, esperado, b)
		}
	}
	quitar := falloBajaSQL(t, admin, "audit_log", "INSERT", `WHEN (NEW.accion='ROL_ASIGNADO')`)
	peticion(503)
	quitar()
	comprobarCantidad(t, runtime, 1, `SELECT count(*) FROM usuario WHERE id=$1 AND rol='DOCENTE' AND version_sesion=0`, objetivo)
	comprobarCantidad(t, runtime, 0, `SELECT count(*) FROM audit_log WHERE accion='ROL_ASIGNADO'`)
	peticion(204)
	comprobarCantidad(t, runtime, 1, `SELECT count(*) FROM usuario WHERE id=$1 AND rol='OPERADOR' AND version_sesion=1`, objetivo)
	comprobarCantidad(t, runtime, 1, `SELECT count(*) FROM audit_log a JOIN auditoria_envio e ON e.evento_id=a.id WHERE a.accion='ROL_ASIGNADO' AND a.solicitud_id IS NOT NULL AND a.sesion_id IS NOT NULL AND a.ip_origen IS NULL`)

	gestor, err := authinfra.NuevaGestionSesiones(unica, secret, "https://prueba.test")
	if err != nil {
		t.Fatal(err)
	}
	gestor.ConSeguridad(auditor)
	firmado, err := firmador.Firmar(&authdomain.Usuario{ID: objetivo, Rol: authdomain.RolOperador, VersionSesion: 1}, false)
	if err != nil {
		t.Fatal(err)
	}
	quitar = falloBajaSQL(t, admin, "audit_log", "INSERT", `WHEN (NEW.accion='LOGIN_ACEPTADO')`)
	if s, err := gestor.Emitir(ctx, firmado, "", false); err == nil || s.Token != "" {
		t.Fatal("se publicó una sesión sin evidencia")
	}
	quitar()
	comprobarCantidad(t, runtime, 0, `SELECT count(*) FROM sesion WHERE usuario_id=$1`, objetivo)
	sesion, err := gestor.Emitir(ctx, firmado, "", false)
	if err != nil {
		t.Fatal(err)
	}
	quitar = falloBajaSQL(t, admin, "audit_log", "INSERT", `WHEN (NEW.accion='SESION_REVOCADA')`)
	if err := gestor.Revocar(ctx, sesion.Token); err == nil {
		t.Fatal("se revocó una sesión sin evidencia")
	}
	quitar()
	if _, err := gestor.Validar(ctx, sesion.Token); err != nil {
		t.Fatal("un rollback dejó la sesión revocada")
	}
	if err := gestor.Revocar(ctx, sesion.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := gestor.Validar(ctx, sesion.Token); err == nil {
		t.Fatal("la revocación confirmada no surtió efecto")
	}

	// El código y la contraseña deben conservarse si falla su evidencia.
	codigo, err := authdomain.NuevoCodigoRecuperacion(uuid.NewString(), objetivo, "hash-codigo", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := repoAuth.CrearCodigoRecuperacion(ctx, codigo); err != nil {
		t.Fatal(err)
	}
	recuperar := authapp.NewService(repoAuth, nil, func(string) (string, error) { return "hash-nuevo", nil }, func(p, h string) (bool, error) { return p == "codigo" && h == "hash-codigo", nil }, nil, uuid.NewString, nil, nil, time.Now, nil, nil, nil, true).ConAuditor(auditor)
	quitar = falloBajaSQL(t, admin, "audit_log", "INSERT", `WHEN (NEW.accion='PASSWORD_RECUPERADA_POR_EMAIL')`)
	if _, err := recuperar.RestablecerPasswordConCodigo(ctx, "docente@prueba.test", "codigo", "PasswordSegura2026!"); err == nil {
		t.Fatal("se cambió una contraseña sin evidencia")
	}
	quitar()
	comprobarCantidad(t, runtime, 1, `SELECT count(*) FROM usuario WHERE id=$1 AND password_hash='hash' AND version_sesion=1`, objetivo)
	if _, err := recuperar.RestablecerPasswordConCodigo(ctx, "docente@prueba.test", "incorrecto", "PasswordSegura2026!"); err == nil {
		t.Fatal("se aceptó un código incorrecto")
	}
	if _, err := recuperar.RestablecerPasswordConCodigo(ctx, "docente@prueba.test", "codigo", "PasswordSegura2026!"); err != nil {
		t.Fatal(err)
	}
	comprobarCantidad(t, runtime, 1, `SELECT count(*) FROM usuario WHERE id=$1 AND password_hash='hash-nuevo' AND version_sesion=2`, objetivo)

	t.Run("local-sin-proveedor-y-exportacion-reintentable", func(t *testing.T) {
		// El histórico libre permanece local; la salida contiene una lista cerrada.
		if err := auditor.Registrar(ctx, audit.Entrada{UsuarioID: actor, Accion: audit.PasswordDeEquipoRevelada, Entidad: "equipo_cuenta", IPOrigen: "192.0.2.12", Detalle: map[string]any{"password": "no-exportar", "email": "privado@prueba.test", "nombre": "Persona Privada"}}); err != nil {
			t.Fatal(err)
		}
		repo := infra.NuevoPostgresRepo(worker)
		local, err := evidencia.NuevoServicio(repo, nil, evidencia.PoliticaInicial(), time.Now)
		if err != nil {
			t.Fatal(err)
		}
		if err := local.ProcesarAlertas(ctx, 100); err != nil {
			t.Fatal(err)
		}
		comprobarCantidad(t, runtime, 1, `SELECT count(*) FROM auditoria_aviso WHERE regla='CAMBIO_DE_ACCESO'`)
		comprobarCantidad(t, runtime, 0, `SELECT count(*) FROM auditoria_envio WHERE confirmado_en IS NOT NULL`)
		if err := local.ProcesarAlertas(ctx, 100); err != nil {
			t.Fatal(err)
		}
		comprobarCantidad(t, runtime, 1, `SELECT count(*) FROM auditoria_aviso WHERE regla='CAMBIO_DE_ACCESO'`)
		carpeta := t.TempDir()
		var indisponible atomic.Bool
		indisponible.Store(true)
		receptor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if indisponible.Load() {
				w.WriteHeader(503)
				return
			}
			b, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
				w.WriteHeader(500)
				return
			}
			for _, privado := range []string{"no-exportar", "privado@prueba.test", "Persona Privada", "192.0.2.12"} {
				if strings.Contains(string(b), privado) {
					t.Error("la salida contiene datos excluidos")
				}
			}
			var dato struct {
				Evento struct {
					ID string `json:"eventoId"`
				} `json:"evento"`
			}
			if json.Unmarshal(b, &dato) != nil {
				w.WriteHeader(400)
				return
			}
			h := sha256.Sum256(b)
			huella := hex.EncodeToString(h[:])
			if err := os.WriteFile(filepath.Join(carpeta, dato.Evento.ID), b, 0600); err != nil {
				t.Error(err)
				w.WriteHeader(500)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"eventoId": dato.Evento.ID, "sha256": huella})
		}))
		defer receptor.Close()
		destino := infra.DestinoHTTP{URL: receptor.URL, Token: strings.Repeat("t", 40)}
		httpReceptor, err := infra.NuevoReceptorHTTP(uuid.NewString(), map[evidencia.Tipo]infra.DestinoHTTP{evidencia.Evidencia: destino}, nil)
		if err != nil {
			t.Fatal(err)
		}
		salida, err := evidencia.NuevoServicio(repo, httpReceptor, evidencia.PoliticaInicial(), time.Now)
		if err != nil {
			t.Fatal(err)
		}
		if n, err := salida.EntregarLote(ctx, evidencia.Evidencia, 100); n != 0 || err == nil {
			t.Fatal("se confirmó sin receptor disponible")
		}
		comprobarCantidad(t, runtime, 0, `SELECT count(*) FROM auditoria_envio WHERE confirmado_en IS NOT NULL`)
		indisponible.Store(false)
		ejecutarCierreSQL(t, admin, `UPDATE auditoria_envio SET proximo_intento=now()`)
		if n, err := salida.EntregarLote(ctx, evidencia.Evidencia, 100); n == 0 || err != nil {
			t.Fatalf("no se recuperó la entrega: %d %v", n, err)
		}
		comprobarCantidad(t, runtime, 0, `SELECT count(*) FROM auditoria_envio WHERE confirmado_en IS NULL`)
		if n, err := salida.EntregarLote(ctx, evidencia.Evidencia, 100); n != 0 || err != nil {
			t.Fatal("un reinicio repitió filas confirmadas")
		}
		archivos, err := os.ReadDir(carpeta)
		if err != nil || len(archivos) == 0 {
			t.Fatal("no se guardó evidencia fuera de la base")
		}

		// Una transacción de secuencia menor puede confirmar después del envío.
		tx, err := admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		idTardio, idTemprano := uuid.NewString(), uuid.NewString()
		_, err = tx.Exec(ctx, `INSERT INTO audit_log(id,usuario_id,accion,entidad) VALUES($1,$2,'TARDIO','seguridad')`, idTardio, actor)
		if err != nil {
			t.Fatal(err)
		}
		ejecutarCierreSQL(t, admin, `INSERT INTO audit_log(id,usuario_id,accion,entidad) VALUES($1,$2,'TEMPRANO','seguridad')`, idTemprano, actor)
		if n, err := salida.EntregarLote(ctx, evidencia.Evidencia, 10); n != 1 || err != nil {
			t.Fatalf("entrega temprana %d %v", n, err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if n, err := salida.EntregarLote(ctx, evidencia.Evidencia, 10); n != 1 || err != nil {
			t.Fatalf("se perdió el commit tardío: %d %v", n, err)
		}
		comprobarCantidad(t, runtime, 2, `SELECT count(*) FROM auditoria_envio WHERE evento_id IN ($1,$2) AND confirmado_en IS NOT NULL`, idTardio, idTemprano)

		// Leases vencidas o de otro worker nunca pueden confirmar una entrega.
		ejecutarCierreSQL(t, admin, `INSERT INTO audit_log(usuario_id,accion,entidad) VALUES($1,'LEASE','seguridad')`, actor)
		filas, err := repo.Reclamar(ctx, evidencia.Evidencia, 1, time.Minute)
		if err != nil || len(filas) != 1 {
			t.Fatalf("reclamo %v", err)
		}
		f := filas[0]
		if err := repo.Confirmar(ctx, evidencia.Evidencia, f.ID, uuid.NewString()); !errors.Is(err, evidencia.ErrLeaseVencido) {
			t.Fatal("se aceptó una lease ajena")
		}
		ejecutarCierreSQL(t, admin, `UPDATE auditoria_envio SET retenido_hasta=now()-interval '1 second' WHERE evento_id=$1`, f.ID)
		if err := repo.Confirmar(ctx, evidencia.Evidencia, f.ID, f.LeaseID); !errors.Is(err, evidencia.ErrLeaseVencido) {
			t.Fatal("se confirmó una lease vencida")
		}
		if n, err := salida.EntregarLote(ctx, evidencia.Evidencia, 10); n != 1 || err != nil {
			t.Fatalf("no se recuperó la lease: %d %v", n, err)
		}
	})

	t.Run("umbrales-deduplicacion-y-falta-de-control", func(t *testing.T) {
		repo := infra.NuevoPostgresRepo(worker)
		politica := evidencia.PoliticaInicial()
		politica.FallosPorOrigen, politica.FallosPorSujeto, politica.Revelaciones = 3, 2, 3
		ahora := time.Now()
		local, err := evidencia.NuevoServicio(repo, nil, politica, func() time.Time { return ahora })
		if err != nil {
			t.Fatal(err)
		}
		traza := trazabilidad.Con(ctx, trazabilidad.Datos{OrigenRef: priv.Origen("192.0.2.44"), SujetoRef: priv.Sujeto("objetivo@prueba.test")})
		for range 3 {
			if err := auditor.RegistrarSeguridad(traza, audit.EventoSeguridad{Accion: audit.LoginRechazado, Resultado: audit.Rechazado, Codigo: "credenciales"}); err != nil {
				t.Fatal(err)
			}
			id := uuid.NewString()
			if err := auditor.Registrar(ctx, audit.Entrada{UsuarioID: actor, Accion: audit.PasswordDeEquipoRevelada, Entidad: "equipo_cuenta", EntidadID: &id}); err != nil {
				t.Fatal(err)
			}
		}
		if err := auditor.RegistrarSeguridad(ctx, audit.EventoSeguridad{Accion: audit.ControlAuditoria, Resultado: audit.Exito, Codigo: "sistema", Omitidos: 7}); err != nil {
			t.Fatal(err)
		}
		if err := local.ProcesarAlertas(ctx, 100); err != nil {
			t.Fatal(err)
		}
		for _, regla := range []string{"FALLOS_POR_ORIGEN", "FALLOS_POR_SUJETO", "REVELACIONES_MASIVAS", "REGISTRO_SATURADO"} {
			comprobarCantidad(t, runtime, 1, `SELECT count(*) FROM auditoria_aviso WHERE regla=$1`, regla)
		}
		if err := local.ProcesarAlertas(ctx, 100); err != nil {
			t.Fatal(err)
		}
		comprobarCantidad(t, runtime, 1, `SELECT count(*) FROM auditoria_aviso WHERE regla='FALLOS_POR_ORIGEN'`)
		ejecutarCierreSQL(t, admin, `UPDATE audit_log SET creado_en=now()-interval '10 minutes' WHERE accion='AUDITORIA_CONTROL'`)
		ejecutarCierreSQL(t, admin, `UPDATE auditoria_envio SET creada_en=now()-interval '10 minutes' WHERE confirmado_en IS NULL`)
		if err := local.ComprobarSalud(ctx, false); err != nil {
			t.Fatal(err)
		}
		comprobarCantidad(t, runtime, 1, `SELECT count(*) FROM auditoria_aviso WHERE regla='FUENTE_SIN_CONTROL'`)
		comprobarCantidad(t, runtime, 0, `SELECT count(*) FROM auditoria_aviso WHERE regla='EXPORTACION_DETENIDA'`)
		if err := local.ComprobarSalud(ctx, true); err != nil {
			t.Fatal(err)
		}
		if err := local.ComprobarSalud(ctx, true); err != nil {
			t.Fatal(err)
		}
		comprobarCantidad(t, runtime, 1, `SELECT count(*) FROM auditoria_aviso WHERE regla='EXPORTACION_DETENIDA'`)
	})
}
