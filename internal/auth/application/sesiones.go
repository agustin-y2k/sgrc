package application

import (
	"context"
	"time"
)

type SesionEmitida struct {
	Token, CSRF string
	Expira      time.Time
	Recordarme  bool
}

type SesionPublica struct {
	ID        string    `json:"id"`
	CreadaEn  time.Time `json:"creadaEn"`
	UltimoUso time.Time `json:"ultimoUso"`
	VenceEn   time.Time `json:"venceEn"`
	Actual    bool      `json:"actual"`
}

// Puerto de sesiones. No expone PostgreSQL, cookies, ni un proveedor concreto.
type GestorSesiones interface {
	Emitir(context.Context, string, string, bool) (SesionEmitida, error)
	Revocar(context.Context, string) error
	Listar(context.Context, string, string) ([]SesionPublica, error)
	RevocarID(context.Context, string, string) error
	TokenCSRF(string) string
}
