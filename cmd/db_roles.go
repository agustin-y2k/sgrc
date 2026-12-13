package main

import (
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/agustin-y2k/sgrc/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/secure/precis"
)

// El aprovisionamiento pertenece al despliegue PostgreSQL, no al dominio ni a
// las migraciones de datos. No requiere extensiones o APIs de un proveedor.
type rolesDB struct {
	Propietario, Migrador, Aplicacion    string
	PasswordMigrador, PasswordAplicacion string
	Auditoria, PasswordAuditoria         string
}

func rolesDesdeEntorno() rolesDB {
	return rolesDB{
		Propietario: os.Getenv("DB_OWNER_ROLE"), Migrador: os.Getenv("DB_MIGRATOR_USER"),
		Aplicacion: os.Getenv("DB_APP_USER"), PasswordMigrador: os.Getenv("DB_MIGRATOR_PASSWORD"),
		PasswordAplicacion: os.Getenv("DB_APP_PASSWORD"),
		Auditoria:          os.Getenv("DB_AUDIT_USER"), PasswordAuditoria: os.Getenv("DB_AUDIT_PASSWORD"),
	}
}

func (r rolesDB) validar(admin string) error {
	identificador := regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	vistos := map[string]bool{admin: true, "public": true, "postgres": true}
	nombres := []string{r.Propietario, r.Migrador, r.Aplicacion}
	if r.Auditoria != "" || r.PasswordAuditoria != "" {
		nombres = append(nombres, r.Auditoria)
	}
	for _, nombre := range nombres {
		if !identificador.MatchString(nombre) || vistos[nombre] || strings.HasPrefix(nombre, "pg_") {
			return errors.New("configurar DB_OWNER_ROLE, DB_MIGRATOR_USER y DB_APP_USER con nombres propios, distintos entre sí y del administrador")
		}
		vistos[nombre] = true
	}
	for _, password := range []string{r.PasswordMigrador, r.PasswordAplicacion} {
		if len(password) < 32 || strings.Contains(strings.ToLower(password), "cambiar") {
			return errors.New("DB_MIGRATOR_PASSWORD y DB_APP_PASSWORD necesitan secretos aleatorios propios de al menos 32 bytes")
		}
	}
	if r.PasswordMigrador == r.PasswordAplicacion {
		return errors.New("las contraseñas de migración y ejecución deben ser diferentes")
	}
	if r.Auditoria != "" && (len(r.PasswordAuditoria) < 32 || strings.Contains(strings.ToLower(r.PasswordAuditoria), "cambiar") ||
		r.PasswordAuditoria == r.PasswordMigrador || r.PasswordAuditoria == r.PasswordAplicacion) {
		return errors.New("DB_AUDIT_PASSWORD necesita una clave aleatoria propia y distinta de al menos 32 bytes")
	}
	return nil
}

// Verificador SCRAM de PostgreSQL: la contraseña en claro no forma parte de
// una sentencia SQL ni de los logs del servidor. Mismas primitivas y perfil de
// normalización que el cliente pgx; la integración comprueba el login real.
func passwordSCRAM(password string) (string, error) {
	if normalizada, err := precis.OpaqueString.Bytes([]byte(password)); err == nil {
		password = string(normalizada)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	const iteraciones = 4096
	derivada, err := pbkdf2.Key(sha256.New, password, salt, iteraciones, 32)
	if err != nil {
		return "", err
	}
	mac := func(etiqueta string) []byte {
		h := hmac.New(sha256.New, derivada)
		_, _ = h.Write([]byte(etiqueta))
		return h.Sum(nil)
	}
	stored := sha256.Sum256(mac("Client Key"))
	b64 := base64.StdEncoding.EncodeToString
	return fmt.Sprintf("SCRAM-SHA-256$%d:%s$%s:%s", iteraciones, b64(salt), b64(stored[:]), b64(mac("Server Key"))), nil
}

func aprovisionarRoles(ctx context.Context, c *pgx.Conn, r rolesDB) error {
	var admin, base string
	if err := c.QueryRow(ctx, `SELECT current_user, current_database()`).Scan(&admin, &base); err != nil {
		return err
	}
	if err := r.validar(admin); err != nil {
		return err
	}
	tx, err := c.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	nombres := []string{r.Propietario, r.Migrador, r.Aplicacion}
	if r.Auditoria != "" {
		nombres = append(nombres, r.Auditoria)
	}
	for _, nombre := range nombres {
		var existe, elevado bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname=$1), EXISTS(SELECT 1 FROM pg_roles WHERE rolname=$1 AND (rolsuper OR rolcreaterole OR rolcreatedb OR rolreplication OR rolbypassrls))`, nombre).Scan(&existe, &elevado); err != nil {
			return err
		}
		if elevado {
			return fmt.Errorf("el rol %s ya tiene privilegios elevados: usar un rol nuevo", nombre)
		}
		id := pgx.Identifier{nombre}.Sanitize()
		if !existe {
			if _, err := tx.Exec(ctx, "CREATE ROLE "+id+" NOLOGIN NOINHERIT"); err != nil {
				return err
			}
		}
		var membresias int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM pg_auth_members m JOIN pg_roles r ON r.oid=m.member WHERE r.rolname=$1`, nombre).Scan(&membresias); err != nil {
			return err
		}
		// El migrador sólo puede ser miembro del propietario del esquema.
		var ajenas int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM pg_auth_members m JOIN pg_roles miembro ON miembro.oid=m.member JOIN pg_roles padre ON padre.oid=m.roleid WHERE miembro.rolname=$1 AND padre.rolname<>$2`, nombre, r.Propietario).Scan(&ajenas); err != nil {
			return err
		}
		if (nombre != r.Migrador && membresias != 0) || (nombre == r.Migrador && ajenas != 0) {
			return fmt.Errorf("el rol %s tiene membresías ajenas al despliegue", nombre)
		}
		if nombre == r.Propietario {
			if _, err := tx.Exec(ctx, "ALTER ROLE "+id+" NOLOGIN NOINHERIT"); err != nil {
				return err
			}
			continue
		}
		password := r.PasswordAplicacion
		if nombre == r.Migrador {
			password = r.PasswordMigrador
		}
		if nombre == r.Auditoria {
			password = r.PasswordAuditoria
		}
		verificador, err := passwordSCRAM(password)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "ALTER ROLE "+id+" LOGIN NOINHERIT PASSWORD '"+verificador+"'"); err != nil {
			return err
		}
	}
	owner, migrator, app := pgx.Identifier{r.Propietario}.Sanitize(), pgx.Identifier{r.Migrador}.Sanitize(), pgx.Identifier{r.Aplicacion}.Sanitize()
	for _, sql := range []string{
		"CREATE EXTENSION IF NOT EXISTS pgcrypto WITH SCHEMA public",
		"CREATE EXTENSION IF NOT EXISTS btree_gist WITH SCHEMA public",
		"GRANT " + owner + " TO " + migrator,
		"REVOKE CREATE ON SCHEMA public FROM PUBLIC",
		"ALTER SCHEMA public OWNER TO " + owner,
		"GRANT USAGE ON SCHEMA public TO " + app,
		"GRANT CONNECT ON DATABASE " + pgx.Identifier{base}.Sanitize() + " TO " + migrator + ", " + app,
		"REVOKE CREATE, TEMPORARY ON DATABASE " + pgx.Identifier{base}.Sanitize() + " FROM PUBLIC",
	} {
		if _, err := tx.Exec(ctx, sql); err != nil {
			return err
		}
	}
	if r.Auditoria != "" {
		if _, err := tx.Exec(ctx, "GRANT CONNECT ON DATABASE "+pgx.Identifier{base}.Sanitize()+" TO "+pgx.Identifier{r.Auditoria}.Sanitize()); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// Adoptar es una acción explícita para una base SGRC existente. No usa
// REASSIGN OWNED: nunca cambia objetos de otras bases o esquemas compartidos.
func adoptarEsquema(ctx context.Context, c *pgx.Conn, owner string) error {
	if owner == "" {
		return errors.New("falta DB_OWNER_ROLE")
	}
	tx, err := c.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tablas, funcionesPermitidas, err := objetosDeMigraciones()
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT c.relname, c.relkind::text FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind IN ('r','p','S','v','m') AND (c.relkind<>'S' OR NOT EXISTS(SELECT 1 FROM pg_depend d WHERE d.classid='pg_class'::regclass AND d.objid=c.oid AND d.deptype IN ('a','i'))) ORDER BY CASE WHEN c.relkind IN ('r','p') THEN 0 ELSE 1 END,c.relname`)
	if err != nil {
		return err
	}
	type objeto struct{ nombre, tipo string }
	var objetos []objeto
	for rows.Next() {
		var o objeto
		if err := rows.Scan(&o.nombre, &o.tipo); err != nil {
			rows.Close()
			return err
		}
		objetos = append(objetos, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, o := range objetos {
		if !tablas[o.nombre] {
			return fmt.Errorf("public contiene un objeto ajeno a las migraciones SGRC (%s); se cancela la adopción", o.nombre)
		}
		tipo := map[string]string{"r": "TABLE", "p": "TABLE", "S": "SEQUENCE", "v": "VIEW", "m": "MATERIALIZED VIEW"}[o.tipo]
		if _, err := tx.Exec(ctx, "ALTER "+tipo+" "+pgx.Identifier{"public", o.nombre}.Sanitize()+" OWNER TO "+pgx.Identifier{owner}.Sanitize()); err != nil {
			return err
		}
	}
	rows, err = tx.Query(ctx, `SELECT p.proname,p.oid::regprocedure::text FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='public' AND NOT EXISTS(SELECT 1 FROM pg_depend d WHERE d.classid='pg_proc'::regclass AND d.objid=p.oid AND d.deptype='e')`)
	if err != nil {
		return err
	}
	var funciones []string
	for rows.Next() {
		var nombre, f string
		if err := rows.Scan(&nombre, &f); err != nil {
			rows.Close()
			return err
		}
		if !funcionesPermitidas[nombre] {
			rows.Close()
			return fmt.Errorf("public contiene una función ajena a las migraciones SGRC (%s); se cancela la adopción", nombre)
		}
		funciones = append(funciones, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, f := range funciones {
		if _, err := tx.Exec(ctx, "ALTER FUNCTION "+f+" OWNER TO "+pgx.Identifier{owner}.Sanitize()); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func objetosDeMigraciones() (map[string]bool, map[string]bool, error) {
	tablas := map[string]bool{"goose_db_version": true}
	funciones := map[string]bool{}
	archivos, err := migrations.FS.ReadDir(".")
	if err != nil {
		return nil, nil, err
	}
	patronTabla := regexp.MustCompile(`(?im)^\s*CREATE\s+(?:OR\s+REPLACE\s+)?(?:TABLE|(?:MATERIALIZED\s+)?VIEW|SEQUENCE)\s+(?:IF\s+NOT\s+EXISTS\s+)?([a-z_][a-z0-9_]*)`)
	patronFuncion := regexp.MustCompile(`(?im)^\s*CREATE\s+(?:OR\s+REPLACE\s+)?FUNCTION\s+([a-z_][a-z0-9_]*)`)
	for _, f := range archivos {
		sql, err := migrations.FS.ReadFile(f.Name())
		if err != nil {
			return nil, nil, err
		}
		for _, m := range patronTabla.FindAllSubmatch(sql, -1) {
			tablas[string(m[1])] = true
		}
		for _, m := range patronFuncion.FindAllSubmatch(sql, -1) {
			funciones[string(m[1])] = true
		}
	}
	return tablas, funciones, nil
}

func ejecutarDB(args []string, dsn string) int {
	if len(args) != 3 || (args[2] != "provision" && args[2] != "adopt") {
		fmt.Fprintln(os.Stderr, "Uso: sgrc-app db [provision|adopt]. adopt requiere una base dedicada al SGRC y backup verificado.")
		return 2
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancelar()
	c, err := pgx.Connect(ctx, dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "no se pudo conectar para administrar roles")
		return 1
	}
	defer func() { _ = c.Close(ctx) }()
	if args[2] == "adopt" {
		err = adoptarEsquema(ctx, c, os.Getenv("DB_OWNER_ROLE"))
	} else {
		err = aprovisionarRoles(ctx, c, rolesDesdeEntorno())
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "administración de roles: %v\n", err)
		return 1
	}
	return 0
}

// Una configuración accidentalmente privilegiada se rechaza antes de servir
// requests. Esta comprobación no realiza DDL ni modifica permisos.
func verificarRolDeEjecucion(ctx context.Context, pool *pgxpool.Pool) error {
	var inseguro bool
	err := pool.QueryRow(ctx, `SELECT r.rolsuper OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication OR r.rolbypassrls
	 OR EXISTS(SELECT 1 FROM pg_auth_members m WHERE m.member=r.oid)
	 OR has_schema_privilege(current_user,'public','CREATE')
 OR has_database_privilege(current_user,current_database(),'CREATE,TEMPORARY')
 OR EXISTS(SELECT 1 FROM pg_namespace n WHERE n.nspowner=r.oid)
	 OR EXISTS(SELECT 1 FROM pg_database d WHERE d.datname=current_database() AND d.datdba=r.oid)
	 OR EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relowner=r.oid)
	 OR has_table_privilege(current_user,'public.audit_log','UPDATE,DELETE,TRUNCATE')
	 OR has_any_column_privilege(current_user,'public.audit_log','UPDATE')
	 OR has_table_privilege(current_user,'public.auditoria_envio','INSERT,UPDATE,DELETE,TRUNCATE')
	 OR has_any_column_privilege(current_user,'public.auditoria_envio','INSERT,UPDATE')
	 OR has_table_privilege(current_user,'public.auditoria_aviso','INSERT,UPDATE,DELETE,TRUNCATE')
	 OR has_any_column_privilege(current_user,'public.auditoria_aviso','INSERT,UPDATE')
	 OR has_table_privilege(current_user,'public.auditoria_salida_estado','INSERT,UPDATE,DELETE,TRUNCATE')
	 OR has_any_column_privilege(current_user,'public.auditoria_salida_estado','INSERT,UPDATE')
	 OR has_table_privilege(current_user,'public.goose_db_version','INSERT,UPDATE,DELETE,TRUNCATE')
	 FROM pg_roles r WHERE r.rolname=current_user`).Scan(&inseguro)
	if err != nil {
		return fmt.Errorf("no se pudo verificar el rol de ejecución: %w", err)
	}
	if inseguro {
		return errors.New("el usuario de la API tiene privilegios de administración; aplicar la transición de docs/19-hardening-inmediato.md")
	}
	return nil
}
