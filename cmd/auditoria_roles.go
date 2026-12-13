package main

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// El exportador puede confirmar entregas, pero no reescribir sus payloads,
// los registros originales ni los datos operativos de la institución.
func permisosDeAuditoria(ctx context.Context, db *sql.DB, nombre, aplicacion string) error {
	if !regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`).MatchString(nombre) || nombre == aplicacion || strings.HasPrefix(nombre, "pg_") {
		return errors.New("DB_AUDIT_USER debe ser un rol propio y diferente del de ejecución")
	}
	rol := pgx.Identifier{nombre}.Sanitize()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var elevado bool
	if err := tx.QueryRowContext(ctx, `SELECT NOT rolcanlogin OR rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls
 OR EXISTS(SELECT 1 FROM pg_auth_members WHERE member=pg_roles.oid)
 OR EXISTS(SELECT 1 FROM pg_namespace WHERE nspowner=pg_roles.oid)
 OR EXISTS(SELECT 1 FROM pg_class WHERE relowner=pg_roles.oid)
 FROM pg_roles WHERE rolname=$1`, nombre).Scan(&elevado); err != nil {
		return err
	}
	if elevado {
		return errors.New("el rol de auditoría tiene privilegios elevados o membresías")
	}
	for _, sentencia := range []string{
		"REVOKE ALL ON ALL TABLES IN SCHEMA public FROM " + rol,
		"REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM " + rol,
		"REVOKE CREATE ON SCHEMA public FROM " + rol,
		"GRANT USAGE ON SCHEMA public TO " + rol,
		"GRANT SELECT ON public.goose_db_version, public.auditoria_envio, public.auditoria_aviso, public.auditoria_salida_estado TO " + rol,
		"GRANT SELECT(id,usuario_id,accion,entidad_id,categoria,resultado,creado_en,origen_ref,sujeto_ref) ON public.audit_log TO " + rol,
		"GRANT UPDATE(lease_id,retenido_hasta,proximo_intento,confirmado_en,intentos,ultimo_codigo) ON public.auditoria_envio,public.auditoria_aviso TO " + rol,
		"GRANT UPDATE(evaluada_en) ON public.auditoria_envio TO " + rol,
		"GRANT INSERT ON public.auditoria_aviso,public.auditoria_salida_estado TO " + rol,
		"GRANT UPDATE(ultimo_intento,ultimo_exito,ultimo_codigo) ON public.auditoria_salida_estado TO " + rol,
	} {
		if _, err := tx.ExecContext(ctx, sentencia); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func verificarRolDeAuditoria(ctx context.Context, pool *pgxpool.Pool) error {
	var inseguro bool
	err := pool.QueryRow(ctx, `SELECT r.rolsuper OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication OR r.rolbypassrls
 OR NOT has_column_privilege(current_user,'public.audit_log','accion','SELECT')
 OR has_column_privilege(current_user,'public.audit_log','detalle','SELECT')
 OR has_column_privilege(current_user,'public.audit_log','ip_origen','SELECT')
 OR NOT has_table_privilege(current_user,'public.auditoria_envio','SELECT')
 OR NOT has_table_privilege(current_user,'public.auditoria_aviso','SELECT')
 OR NOT has_table_privilege(current_user,'public.auditoria_aviso','INSERT')
 OR NOT has_table_privilege(current_user,'public.auditoria_salida_estado','SELECT')
 OR NOT has_table_privilege(current_user,'public.auditoria_salida_estado','INSERT')
 OR NOT has_column_privilege(current_user,'public.auditoria_envio','confirmado_en','UPDATE')
 OR NOT has_column_privilege(current_user,'public.auditoria_aviso','confirmado_en','UPDATE')
 OR EXISTS(SELECT 1 FROM pg_auth_members WHERE member=r.oid)
 OR has_schema_privilege(current_user,'public','CREATE')
 OR has_database_privilege(current_user,current_database(),'CREATE,TEMPORARY')
 OR EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relowner=r.oid)
 OR EXISTS(SELECT 1 FROM pg_namespace WHERE nspowner=r.oid)
 OR EXISTS(SELECT 1 FROM pg_database WHERE datname=current_database() AND datdba=r.oid)
 OR EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relkind IN ('r','p')
   AND c.relname NOT IN ('auditoria_envio','auditoria_aviso','auditoria_salida_estado')
   AND (has_table_privilege(current_user,c.oid,'INSERT,UPDATE,DELETE,TRUNCATE') OR has_any_column_privilege(current_user,c.oid,'INSERT,UPDATE')))
 OR has_any_column_privilege(current_user,'public.auditoria_envio','INSERT')
 OR has_column_privilege(current_user,'public.auditoria_envio','datos','UPDATE')
 OR has_column_privilege(current_user,'public.auditoria_envio','evento_id','UPDATE')
 OR has_column_privilege(current_user,'public.auditoria_envio','secuencia','UPDATE')
	 OR has_table_privilege(current_user,'public.auditoria_envio','DELETE,TRUNCATE')
 OR has_column_privilege(current_user,'public.auditoria_aviso','datos','UPDATE')
 OR has_column_privilege(current_user,'public.auditoria_aviso','regla','UPDATE')
 OR has_column_privilege(current_user,'public.auditoria_aviso','id','UPDATE')
 OR has_table_privilege(current_user,'public.auditoria_aviso','DELETE,TRUNCATE')
	 OR has_column_privilege(current_user,'public.auditoria_aviso','agrupacion','UPDATE')
	 OR has_column_privilege(current_user,'public.auditoria_aviso','ventana','UPDATE')
 OR has_table_privilege(current_user,'public.auditoria_salida_estado','DELETE,TRUNCATE')
 FROM pg_roles r WHERE rolname=current_user`).Scan(&inseguro)
	if err != nil {
		return errors.New("no se pudieron verificar los permisos del exportador de auditoría")
	}
	if inseguro {
		return errors.New("el exportador de auditoría tiene privilegios incompatibles con su función")
	}
	return nil
}
