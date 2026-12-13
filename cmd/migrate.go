package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	// El driver de database/sql que necesita goose.
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/agustin-y2k/sgrc/migrations"
)

// El esquema se aplica como operación de despliegue, con credenciales propias.

// timeoutMigraciones acota el arranque: si la base no responde o alguien dejó
// una transacción abierta sobre las tablas, el contenedor tiene que fallar
// con un mensaje claro en vez de quedarse colgado para siempre en un estado
// donde el healthcheck tampoco dice nada útil.
const timeoutMigraciones = 2 * time.Minute

func migrarConRoles(ctx context.Context, dsn, propietario, aplicacion string) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("abriendo la conexión para migrar: %w", err)
	}
	defer db.Close()
	// SET ROLE y el lock de sesión deben permanecer en la misma conexión.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := configurarGoose(); err != nil {
		return err
	}

	ctx, cancelar := context.WithTimeout(ctx, timeoutMigraciones)
	defer cancelar()
	if propietario != "" {
		if _, err := db.ExecContext(ctx, "SET ROLE "+pgx.Identifier{propietario}.Sanitize()); err != nil {
			return err
		}
	}
	if _, err := db.ExecContext(ctx, `SET search_path=public,pg_catalog`); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `SELECT pg_advisory_lock(1397183043)`); err != nil {
		return err
	}

	if err := goose.UpContext(ctx, db, "."); err != nil {
		return fmt.Errorf("aplicando migraciones: %w", err)
	}
	if aplicacion != "" {
		if err := permisosDeEjecucion(ctx, db, aplicacion); err != nil {
			return err
		}
	}
	if auditoria := os.Getenv("DB_AUDIT_USER"); auditoria != "" {
		if err := permisosDeAuditoria(ctx, db, auditoria, aplicacion); err != nil {
			return err
		}
	}
	return nil
}

func permisosDeEjecucion(ctx context.Context, db *sql.DB, aplicacion string) error {
	rol := pgx.Identifier{aplicacion}.Sanitize()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Sin permisos por defecto: cada despliegue aplica la política al esquema
	// ya migrado. La API nunca hereda ownership o capacidad para migrar.
	for _, sentencia := range []string{
		"REVOKE ALL ON ALL TABLES IN SCHEMA public FROM " + rol,
		"GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO " + rol,
		"REVOKE INSERT, UPDATE, DELETE ON public.goose_db_version FROM " + rol,
		"REVOKE UPDATE, DELETE ON public.audit_log FROM " + rol,
		"REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON public.auditoria_envio, public.auditoria_aviso, public.auditoria_salida_estado FROM " + rol,
		"GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO " + rol,
		"REVOKE ALL ON ALL TABLES IN SCHEMA public FROM PUBLIC",
		"REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM PUBLIC",
		"REVOKE CREATE ON SCHEMA public FROM PUBLIC, " + rol,
		"GRANT USAGE ON SCHEMA public TO " + rol,
	} {
		if _, err := tx.ExecContext(ctx, sentencia); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func ultimaVersionEmbebida() (int64, error) {
	archivos, err := migrations.FS.ReadDir(".")
	if err != nil {
		return 0, err
	}
	var ultima int64
	for _, f := range archivos {
		prefijo, _, _ := strings.Cut(f.Name(), "_")
		v, err := strconv.ParseInt(prefijo, 10, 64)
		if err != nil {
			return 0, err
		}
		if v > ultima {
			ultima = v
		}
	}
	return ultima, nil
}

func verificarEsquema(ctx context.Context, pool *pgxpool.Pool) error {
	esperada, err := ultimaVersionEmbebida()
	if err != nil {
		return err
	}
	var actual int64
	err = pool.QueryRow(ctx, `SELECT coalesce(max(version_id),0) FROM (SELECT DISTINCT ON (version_id) version_id,is_applied FROM public.goose_db_version ORDER BY version_id,id DESC) v WHERE is_applied`).Scan(&actual)
	if err != nil {
		return fmt.Errorf("no se pudo leer la versión; ejecutar el servicio migrate antes de iniciar la API")
	}
	if actual != esperada {
		return fmt.Errorf("versión %d; este binario requiere %d. Ejecutar migrate con la imagen de este despliegue", actual, esperada)
	}
	return nil
}

// configurarGoose lo apunta al esquema embebido en el binario y unifica su
// salida con la del resto del arranque, para que las líneas de la migración
// no aparezcan con otro formato en medio del log.
func configurarGoose() error {
	goose.SetBaseFS(migrations.FS)
	goose.SetLogger(log.Default())
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("configurando goose: %w", err)
	}
	return nil
}

func esInvocacionDeMigrate(args []string) bool {
	return len(args) > 1 && args[1] == "migrate"
}

// ejecutarMigrate atiende `sgrc-app migrate status` y `sgrc-app migrate up`,
// para poder mirar y forzar el estado del esquema sin levantar la aplicación.
func ejecutarMigrate(args []string, dsn string) int {
	accion := "status"
	if len(args) > 2 {
		accion = args[2]
	}
	if accion == "up" {
		owner, app := os.Getenv("DB_OWNER_ROLE"), os.Getenv("DB_APP_USER")
		if owner == "" || app == "" {
			fmt.Fprintln(os.Stderr, "migrate up requiere DB_OWNER_ROLE y DB_APP_USER")
			return 2
		}
		if err := migrarConRoles(context.Background(), dsn, owner, app); err != nil {
			fmt.Fprintf(os.Stderr, "no se pudo migrar: %v\n", err)
			return 1
		}
		return 0
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "no se pudo abrir la conexión: %v\n", err)
		return 1
	}
	defer db.Close()

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	ctx, cancelar := context.WithTimeout(context.Background(), timeoutMigraciones)
	defer cancelar()
	propietario := os.Getenv("DB_OWNER_ROLE")
	if propietario == "" {
		fmt.Fprintln(os.Stderr, "migrate status requiere DB_OWNER_ROLE")
		return 2
	}
	if _, err := db.ExecContext(ctx, "SET ROLE "+pgx.Identifier{propietario}.Sanitize()); err != nil {
		fmt.Fprintln(os.Stderr, "no se pudo asumir el propietario para consultar migraciones")
		return 1
	}

	if err := configurarGoose(); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}

	switch accion {
	case "status":
		err = goose.StatusContext(ctx, db, ".")
	default:
		fmt.Fprintf(os.Stderr, "acción desconocida: %q. Uso: sgrc-app migrate [status|up]\n", accion)
		return 2
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	return 0
}
