package middleware

import (
	"github.com/agustin-y2k/sgrc/internal/shared/autorizacion"
	"github.com/gofiber/fiber/v2"
)

// RequirePermiso comprueba una capacidad usando el rol vigente que verificó
// Autenticacion, nunca un valor enviado en el cuerpo o en un header del cliente.
func RequirePermiso(permiso autorizacion.Permiso) fiber.Handler {
	return RequireAlgunoDePermisos(permiso)
}

// RequireAlgunoDePermisos se usa cuando un mismo endpoint decide entre varias
// operaciones. El handler vuelve a comprobar el permiso de la operación elegida.
func RequireAlgunoDePermisos(permisos ...autorizacion.Permiso) fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims := ClaimsFromCtx(c)
		if claims == nil {
			return fiber.NewError(fiber.StatusUnauthorized, "no autenticado")
		}
		for _, permiso := range permisos {
			if autorizacion.Permite(claims.Rol, permiso) {
				return c.Next()
			}
		}
		return fiber.NewError(fiber.StatusForbidden, "no tenés permiso para esta acción")
	}
}
