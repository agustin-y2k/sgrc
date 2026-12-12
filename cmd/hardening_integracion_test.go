//go:build integration

package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	authapp "github.com/agustin-y2k/sgrc/internal/auth/application"
	authdomain "github.com/agustin-y2k/sgrc/internal/auth/domain"
	authinfra "github.com/agustin-y2k/sgrc/internal/auth/infrastructure"
	authhttp "github.com/agustin-y2k/sgrc/internal/auth/interfaces/http"
	"github.com/agustin-y2k/sgrc/internal/shared/audit"
	"github.com/agustin-y2k/sgrc/internal/shared/middleware"
	"github.com/agustin-y2k/sgrc/internal/shared/secretos"
	"github.com/agustin-y2k/sgrc/internal/shared/security"
	"github.com/agustin-y2k/sgrc/internal/shared/testdb"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func credencialesDSN(t *testing.T, dsn, usuario, password string) string {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("DSN de prueba inválido")
	}
	u.User = url.UserPassword(usuario, password)
	return u.String()
}

func rolesPrueba(sufijo string) rolesDB {
	return rolesDB{Propietario: "owner_" + sufijo, Migrador: "migrator_" + sufijo, Aplicacion: "runtime_" + sufijo, PasswordMigrador: strings.Repeat("m", 40), PasswordAplicacion: strings.Repeat("a", 40)}
}

func prepararRolesPrueba(t *testing.T, dsn string, r rolesDB, adoptar bool) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	c, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close(ctx) }()
	if err := aprovisionarRoles(ctx, c, r); err != nil {
		t.Fatal(err)
	}
	if adoptar {
		if err := adoptarEsquema(ctx, c, r.Propietario); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrarConRoles(ctx, credencialesDSN(t, dsn, r.Migrador, r.PasswordMigrador), r.Propietario, r.Aplicacion); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, credencialesDSN(t, dsn, r.Aplicacion, r.PasswordAplicacion))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := verificarRolDeEjecucion(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := verificarEsquema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestHardening_RolesUpgradeYRestorePortable(t *testing.T) {
	ctx := context.Background()
	origen, admin, dsn := postgresOperacional(t, ctx)
	if err := testdb.AplicarHasta(ctx, dsn, 35); err != nil {
		t.Fatal(err)
	}
	usuario, equipo, cuenta := uuid.NewString(), uuid.NewString(), uuid.NewString()
	ejecutarCierreSQL(t, admin, `INSERT INTO usuario(id,nombre,apellido,email,password_hash,rol,estado) VALUES($1,'Ana','Prueba','ana@prueba.test','hash','DOCENTE','APROBADA')`, usuario)
	ejecutarCierreSQL(t, admin, `INSERT INTO equipo(id,nombre,tipo) VALUES($1,'Notebook prueba','NOTEBOOK')`, equipo)
	ejecutarCierreSQL(t, admin, `INSERT INTO equipo_cuenta(id,equipo_id,usuario,clase,privilegio,visibilidad,tiene_password,password_cifrada) VALUES($1,$2,'Soporte','Local','ADMINISTRADOR','PUBLICA',true,'ciphertext-de-prueba')`, cuenta, equipo)
	r := rolesPrueba("origen")
	// No adoptar silenciosamente tablas de otra aplicación en public.
	ejecutarCierreSQL(t, admin, `CREATE TABLE datos_de_otra_app(id integer)`)
	cAdmin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := aprovisionarRoles(ctx, cAdmin, r); err != nil {
		t.Fatal(err)
	}
	if err := adoptarEsquema(ctx, cAdmin, r.Propietario); err == nil {
		t.Fatal("la adopción de un esquema compartido debe rechazarse")
	}
	_ = cAdmin.Close(ctx)
	ejecutarCierreSQL(t, admin, `DROP TABLE datos_de_otra_app`)
	runtime := prepararRolesPrueba(t, dsn, r, true)
	t.Setenv("DB_OWNER_ROLE", r.Propietario)
	if codigo := ejecutarMigrate([]string{"sgrc-app", "migrate", "status"}, credencialesDSN(t, dsn, r.Migrador, r.PasswordMigrador)); codigo != 0 {
		t.Fatal("el migrador sin privilegios heredados debe poder consultar el estado asumiendo el propietario")
	}
	var visibilidad, cifrado string
	if err := runtime.QueryRow(ctx, `SELECT visibilidad,password_cifrada FROM equipo_cuenta WHERE id=$1`, cuenta).Scan(&visibilidad, &cifrado); err != nil {
		t.Fatal(err)
	}
	if visibilidad != "SOLO_ADMIN" || cifrado != "ciphertext-de-prueba" {
		t.Fatal("la actualización debe restringir sin borrar la contraseña")
	}
	for _, sentencia := range []string{
		`CREATE TABLE public.no_permitida(id int)`,
		`ALTER TABLE public.usuario ADD COLUMN no_permitida int`,
		`ALTER TABLE public.usuario DISABLE TRIGGER ALL`,
		`DELETE FROM public.audit_log`,
		`UPDATE public.audit_log SET accion='ALTERADA'`,
		`TRUNCATE public.audit_log`,
		`UPDATE public.goose_db_version SET version_id=999`,
		`SET ROLE ` + r.Propietario,
	} {
		_, err := runtime.Exec(ctx, sentencia)
		var pgerr *pgconn.PgError
		if !errors.As(err, &pgerr) || pgerr.Code != "42501" {
			t.Fatalf("se esperaba denegación de %s: %v", sentencia, err)
		}
	}
	// DML y sus triggers siguen funcionando con el rol reducido.
	ejecutarCierreSQL(t, runtime, `UPDATE usuario SET nombre='Ana actualizada' WHERE id=$1`, usuario)
	comprobarCantidad(t, runtime, 1, `SELECT count(*) FROM audit_log WHERE entidad='usuario' AND entidad_id=$1 AND detalle->>'operacion'='UPDATE'`, usuario)
	if err := verificarRolDeEjecucion(ctx, admin); err == nil {
		t.Fatal("la API debe rechazar al administrador de clúster")
	}
	if _, err := runtime.Exec(ctx, `UPDATE equipo_cuenta SET visibilidad='PUBLICA' WHERE id=$1`, cuenta); err == nil {
		t.Fatal("la restricción debe proteger también escrituras directas")
	}
	// Un pg_dump sin propietarios/ACL se restaura con roles diferentes.
	ejecutarOperacional(t, ctx, origen, "pg_dump", "--no-owner", "--no-acl", "--no-comments", "-U", "sgrc_test", "-d", "sgrc_test", "-f", "/tmp/portable.sql")
	f, err := origen.CopyFileFromContainer(ctx, "/tmp/portable.sql")
	if err != nil {
		t.Fatal(err)
	}
	dump, err := io.ReadAll(f)
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
	destino, _, dsnDestino := postgresOperacional(t, ctx)
	r2 := rolesPrueba("destino")
	c, err := pgx.Connect(ctx, dsnDestino)
	if err != nil {
		t.Fatal(err)
	}
	if err := aprovisionarRoles(ctx, c, r2); err != nil {
		t.Fatal(err)
	}
	_ = c.Close(ctx)
	if err := destino.CopyToContainer(ctx, dump, "/tmp/portable.sql", 0600); err != nil {
		t.Fatal(err)
	}
	ejecutarOperacional(t, ctx, destino, "psql", "-X", "-v", "ON_ERROR_STOP=1", "--single-transaction", "-U", r2.Migrador, "-d", "sgrc_test", "-c", "SET ROLE "+r2.Propietario, "-f", "/tmp/portable.sql")
	restaurado := prepararRolesPrueba(t, dsnDestino, r2, false)
	comprobarCantidad(t, restaurado, 1, `SELECT count(*) FROM usuario WHERE id=$1 AND nombre='Ana actualizada'`, usuario)
	comprobarCantidad(t, restaurado, 1, `SELECT count(*) FROM equipo_cuenta WHERE id=$1 AND visibilidad='SOLO_ADMIN' AND password_cifrada='ciphertext-de-prueba'`, cuenta)
}

func TestHardening_SesionesCookieCSRFRevocacionYAislamiento(t *testing.T) {
	ctx := context.Background()
	_, _, dsn := postgresOperacional(t, ctx)
	pool := prepararRolesPrueba(t, dsn, rolesPrueba("sesiones"), false)
	secreto := []byte(strings.Repeat("s", 48))
	gestor, err := authinfra.NuevaGestionSesiones(pool, secreto, "https://sgrc.prueba.test")
	if err != nil {
		t.Fatal(err)
	}
	firmador := authinfra.NewJWTFirmador(secreto, 24*time.Hour, 30*24*time.Hour)
	id := uuid.NewString()
	hash, err := security.HashPassword("PasswordDePrueba2026!")
	if err != nil {
		t.Fatal(err)
	}
	ejecutarCierreSQL(t, pool, `INSERT INTO usuario(id,nombre,apellido,email,password_hash,rol,estado) VALUES($1,'Ana','Prueba','ana@prueba.test',$2,'DOCENTE','APROBADA')`, id, hash)
	svc := authapp.NewService(authinfra.NewPostgresRepo(pool), nil, security.HashPassword, security.VerifyPassword, firmador.Firmar, uuid.NewString, authinfra.GenerarPasswordTemporal, authinfra.GenerarCodigoRecuperacion, time.Now, nil, nil, nil, false)
	h := authhttp.NewHandler(svc, audit.NewPostgresAuditor(pool), "", "").ConSesiones(gestor, gestor.NombreCookie, gestor.Segura)
	aut := middleware.Autenticacion{Secret: secreto, Vigente: authinfra.NewVerificadorCuentaVigente(pool).Vigente, Sesiones: gestor, CookieNombre: gestor.NombreCookie}
	app := fiber.New()
	app.Use(middleware.CSRF("https://sgrc.prueba.test", gestor.NombreCookie, gestor))
	authhttp.RegisterRoutes(app, h, aut)
	app.Post("/api/protegida", aut.Requerida(), func(c *fiber.Ctx) error { return c.SendStatus(204) })
	request := func(metodo, ruta, cuerpo, csrf, origen, bearer string, cookie *http.Cookie) *http.Response {
		t.Helper()
		req := httptest.NewRequest(metodo, ruta, strings.NewReader(cuerpo))
		req.Header.Set("Content-Type", "application/json")
		if origen != "" {
			req.Header.Set("Origin", origen)
			req.Header.Set("X-SGRC-Client", "browser")
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res, err := app.Test(req, 10000)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = res.Body.Close() })
		return res
	}
	login := request("POST", "/api/auth/login", `{"email":"ana@prueba.test","password":"PasswordDePrueba2026!"}`, "", "https://sgrc.prueba.test", "", nil)
	if login.StatusCode != 200 || len(login.Cookies()) != 1 {
		t.Fatalf("login: %d", login.StatusCode)
	}
	cookie := login.Cookies()[0]
	if _, err := gestor.Validar(ctx, cookie.Value); err != nil {
		t.Fatalf("validar sesión persistida: %v", err)
	}
	if !cookie.HttpOnly || !cookie.Secure || cookie.Path != "/" || cookie.SameSite != http.SameSiteStrictMode || cookie.Domain != "" || cookie.Name != "__Host-sgrc_session" {
		t.Fatal("atributos inseguros de cookie")
	}
	var cuerpo struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(login.Body).Decode(&cuerpo); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(cuerpo.Token, "csrf.") || cuerpo.Token == cookie.Value {
		t.Fatal("el navegador no debe recibir la credencial en JSON")
	}
	// Un navegador anterior, sin el nuevo marcador, tampoco debe recibir una
	// credencial bearer legible. Origin identifica el transporte de navegador.
	anteriorReq := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(`{"email":"ana@prueba.test","password":"PasswordDePrueba2026!"}`))
	anteriorReq.Header.Set("Content-Type", "application/json")
	anteriorReq.Header.Set("Origin", "https://sgrc.prueba.test")
	anteriorRes, err := app.Test(anteriorReq, 10000)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = anteriorRes.Body.Close() })
	var anteriorCuerpo struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(anteriorRes.Body).Decode(&anteriorCuerpo); err != nil {
		t.Fatal(err)
	}
	if anteriorRes.StatusCode != 200 || len(anteriorRes.Cookies()) != 1 || !strings.HasPrefix(anteriorCuerpo.Token, "csrf.") {
		t.Fatal("un navegador sin marcador no puede degradar el transporte a bearer")
	}
	if err := gestor.Revocar(ctx, anteriorRes.Cookies()[0].Value); err != nil {
		t.Fatal(err)
	}
	for _, caso := range []struct {
		csrf, origen, bearer string
		cookie               *http.Cookie
		estado               int
	}{
		{cuerpo.Token, "https://sgrc.prueba.test", "", cookie, 204},
		{"", "https://sgrc.prueba.test", "", cookie, 403},
		{cuerpo.Token, "https://atacante.test", "", cookie, 403},
		{cuerpo.Token, "", "", cookie, 403},
		{"", "", cuerpo.Token, nil, 401},
	} {
		res := request("POST", "/api/protegida", "", caso.csrf, caso.origen, caso.bearer, caso.cookie)
		if res.StatusCode != caso.estado {
			t.Fatalf("protección de sesión/CSRF: %d, esperado %d", res.StatusCode, caso.estado)
		}
	}
	// Los JWT de versiones anteriores tampoco se admiten como bearer.
	legacy, err := firmador.Firmar(&authdomain.Usuario{ID: id, Rol: authdomain.RolDocente}, false)
	if err != nil {
		t.Fatal(err)
	}
	if r := request("GET", "/api/mi-perfil", "", "", "", legacy, nil); r.StatusCode != 401 {
		t.Fatal("un JWT antiguo no puede saltarse sesiones")
	}
	// Dos sesiones independientes y revocación por dueño.
	segunda, err := gestor.Emitir(ctx, legacy, "", false)
	if err != nil {
		t.Fatal(err)
	}
	lista, err := gestor.Listar(ctx, id, cookie.Value)
	if err != nil || len(lista) != 2 {
		t.Fatalf("listar sesiones: %v", err)
	}
	for _, s := range lista {
		if !s.Actual {
			if err := gestor.RevocarID(ctx, uuid.NewString(), s.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := gestor.Validar(ctx, segunda.Token); err != nil {
		t.Fatal("no se puede revocar una sesión ajena")
	}
	if r := request("POST", "/api/auth/logout", "", cuerpo.Token, "https://sgrc.prueba.test", "", cookie); r.StatusCode != 204 {
		t.Fatalf("logout: %d", r.StatusCode)
	}
	if r := request("GET", "/api/mi-perfil", "", "", "", cookie.Value, nil); r.StatusCode != 401 {
		t.Fatal("la copia anterior al logout debe quedar revocada")
	}
	if _, err := gestor.Validar(ctx, segunda.Token); err != nil {
		t.Fatal("cerrar una sesión no debe cerrar otra")
	}
	var limiteAntes, creadaAntes time.Time
	if err := pool.QueryRow(ctx, `SELECT vence_en,creada_en FROM sesion WHERE usuario_id=$1 AND revocada_en IS NULL`, id).Scan(&limiteAntes, &creadaAntes); err != nil {
		t.Fatal(err)
	}
	perfil := request("PATCH", "/api/mi-perfil", `{"nombre":"Ana nueva","apellido":"Prueba"}`, "", "", segunda.Token, nil)
	if perfil.StatusCode != 200 {
		t.Fatalf("perfil: %d", perfil.StatusCode)
	}
	var limiteDespues, creadaDespues time.Time
	if err := pool.QueryRow(ctx, `SELECT vence_en,creada_en FROM sesion WHERE usuario_id=$1 AND revocada_en IS NULL`, id).Scan(&limiteDespues, &creadaDespues); err != nil {
		t.Fatal(err)
	}
	if !limiteAntes.Equal(limiteDespues) || !creadaAntes.Equal(creadaDespues) {
		t.Fatal("editar el perfil no debe prolongar la sesión")
	}
	password := request("POST", "/api/auth/cambiar-password", `{"passwordActual":"PasswordDePrueba2026!","passwordNueva":"OtraPasswordDePrueba2026!"}`, "", "", segunda.Token, nil)
	if password.StatusCode != 200 {
		t.Fatalf("cambio de contraseña: %d", password.StatusCode)
	}
	var nueva struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(password.Body).Decode(&nueva); err != nil {
		t.Fatal(err)
	}
	if r := request("GET", "/api/mi-perfil", "", "", "", segunda.Token, nil); r.StatusCode != 401 {
		t.Fatal("el cambio de contraseña debe invalidar la sesión anterior")
	}
	if r := request("GET", "/api/mi-perfil", "", "", "", nueva.Token, nil); r.StatusCode != 200 {
		t.Fatal("la sesión nueva debe llevar la versión nueva")
	}
	if err := pool.QueryRow(ctx, `SELECT vence_en,creada_en FROM sesion WHERE usuario_id=$1 AND revocada_en IS NULL`, id).Scan(&limiteDespues, &creadaDespues); err != nil {
		t.Fatal(err)
	}
	if !limiteAntes.Equal(limiteDespues) || !creadaAntes.Equal(creadaDespues) {
		t.Fatal("renovar credencial no debe extender el límite absoluto")
	}
	// Una credencial ociosa no se reactiva al volver a presentarla.
	gestor.Idle = time.Nanosecond
	if _, err := gestor.Validar(ctx, nueva.Token); !errors.Is(err, middleware.ErrSesionNoVigente) {
		t.Fatalf("expiración por inactividad: %v", err)
	}
}

func TestHardening_RecifradoAtomicoYRepetible(t *testing.T) {
	ctx := context.Background()
	_, _, dsn := postgresOperacional(t, ctx)
	pool := prepararRolesPrueba(t, dsn, rolesPrueba("recifrado"), false)
	equipo, cuenta := uuid.NewString(), uuid.NewString()
	anterior, _ := secretos.Nuevo(strings.Repeat("a", 48))
	jsonAnterior, _ := json.Marshal([]string{strings.Repeat("a", 48)})
	actual, err := secretos.NuevoConAnteriores(strings.Repeat("b", 48), string(jsonAnterior))
	if err != nil {
		t.Fatal(err)
	}
	credencial, _ := anterior.Cifrar("password-sintetica")
	evento, _ := anterior.Cifrar(`{"dato":"sintetico"}`)
	ejecutarCierreSQL(t, pool, `INSERT INTO equipo(id,nombre,tipo) VALUES($1,'Notebook','NOTEBOOK')`, equipo)
	ejecutarCierreSQL(t, pool, `INSERT INTO equipo_cuenta(id,equipo_id,usuario,clase,privilegio,tiene_password,password_cifrada) VALUES($1,$2,'Soporte','Local','ADMINISTRADOR',true,$3)`, cuenta, equipo, credencial)
	ejecutarCierreSQL(t, pool, `INSERT INTO evento_pendiente(tipo,clase,payload) VALUES('prueba','map[string]string',$1)`, evento)
	c, e, err := recifrarDatos(ctx, pool, actual, actual)
	if err != nil || c != 1 || e != 1 {
		t.Fatalf("recifrado: cuentas=%d eventos=%d err=%v", c, e, err)
	}
	var guardado string
	if err := pool.QueryRow(ctx, `SELECT password_cifrada FROM equipo_cuenta WHERE id=$1`, cuenta).Scan(&guardado); err != nil {
		t.Fatal(err)
	}
	soloNueva, _ := secretos.Nuevo(strings.Repeat("b", 48))
	if texto, err := soloNueva.DescifrarConContexto(guardado, "equipo_cuenta:"+equipo+":"+cuenta); err != nil || texto != "password-sintetica" {
		t.Fatalf("recuperación después de rotar: %v", err)
	}
	c, e, err = recifrarDatos(ctx, pool, actual, actual)
	if err != nil || c != 0 || e != 0 {
		t.Fatalf("repetir no debe volver a escribir datos: %v", err)
	}
	// Una clave faltante revierte también las filas que sí podían recifrarse.
	ejecutarCierreSQL(t, pool, `UPDATE equipo_cuenta SET password_cifrada=$2 WHERE id=$1`, cuenta, credencial)
	ejecutarCierreSQL(t, pool, `UPDATE evento_pendiente SET payload='ilegible'`)
	if _, _, err := recifrarDatos(ctx, pool, actual, actual); err == nil {
		t.Fatal("no se puede confirmar un recifrado parcial")
	}
	if err := pool.QueryRow(ctx, `SELECT password_cifrada FROM equipo_cuenta WHERE id=$1`, cuenta).Scan(&guardado); err != nil || guardado != credencial {
		t.Fatal("el error del evento debe revertir el cambio de credencial")
	}
}
