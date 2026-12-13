package application

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/agustin-y2k/sgrc/internal/shared/audit"
	"github.com/google/uuid"
)

type Politica struct {
	Ventana            time.Duration
	FallosPorOrigen    int64
	FallosPorSujeto    int64
	Revelaciones       int64
	ControlVencido     time.Duration
	ExportacionVencida time.Duration
}

func PoliticaInicial() Politica {
	return Politica{Ventana: 5 * time.Minute, FallosPorOrigen: 10, FallosPorSujeto: 5, Revelaciones: 10, ControlVencido: 3 * time.Minute, ExportacionVencida: 5 * time.Minute}
}

func (p Politica) Validar() error {
	if p.Ventana < time.Minute || p.Ventana > time.Hour || p.FallosPorOrigen < 2 || p.FallosPorSujeto < 2 || p.Revelaciones < 2 ||
		p.ControlVencido < 2*time.Minute || p.ExportacionVencida < time.Minute {
		return errors.New("política de alertas inválida")
	}
	return nil
}

type evento struct {
	ID        string    `json:"eventoId"`
	Fecha     time.Time `json:"fecha"`
	Actor     string    `json:"actorId"`
	Accion    string    `json:"accion"`
	Resultado string    `json:"resultado"`
	Origen    string    `json:"origenRef"`
	Sujeto    string    `json:"sujetoRef"`
	Omitidos  int64     `json:"omitidos"`
}

func (s *Servicio) registrarAviso(ctx context.Context, regla, grupo string, fecha time.Time, cantidad int64) error {
	id := uuid.NewString()
	ventana := fecha.UTC().Truncate(s.politica.Ventana)
	datos, err := json.Marshal(struct {
		Version  int       `json:"version"`
		ID       string    `json:"eventoId"`
		Regla    string    `json:"regla"`
		Grupo    string    `json:"grupo"`
		Ventana  time.Time `json:"ventana"`
		Cantidad int64     `json:"cantidadMinimaObservada"`
	}{1, id, regla, grupo, ventana, cantidad})
	if err != nil {
		return err
	}
	return s.repo.CrearAviso(ctx, Aviso{ID: id, Regla: regla, Grupo: grupo, Ventana: ventana, Datos: datos})
}

func (s *Servicio) evaluar(ctx context.Context, entrega Entrega) error {
	var e evento
	if json.Unmarshal(entrega.Datos, &e) != nil || e.ID != entrega.ID || e.Fecha.IsZero() {
		return &FalloEntrega{Codigo: "payload"}
	}
	if e.Accion == audit.ControlAuditoria && e.Omitidos > 0 {
		return s.registrarAviso(ctx, "REGISTRO_SATURADO", "sistema", e.Fecha, e.Omitidos)
	}
	switch e.Accion {
	case audit.RolAsignado, audit.RolPromovidoAAdmin, audit.RolDegradadoADocente,
		audit.AdminCreado, "MFA_RECUPERACION_INICIADA", audit.PasswordReseteada:
		if e.Resultado == audit.Exito {
			return s.registrarAviso(ctx, "CAMBIO_DE_ACCESO", e.ID, e.Fecha, 1)
		}
	}
	var reglas []struct {
		nombre, grupo string
		umbral        int64
	}
	if e.Resultado == audit.Rechazado {
		switch e.Accion {
		case audit.LoginRechazado, audit.LimiteDeIntentos, audit.MFARechazado, audit.RecuperacionRechazada:
			if e.Origen != "" {
				reglas = append(reglas, struct {
					nombre, grupo string
					umbral        int64
				}{"FALLOS_POR_ORIGEN", e.Origen, s.politica.FallosPorOrigen})
			}
			if e.Sujeto != "" {
				reglas = append(reglas, struct {
					nombre, grupo string
					umbral        int64
				}{"FALLOS_POR_SUJETO", e.Sujeto, s.politica.FallosPorSujeto})
			}
		}
	}
	if e.Accion == audit.PasswordDeEquipoRevelada && e.Resultado == audit.Exito && e.Actor != "" {
		reglas = append(reglas, struct {
			nombre, grupo string
			umbral        int64
		}{"REVELACIONES_MASIVAS", e.Actor, s.politica.Revelaciones})
	}
	// Eventos recientes incluyen commits concurrentes ya visibles. Una cola
	// recuperada tras una caída se evalúa por la fecha original de cada evento.
	hasta := e.Fecha
	ahora := s.ahora()
	if !hasta.After(ahora) && ahora.Sub(hasta) < s.politica.Ventana {
		hasta = ahora
	}
	for _, r := range reglas {
		n, err := s.repo.Contar(ctx, r.nombre, r.grupo, hasta.Add(-s.politica.Ventana), hasta.Add(time.Microsecond))
		if err != nil {
			return err
		}
		if n >= r.umbral {
			if err := s.registrarAviso(ctx, r.nombre, r.grupo, e.Fecha, n); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Servicio) ComprobarSalud(ctx context.Context, exportacionActiva bool) error {
	estado, err := s.repo.Estado(ctx)
	if err != nil {
		return err
	}
	ahora := s.ahora()
	if estado.UltimoControl == nil || ahora.Sub(*estado.UltimoControl) > s.politica.ControlVencido {
		if err := s.registrarAviso(ctx, "FUENTE_SIN_CONTROL", "sistema", ahora, 1); err != nil {
			return err
		}
	}
	if exportacionActiva && estado.PendienteDesde != nil && ahora.Sub(*estado.PendienteDesde) > s.politica.ExportacionVencida {
		return s.registrarAviso(ctx, "EXPORTACION_DETENIDA", "evidencia", ahora, estado.EvidenciaPendiente)
	}
	return nil
}
