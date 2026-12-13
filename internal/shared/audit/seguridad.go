package audit

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

const (
	LoginAceptado         = "LOGIN_ACEPTADO"
	LoginRechazado        = "LOGIN_RECHAZADO"
	Logout                = "LOGOUT"
	SesionRevocada        = "SESION_REVOCADA"
	PasswordCambiada      = "PASSWORD_CAMBIADA"
	RolAsignado           = "ROL_ASIGNADO"
	MFARechazado          = "MFA_RECHAZADO"
	RecuperacionRechazada = "RECUPERACION_RECHAZADA"
	AccesoDenegado        = "ACCESO_DENEGADO"
	LimiteDeIntentos      = "LIMITE_DE_INTENTOS"
	EstructuraExportada   = "ESTRUCTURA_EXPORTADA"
	ControlAuditoria      = "AUDITORIA_CONTROL"

	Exito     = "exito"
	Rechazado = "rechazado"
	Error     = "error"
)

// EventoSeguridad es un contrato cerrado: no admite cuerpos HTTP, textos de
// error, emails, contraseñas, cookies o datos de autenticadores.
type EventoSeguridad struct {
	ActorID   string
	Accion    string
	Resultado string
	Codigo    string
	EntidadID string
	Omitidos  int64
}

type RegistroSeguridad interface {
	RegistrarSeguridad(context.Context, EventoSeguridad) error
}

func (e EventoSeguridad) Validar() error {
	if e.Omitidos < 0 || e.Omitidos > 1_000_000_000_000 || (e.Omitidos != 0 && e.Accion != ControlAuditoria) {
		return errors.New("conteo de seguridad inválido")
	}
	switch e.Accion {
	case LoginAceptado, LoginRechazado, Logout, SesionRevocada, PasswordCambiada,
		RolAsignado, MFARechazado, RecuperacionRechazada, AccesoDenegado,
		LimiteDeIntentos, ControlAuditoria:
	default:
		return errors.New("evento de seguridad desconocido")
	}
	switch e.Resultado {
	case Exito, Rechazado, Error:
	default:
		return errors.New("resultado de seguridad desconocido")
	}
	switch e.Codigo {
	case "", "credenciales", "google", "recuperacion", "mfa", "permiso", "sesion", "intentos", "operacion", "sistema":
	default:
		return errors.New("código de seguridad desconocido")
	}
	for _, id := range []string{e.ActorID, e.EntidadID} {
		if id != "" {
			if _, err := uuid.Parse(id); err != nil {
				return errors.New("identificador de seguridad inválido")
			}
		}
	}
	return nil
}
