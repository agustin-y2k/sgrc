package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agustin-y2k/sgrc/internal/shared/audit"
	"github.com/agustin-y2k/sgrc/internal/shared/trazabilidad"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type AuditoriaSeguridad struct {
	Registro   audit.RegistroSeguridad
	Privacidad *trazabilidad.Privacidad
	limite     *limiteDeRechazos
}

type limiteDeRechazos struct {
	mu          sync.Mutex
	inicio      time.Time
	registrados int
	omitidos    atomic.Int64
}

func NuevaAuditoriaSeguridad(registro audit.RegistroSeguridad, privacidad *trazabilidad.Privacidad) *AuditoriaSeguridad {
	return &AuditoriaSeguridad{Registro: registro, Privacidad: privacidad, limite: &limiteDeRechazos{}}
}

func (a AuditoriaSeguridad) Omitidos() int64 {
	if a.limite == nil {
		return 0
	}
	return a.limite.omitidos.Load()
}

func (a AuditoriaSeguridad) admitirRechazo() bool {
	if a.limite == nil {
		return true
	}
	a.limite.mu.Lock()
	defer a.limite.mu.Unlock()
	ahora := time.Now()
	if ahora.Sub(a.limite.inicio) >= time.Second {
		a.limite.inicio = ahora
		a.limite.registrados = 0
	}
	if a.limite.registrados >= 50 {
		a.limite.omitidos.Add(1)
		return false
	}
	a.limite.registrados++
	return true
}

func (a AuditoriaSeguridad) Observar() fiber.Handler {
	return func(c *fiber.Ctx) error {
		if a.Registro == nil || a.Privacidad == nil {
			return fiber.NewError(fiber.StatusServiceUnavailable, "no se pudo inicializar el registro de seguridad")
		}
		datos := trazabilidad.Datos{SolicitudID: uuid.NewString(), OrigenRef: a.Privacidad.Origen(IPCliente(c))}
		if c.Method() == fiber.MethodPost && len(c.Body()) <= 8192 && esRutaDeIdentidad(c.Path()) {
			var identidad struct {
				Email string `json:"email"`
			}
			if json.Unmarshal(c.Body(), &identidad) == nil {
				datos.SujetoRef = a.Privacidad.Sujeto(identidad.Email)
			}
		}
		c.SetUserContext(trazabilidad.Con(c.UserContext(), datos))
		c.Set("X-Request-ID", datos.SolicitudID)
		err := c.Next()
		status := c.Response().StatusCode()
		var httpErr *fiber.Error
		if errors.As(err, &httpErr) {
			status = httpErr.Code
		} else if err != nil {
			status = 500
		}
		if status != 401 && status != 403 && status != 429 && (status < 400 || !esRutaDeIdentidad(c.Path())) {
			return err
		}
		if !a.admitirRechazo() {
			return err
		}
		e := audit.EventoSeguridad{Accion: audit.AccesoDenegado, Resultado: audit.Rechazado, Codigo: "permiso"}
		switch {
		case status == 429:
			e.Accion, e.Codigo = audit.LimiteDeIntentos, "intentos"
		case c.Path() == "/api/auth/login" || c.Path() == "/api/auth/google":
			e.Accion, e.Codigo = audit.LoginRechazado, "credenciales"
		case strings.HasPrefix(c.Path(), "/api/auth/mfa/"):
			e.Accion, e.Codigo = audit.MFARechazado, "mfa"
		case strings.HasPrefix(c.Path(), "/api/auth/password/"):
			e.Accion, e.Codigo = audit.RecuperacionRechazada, "recuperacion"
		case status == 401:
			e.Codigo = "sesion"
		}
		if status >= 500 {
			e.Resultado = audit.Error
		}
		if claims := ClaimsFromCtx(c); claims != nil {
			e.ActorID = claims.UserID
			c.SetUserContext(trazabilidad.ConSesion(c.UserContext(), claims.SesionID))
		}
		registroCtx, cancelar := context.WithTimeout(c.UserContext(), 5*time.Second)
		fallo := a.Registro.RegistrarSeguridad(registroCtx, e)
		cancelar()
		if fallo != nil {
			if a.limite != nil {
				a.limite.omitidos.Add(1)
			}
			log.Print("seguridad: fallo al persistir un rechazo; revisar disponibilidad del registro")
		}
		return err
	}
}

func esRutaDeIdentidad(ruta string) bool {
	switch ruta {
	case "/api/auth/login", "/api/auth/google", "/api/auth/password/olvide", "/api/auth/password/restablecer",
		"/api/auth/mfa/registro/inicio", "/api/auth/mfa/registro/fin", "/api/auth/mfa/verificacion/inicio",
		"/api/auth/mfa/verificacion/fin", "/api/auth/mfa/recuperacion", "/api/auth/mfa/codigos/renovar":
		return true
	}
	return false
}

// ConfirmarOperacion se ejecuta dentro de la unidad transaccional HTTP.
func (a AuditoriaSeguridad) ConfirmarOperacion(c *fiber.Ctx) error {
	if c.Response().StatusCode() >= 400 {
		return nil
	}
	if c.Method() == fiber.MethodPost && c.Path() == "/api/auth/logout" {
		claims := ClaimsFromCtx(c)
		if claims == nil || a.Registro == nil {
			return fiber.NewError(503, "no se pudo registrar el cierre")
		}
		return a.Registro.RegistrarSeguridad(c.UserContext(), audit.EventoSeguridad{
			ActorID: claims.UserID, Accion: audit.Logout, Resultado: audit.Exito, EntidadID: claims.SesionID, Codigo: "sesion"})
	}
	if c.Method() == fiber.MethodPatch && strings.HasPrefix(c.Path(), "/api/auth/usuarios/") && strings.HasSuffix(c.Path(), "/rol") {
		claims := ClaimsFromCtx(c)
		if claims == nil || a.Registro == nil {
			return fiber.NewError(503, "no se pudo registrar el cambio de perfil")
		}
		return a.Registro.RegistrarSeguridad(c.UserContext(), audit.EventoSeguridad{
			ActorID: claims.UserID, Accion: audit.RolAsignado, Resultado: audit.Exito, EntidadID: c.Params("id"), Codigo: "operacion"})
	}
	return nil
}
