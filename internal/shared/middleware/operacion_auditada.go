package middleware

import (
	"context"
	"errors"
	"strings"

	"github.com/agustin-y2k/sgrc/internal/shared/trazabilidad"
	"github.com/gofiber/fiber/v2"
)

type UnidadDeTrabajo func(context.Context, func(context.Context) error) error

var errRespuestaRechazada = errors.New("la respuesta HTTP rechazó la operación")

func requiereOperacionAuditada(c *fiber.Ctx) bool {
	// Las ceremonias consumen el desafío fuera de su transacción de prueba:
	// un rollback de verificación nunca debe habilitar un segundo intento.
	if strings.HasPrefix(c.Path(), "/api/auth/mfa/") || c.Path() == "/api/auth/mfa" {
		return false
	}
	switch c.Method() {
	case fiber.MethodPost, fiber.MethodPut, fiber.MethodPatch, fiber.MethodDelete:
		return true
	case fiber.MethodGet:
		return strings.HasSuffix(c.Path(), "/estructura")
	}
	return false
}

func (a Autenticacion) continuar(c *fiber.Ctx) error {
	if claims := ClaimsFromCtx(c); claims != nil {
		c.SetUserContext(trazabilidad.ConSesion(c.UserContext(), claims.SesionID))
	}
	if a.OperacionAuditada == nil || !requiereOperacionAuditada(c) {
		return c.Next()
	}
	original := c.UserContext()
	defer c.SetUserContext(original)
	var errorDelHandler error
	var respuestaRechazada bool
	err := a.OperacionAuditada(original, func(ctx context.Context) error {
		c.SetUserContext(ctx)
		errorDelHandler = c.Next()
		if errorDelHandler == nil && c.Response().StatusCode() >= 400 {
			respuestaRechazada = true
			return errRespuestaRechazada
		}
		if errorDelHandler == nil && a.RegistrarOperacion != nil {
			return a.RegistrarOperacion(c)
		}
		return errorDelHandler
	})
	if err == nil {
		return nil
	}
	// Fiber publica la respuesta cuando termina la cadena. Descartar secretos,
	// redirects y cookies generados por una transacción que no se confirmó.
	c.Response().Header.Del(fiber.HeaderSetCookie)
	c.Response().Header.Del(fiber.HeaderLocation)
	if respuestaRechazada && errors.Is(err, errRespuestaRechazada) {
		return nil
	}
	c.Response().ResetBody()
	if errorDelHandler != nil {
		return errorDelHandler
	}
	return fiber.NewError(fiber.StatusServiceUnavailable, "no se pudo confirmar la operación y su registro; volvé a intentar")
}
