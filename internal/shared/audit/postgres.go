package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/agustin-y2k/sgrc/internal/shared/pgtransaccion"
	"github.com/agustin-y2k/sgrc/internal/shared/trazabilidad"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresAuditor escribe cada Entrada en audit_log.
type PostgresAuditor struct {
	pool *pgxpool.Pool
}

func NewPostgresAuditor(pool *pgxpool.Pool) *PostgresAuditor {
	return &PostgresAuditor{pool: pool}
}

func (a *PostgresAuditor) Registrar(ctx context.Context, e Entrada) error {
	var detalle []byte
	if len(e.Detalle) > 0 {
		b, err := json.Marshal(e.Detalle)
		if err != nil {
			return fmt.Errorf("serializando detalle de auditoría: %w", err)
		}
		detalle = b
	}

	var ip *string
	if e.IPOrigen != "" {
		ip = &e.IPOrigen
	}

	datos := trazabilidad.De(ctx)
	_, err := pgtransaccion.Con(ctx, a.pool).Exec(ctx, `
		INSERT INTO public.audit_log (usuario_id, accion, entidad, entidad_id, detalle, ip_origen,
 categoria,resultado,solicitud_id,sesion_id,origen_ref,sujeto_ref)
		VALUES ($1, $2, $3, $4, $5, $6::inet,COALESCE(NULLIF($7,''),'negocio'),
 COALESCE(NULLIF($8,''),'exito'),NULLIF($9,'')::uuid,NULLIF($10,'')::uuid,NULLIF($11,''),NULLIF($12,''))
	`, e.UsuarioID, e.Accion, e.Entidad, e.EntidadID, detalle, ip, e.Categoria, e.Resultado,
		datos.SolicitudID, datos.SesionID, datos.OrigenRef, datos.SujetoRef)
	if err != nil {
		return fmt.Errorf("insertando audit_log: %w", err)
	}
	return nil
}

func (a *PostgresAuditor) RegistrarSeguridad(ctx context.Context, e EventoSeguridad) error {
	if err := e.Validar(); err != nil {
		return err
	}
	actor := e.ActorID
	if actor == "" {
		actor = uuid.Nil.String()
	}
	var id *string
	if e.EntidadID != "" {
		id = &e.EntidadID
	}
	detalle := map[string]any{"codigo": e.Codigo}
	if e.Accion == ControlAuditoria {
		detalle["omitidos"] = e.Omitidos
	}
	return a.Registrar(ctx, Entrada{UsuarioID: actor, Accion: e.Accion, Entidad: "seguridad",
		EntidadID: id, Categoria: "seguridad", Resultado: e.Resultado, Detalle: detalle})
}
