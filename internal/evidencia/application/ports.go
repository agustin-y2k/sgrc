// Package application coordina evidencia y avisos sin conocer SQL o HTTP.
package application

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

type Tipo string

const (
	Evidencia Tipo = "evidencia"
	Alerta    Tipo = "alerta"
)

var ErrLeaseVencido = errors.New("la entrega pertenece a otro intento")

type Entrega struct {
	ID        string
	LeaseID   string
	Secuencia int64
	Datos     json.RawMessage
	Intentos  int
}

type Aviso struct {
	ID      string
	Regla   string
	Grupo   string
	Ventana time.Time
	Datos   json.RawMessage
}

type Estado struct {
	UltimoControl             *time.Time `json:"ultimoControl,omitempty"`
	EvidenciaPendiente        int64      `json:"evidenciaPendiente"`
	AlertasPendientes         int64      `json:"alertasPendientes"`
	PendienteDesde            *time.Time `json:"pendienteDesde,omitempty"`
	UltimaEvidenciaConfirmada *time.Time `json:"ultimaEvidenciaConfirmada,omitempty"`
	UltimaAlertaConfirmada    *time.Time `json:"ultimaAlertaConfirmada,omitempty"`
}

type AvisoVisible struct {
	ID           string     `json:"id"`
	Regla        string     `json:"regla"`
	Ventana      time.Time  `json:"ventana"`
	CreadoEn     time.Time  `json:"creadoEn"`
	ConfirmadoEn *time.Time `json:"confirmadoEn,omitempty"`
}

type Consulta interface {
	Estado(context.Context) (Estado, error)
	AvisosRecientes(context.Context) ([]AvisoVisible, error)
}

type Repositorio interface {
	PorEvaluar(context.Context, int) ([]Entrega, error)
	MarcarEvaluada(context.Context, string) error
	Reclamar(context.Context, Tipo, int, time.Duration) ([]Entrega, error)
	Confirmar(context.Context, Tipo, string, string) error
	Reintentar(context.Context, Tipo, string, string, string, time.Duration) error
	Contar(context.Context, string, string, time.Time, time.Time) (int64, error)
	CrearAviso(context.Context, Aviso) error
	Estado(context.Context) (Estado, error)
}

// Receptor confirma sólo una recepción con ID y huella coincidentes.
type Receptor interface {
	Entregar(context.Context, Tipo, Entrega) error
}

type FalloEntrega struct{ Codigo string }

func (e *FalloEntrega) Error() string { return "entrega de evidencia fallida: " + e.Codigo }
