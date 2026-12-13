package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/agustin-y2k/sgrc/internal/evidencia/application"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepo struct{ pool *pgxpool.Pool }

func NuevoPostgresRepo(pool *pgxpool.Pool) *PostgresRepo { return &PostgresRepo{pool: pool} }

func tabla(tipo application.Tipo) (string, string, error) {
	switch tipo {
	case application.Evidencia:
		return "public.auditoria_envio", "evento_id", nil
	case application.Alerta:
		return "public.auditoria_aviso", "id", nil
	}
	return "", "", errors.New("tipo de entrega desconocido")
}

func (r *PostgresRepo) Reclamar(ctx context.Context, tipo application.Tipo, maximo int, lease time.Duration) ([]application.Entrega, error) {
	t, id, err := tabla(tipo)
	if err != nil {
		return nil, err
	}
	if maximo < 1 || maximo > 100 || lease < time.Second || lease > 5*time.Minute {
		return nil, errors.New("reclamo de entrega inválido")
	}
	secuencia := "0::bigint"
	if tipo == application.Evidencia {
		secuencia = "q.secuencia"
	}
	// Los identificadores provienen del catálogo anterior, nunca del request.
	consulta := fmt.Sprintf(`WITH elegidas AS (
 SELECT %[2]s FROM %[1]s WHERE confirmado_en IS NULL AND proximo_intento<=now()
 AND (retenido_hasta IS NULL OR retenido_hasta<=now()) ORDER BY proximo_intento,creada_en,%[2]s
 LIMIT $1 FOR UPDATE SKIP LOCKED
 ) UPDATE %[1]s q SET lease_id=$2,retenido_hasta=now()+make_interval(secs=>$3::double precision)
 FROM elegidas e WHERE q.%[2]s=e.%[2]s RETURNING q.%[2]s::text,q.lease_id::text,%[3]s,q.datos,q.intentos`, t, id, secuencia)
	rows, err := r.pool.Query(ctx, consulta, maximo, uuid.NewString(), lease.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	resultado := []application.Entrega{}
	for rows.Next() {
		var e application.Entrega
		if err := rows.Scan(&e.ID, &e.LeaseID, &e.Secuencia, &e.Datos, &e.Intentos); err != nil {
			return nil, err
		}
		resultado = append(resultado, e)
	}
	return resultado, rows.Err()
}

func (r *PostgresRepo) Confirmar(ctx context.Context, tipo application.Tipo, id, lease string) error {
	t, pk, err := tabla(tipo)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := fmt.Sprintf(`UPDATE %s SET confirmado_en=clock_timestamp(),ultimo_codigo=NULL,lease_id=NULL,retenido_hasta=NULL
 WHERE %s=$1 AND lease_id=$2 AND confirmado_en IS NULL AND retenido_hasta>now()`, t, pk)
	tag, err := tx.Exec(ctx, q, id, lease)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return application.ErrLeaseVencido
	}
	_, err = tx.Exec(ctx, `INSERT INTO public.auditoria_salida_estado(destino,ultimo_intento,ultimo_exito)
 VALUES($1,now(),now()) ON CONFLICT(destino) DO UPDATE SET ultimo_intento=now(),ultimo_exito=now(),ultimo_codigo=NULL`, string(tipo))
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *PostgresRepo) Reintentar(ctx context.Context, tipo application.Tipo, id, lease, codigo string, espera time.Duration) error {
	t, pk, err := tabla(tipo)
	if err != nil {
		return err
	}
	switch codigo {
	case "payload", "transporte", "configuracion", "estado-http", "recibo", "persistencia":
	default:
		codigo = "transporte"
	}
	if espera < time.Second || espera > 30*time.Minute {
		return errors.New("espera de reintento inválida")
	}
	q := fmt.Sprintf(`UPDATE %s SET intentos=intentos+1,ultimo_codigo=$3,
 proximo_intento=now()+make_interval(secs=>$4::double precision),lease_id=NULL,retenido_hasta=NULL
 WHERE %s=$1 AND lease_id=$2 AND confirmado_en IS NULL AND retenido_hasta>now()`, t, pk)
	tag, err := r.pool.Exec(ctx, q, id, lease, codigo, espera.Seconds())
	if err == nil && tag.RowsAffected() != 1 {
		return application.ErrLeaseVencido
	}
	return err
}

func (r *PostgresRepo) CrearAviso(ctx context.Context, a application.Aviso) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO public.auditoria_aviso(id,regla,agrupacion,ventana,datos)
 VALUES($1,$2,$3,$4,$5) ON CONFLICT(regla,agrupacion,ventana) DO NOTHING`, a.ID, a.Regla, a.Grupo, a.Ventana, []byte(a.Datos))
	return err
}

func (r *PostgresRepo) Contar(ctx context.Context, regla, grupo string, desde, hasta time.Time) (int64, error) {
	var consulta string
	switch regla {
	case "FALLOS_POR_ORIGEN", "FALLOS_POR_SUJETO":
		col := "origen_ref"
		if regla == "FALLOS_POR_SUJETO" {
			col = "sujeto_ref"
		}
		consulta = `SELECT count(*) FROM public.audit_log WHERE categoria='seguridad' AND resultado='rechazado'
 AND accion IN ('LOGIN_RECHAZADO','LIMITE_DE_INTENTOS','MFA_RECHAZADO','RECUPERACION_RECHAZADA')
 AND ` + col + `=$1 AND creado_en>=$2 AND creado_en<$3`
	case "REVELACIONES_MASIVAS":
		consulta = `SELECT count(DISTINCT entidad_id) FROM public.audit_log WHERE categoria='seguridad'
 AND accion='PASSWORD_DE_EQUIPO_REVELADA' AND resultado='exito' AND usuario_id=$1::uuid AND creado_en>=$2 AND creado_en<$3`
	default:
		return 0, errors.New("regla de conteo desconocida")
	}
	var n int64
	err := r.pool.QueryRow(ctx, consulta, grupo, desde, hasta).Scan(&n)
	return n, err
}

func (r *PostgresRepo) Estado(ctx context.Context) (application.Estado, error) {
	var e application.Estado
	err := r.pool.QueryRow(ctx, `SELECT
 (SELECT max(creado_en) FROM public.audit_log WHERE categoria='control' AND accion='AUDITORIA_CONTROL'),
 (SELECT count(*) FROM public.auditoria_envio WHERE confirmado_en IS NULL),
 (SELECT count(*) FROM public.auditoria_aviso WHERE confirmado_en IS NULL),
 (SELECT min(creada_en) FROM public.auditoria_envio WHERE confirmado_en IS NULL),
 (SELECT ultimo_exito FROM public.auditoria_salida_estado WHERE destino='evidencia'),
 (SELECT ultimo_exito FROM public.auditoria_salida_estado WHERE destino='alerta')`).Scan(
		&e.UltimoControl, &e.EvidenciaPendiente, &e.AlertasPendientes, &e.PendienteDesde, &e.UltimaEvidenciaConfirmada, &e.UltimaAlertaConfirmada)
	return e, err
}

func (r *PostgresRepo) PorEvaluar(ctx context.Context, maximo int) ([]application.Entrega, error) {
	if maximo < 1 || maximo > 100 {
		return nil, errors.New("lote de evaluación inválido")
	}
	rows, err := r.pool.Query(ctx, `SELECT evento_id::text,secuencia,datos FROM public.auditoria_envio WHERE evaluada_en IS NULL ORDER BY secuencia LIMIT $1`, maximo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	filas := []application.Entrega{}
	for rows.Next() {
		var e application.Entrega
		if err := rows.Scan(&e.ID, &e.Secuencia, &e.Datos); err != nil {
			return nil, err
		}
		filas = append(filas, e)
	}
	return filas, rows.Err()
}
func (r *PostgresRepo) MarcarEvaluada(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx, `UPDATE public.auditoria_envio SET evaluada_en=clock_timestamp() WHERE evento_id=$1 AND evaluada_en IS NULL`, id)
	return err
}
func (r *PostgresRepo) AvisosRecientes(ctx context.Context) ([]application.AvisoVisible, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text,regla,ventana,creada_en,confirmado_en FROM public.auditoria_aviso ORDER BY creada_en DESC,id LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	avisos := []application.AvisoVisible{}
	for rows.Next() {
		var a application.AvisoVisible
		if err := rows.Scan(&a.ID, &a.Regla, &a.Ventana, &a.CreadoEn, &a.ConfirmadoEn); err != nil {
			return nil, err
		}
		avisos = append(avisos, a)
	}
	return avisos, rows.Err()
}
