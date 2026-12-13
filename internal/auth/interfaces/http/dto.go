// Package http expone las rutas Fiber de auth — ver docs/08-api-spec.yaml
// para el contrato completo de cada endpoint.
package http

import (
	"time"

	"github.com/agustin-y2k/sgrc/internal/auth/application"
	"github.com/agustin-y2k/sgrc/internal/auth/domain"
	"github.com/agustin-y2k/sgrc/internal/shared/autorizacion"
	"github.com/agustin-y2k/sgrc/internal/shared/paginacion"
)

// ── Requests ────────────────────────────────────────────────────────────

type registroRequest struct {
	Nombre   string `json:"nombre"`
	Apellido string `json:"apellido"`
	Email    string `json:"email"`
	Password string `json:"password"`
	// Con qué cargo se registra y si se ofrece como titular o suplente: los
	// dos obligatorios, para los dos cargos (RF-01.3).
	CargoSolicitado string `json:"cargoSolicitado"` // DOCENTE | ADMIN_SISTEMA
	RolSolicitado   string `json:"rolSolicitado"`   // TITULAR | SUPLENTE
	// Qué va a dictar. Siguen siendo opcionales: quien todavía no lo sepa se
	// registra igual y lo arregla con el Admin. Se ignoran si el cargo es
	// ADMIN_SISTEMA. Ver RF-01.3 / RF-02.6.
	CursoSolicitado   string `json:"cursoSolicitado,omitempty"`
	MateriaSolicitada string `json:"materiaSolicitada,omitempty"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	// Recordarme es la casilla "mantener la sesión iniciada" (RF-01.13).
	// Ausente = false: la sesión larga se pide explícitamente, nunca por
	// omisión, porque en las máquinas compartidas de la escuela dejarla
	// abierta un mes es el escenario que hay que evitar.
	Recordarme bool `json:"recordarme,omitempty"`
}

// googleLoginRequest lleva el ID token que el navegador recibió de Google.
type googleLoginRequest struct {
	Credential string `json:"credential"`
	// Misma casilla que en el ingreso con contraseña: es una sola en la
	// pantalla y vale para los dos caminos.
	Recordarme bool `json:"recordarme,omitempty"`
}

// googleRegistroRequest es el login con Google más lo único que el token no
// puede traer: qué va a dictar la persona (RF-01.3) y, si quiere corregirlo,
// su nombre tal como figura en la escuela.
type googleRegistroRequest struct {
	Credential string `json:"credential"`
	// Opcionales: vacíos, se usan los del token (given_name/family_name).
	Nombre   string `json:"nombre,omitempty"`
	Apellido string `json:"apellido,omitempty"`

	CargoSolicitado string `json:"cargoSolicitado"` // DOCENTE | ADMIN_SISTEMA
	RolSolicitado   string `json:"rolSolicitado"`   // TITULAR | SUPLENTE

	CursoSolicitado   string `json:"cursoSolicitado,omitempty"`
	MateriaSolicitada string `json:"materiaSolicitada,omitempty"`
}

// actualizarMisDatosRequest es la edición del propio nombre desde Mi perfil.
type actualizarMisDatosRequest struct {
	Nombre   string `json:"nombre"`
	Apellido string `json:"apellido"`
}

// actualizarMisDatosResponse trae el usuario ya actualizado y, además, un
// token nuevo: el anterior lleva el nombre viejo en los claims y el cliente
// tiene que reemplazarlo para que deje de mentir.
type actualizarMisDatosResponse struct {
	Usuario usuarioResponse `json:"usuario"`
	Token   string          `json:"token"`
}

type cambiarPasswordRequest struct {
	PasswordActual string `json:"passwordActual"`
	PasswordNueva  string `json:"passwordNueva"`
}

// cambiarPasswordResponse trae un token nuevo: el anterior lleva
// debeCambiarPassword=true congelado en los claims y el cliente tiene que
// reemplazarlo (RF-01.6).
type cambiarPasswordResponse struct {
	Token string `json:"token"`
}

// ── Recuperación de contraseña por autoservicio ─────────────────────────

// olvidePasswordRequest es el primer paso: solo la dirección a la que
// mandar el código.
type olvidePasswordRequest struct {
	Email string `json:"email"`
}

// restablecerPasswordRequest es el segundo: el código que llegó al mail más
// la contraseña elegida.
type restablecerPasswordRequest struct {
	Email         string `json:"email"`
	Codigo        string `json:"codigo"`
	PasswordNueva string `json:"passwordNueva"`
}

type cambiarEstadoRequest struct {
	Estado string `json:"estado"` // APROBADA | RECHAZADA | BAJA
}

type crearAdminRequest struct {
	Nombre   string `json:"nombre"`
	Apellido string `json:"apellido"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// ── Responses ───────────────────────────────────────────────────────────

type loginResponse struct {
	Token               string `json:"token,omitempty"`
	DebeCambiarPassword bool   `json:"debeCambiarPassword"`
}

// configPublicaResponse es lo que la pantalla de login necesita saber antes
// de que haya alguien autenticado.
type configPublicaResponse struct {
	// Vacío = este despliegue no tiene ingreso con Google configurado, y
	// el frontend no muestra el botón.
	GoogleClientID string `json:"googleClientId"`

	// RemitenteDeCorreo es la dirección desde la que salen los avisos.
	RemitenteDeCorreo string `json:"remitenteDeCorreo,omitempty"`

	// false = no hay SMTP configurado, así que el sistema no puede mandar el
	// código de recuperación a ningún lado y la pantalla de login no muestra el
	// enlace "olvidé mi contraseña".
	RecuperacionPorEmail bool `json:"recuperacionPorEmail"`
}

type usuarioResponse struct {
	Permisos            []autorizacion.Permiso `json:"permisos"`
	MFA                 *application.EstadoMFA `json:"mfa,omitempty"`
	ID                  string                 `json:"id"`
	Nombre              string                 `json:"nombre"`
	Apellido            string                 `json:"apellido"`
	Email               string                 `json:"email"`
	Rol                 string                 `json:"rol"`
	Estado              string                 `json:"estado"`
	BajaPendiente       bool                   `json:"bajaPendiente"`
	FechaRegistro       time.Time              `json:"fechaRegistro"`
	FechaAprobacion     *time.Time             `json:"fechaAprobacion,omitempty"`
	DebeCambiarPassword bool                   `json:"debeCambiarPassword"`
	// Lo que declaró al registrarse (RF-01.3). Vacíos en las cuentas
	// anteriores a cada campo y en los Admin creados por otro Admin.
	CursoSolicitado   string `json:"cursoSolicitado,omitempty"`
	MateriaSolicitada string `json:"materiaSolicitada,omitempty"`
	RolSolicitado     string `json:"rolSolicitado,omitempty"`
	// CargoSolicitado NO es el rol de la cuenta: es lo que la persona dijo ser
	// al registrarse, y no otorga ningún permiso. Lo lee la pantalla de
	// aprobación para que el Admin sepa si además tiene que promoverla.
	CargoSolicitado string `json:"cargoSolicitado,omitempty"`

	// Cómo puede entrar esta cuenta.
	TienePassword    bool `json:"tienePassword"`
	VinculadaAGoogle bool `json:"vinculadaAGoogle"`
}

func toUsuarioResponse(u *domain.Usuario) usuarioResponse {
	return usuarioResponse{
		Permisos:            autorizacion.PermisosDe(string(u.Rol)),
		ID:                  u.ID,
		Nombre:              u.Nombre,
		Apellido:            u.Apellido,
		Email:               u.Email,
		Rol:                 string(u.Rol),
		Estado:              string(u.Estado),
		BajaPendiente:       u.BajaPendiente,
		FechaRegistro:       u.FechaRegistro,
		FechaAprobacion:     u.FechaAprobacion,
		DebeCambiarPassword: u.DebeCambiarPassword,
		CursoSolicitado:     u.CursoSolicitado,
		MateriaSolicitada:   u.MateriaSolicitada,
		RolSolicitado:       u.RolSolicitado,
		CargoSolicitado:     u.CargoSolicitado,
		TienePassword:       u.PuedeIngresarConPassword(),
		VinculadaAGoogle:    u.PuedeIngresarConGoogle(),
	}
}

type resetPasswordResponse struct {
	PasswordTemporal string `json:"passwordTemporal"`
}

// El meta salía de un paginationMeta local que se llenaba con {Total:
// len(data), Page: 1, PageSize: len(data)} — o sea, describía la respuesta en
// vez de la colección, y decía "página 1 de 1" siempre.
type listarUsuariosResponse struct {
	Data []usuarioResponse `json:"data"`
	Meta paginacion.Meta   `json:"meta"`
}

// eliminacionResponse dice qué se llevó el borrado definitivo (RF-01.9).
//
// Antes la operación contestaba 200 y nada más, y de paso desaparecían el hilo
// de soporte —con las respuestas del propio Admin— y el horario de guardia, que
// desde RF-07.6 decide si el barrido actúa. Los que sobreviven perdiendo la
// referencia (reservas, préstamos, incidencias) no se listan: no se perdió nada.
type eliminacionResponse struct {
	HilosDeSoporte    int `json:"hilosDeSoporte"`
	MensajesDeSoporte int `json:"mensajesDeSoporte"`
	BloquesDeGuardia  int `json:"bloquesDeGuardia"`
	Notificaciones    int `json:"notificaciones"`
	PedidosDeMateria  int `json:"pedidosDeMateria"`
}

func toEliminacionResponse(r *application.ResultadoEliminacion) eliminacionResponse {
	return eliminacionResponse{
		HilosDeSoporte:    r.HilosDeSoporte,
		MensajesDeSoporte: r.MensajesDeSoporte,
		BloquesDeGuardia:  r.BloquesDeGuardia,
		Notificaciones:    r.Notificaciones,
		PedidosDeMateria:  r.PedidosDeMateria,
	}
}

// detalleDeEliminacion arma el detalle de auditoría. Devuelve nil cuando no se
// llevó nada: un detalle con cinco ceros ocupa lugar y no dice nada que la
// acción no diga ya.
func detalleDeEliminacion(r *application.ResultadoEliminacion) map[string]any {
	if !r.SeLlevoAlgo() {
		return nil
	}
	return map[string]any{
		"hilosDeSoporte":    r.HilosDeSoporte,
		"mensajesDeSoporte": r.MensajesDeSoporte,
		"bloquesDeGuardia":  r.BloquesDeGuardia,
		"notificaciones":    r.Notificaciones,
		"pedidosDeMateria":  r.PedidosDeMateria,
	}
}
