package http

import (
	"github.com/gofiber/fiber/v2"

	"github.com/agustin-y2k/sgrc/internal/shared/autorizacion"
	"github.com/agustin-y2k/sgrc/internal/shared/middleware"
)

// RegisterRoutes monta la consulta del registro bajo /api/auditoria.
//
// ADMIN y AUDITOR con MFA, y sólo lectura: no hay ruta que escriba ni que borre. El registro
// se escribe desde internal/shared/audit, al que no se llega por HTTP.
func RegisterRoutes(app *fiber.App, h *Handler, aut middleware.Autenticacion) {
	auditoria := app.Group("/api/auditoria")

	autenticado := aut.Requerida()

	auditoria.Get("/", autenticado, middleware.RequirePermiso(autorizacion.AuditoriaLeer), h.Listar)
	auditoria.Get("/salida", autenticado, middleware.RequirePermiso(autorizacion.AuditoriaLeer), h.Salida)
	auditoria.Get("/opciones", autenticado, middleware.RequirePermiso(autorizacion.AuditoriaLeer), h.Opciones)
}
