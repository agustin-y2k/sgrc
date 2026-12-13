package http

import (
	"github.com/gofiber/fiber/v2"

	"github.com/agustin-y2k/sgrc/internal/shared/autorizacion"
	"github.com/agustin-y2k/sgrc/internal/shared/middleware"
)

// RegisterRoutes monta todas las rutas de reservation bajo /api.
func RegisterRoutes(app *fiber.App, h *Handler, aut middleware.Autenticacion) {
	// El prefijo es "/api" y no "/api": lo que va en la URL es el
	// RECURSO, no el módulo de Go que lo sirve. Con el nombre del módulo, pedir
	// el calendario de una máquina obligaba a saber que el calendario lo sirve
	// `reservation` aunque la máquina sea de `inventory` — o sea, a aprender
	// cómo está partido el servidor por dentro. Mismo criterio que /api/jornada,
	// que ya lo hacía.
	reservation := app.Group("/api")

	autenticado := aut.Requerida()

	reservation.Get("/reservas", autenticado, middleware.RequireAlgunoDePermisos(autorizacion.ReservasPropiasGestionar, autorizacion.ReservasTodasLeer), h.ListarReservas)
	reservation.Get("/calendario/reservas", autenticado, h.CalendarioCompartido)
	reservation.Get("/reservas/:id", autenticado, middleware.RequireAlgunoDePermisos(autorizacion.ReservasPropiasGestionar, autorizacion.ReservasTodasLeer), h.ObtenerReserva)
	reservation.Post("/reservas", autenticado, middleware.RequirePermiso(autorizacion.ReservasPropiasGestionar), h.CrearReserva)
	reservation.Post("/reservas/recurrentes", autenticado, middleware.RequirePermiso(autorizacion.ReservasPropiasGestionar), h.CrearReservaRecurrente)
	reservation.Post("/reservas/recurrentes/previsualizar", autenticado, middleware.RequirePermiso(autorizacion.ReservasPropiasGestionar), h.PrevisualizarReservaRecurrente)
	reservation.Post("/reservas/:id/cancelar", autenticado, middleware.RequireAlgunoDePermisos(autorizacion.ReservasPropiasGestionar, autorizacion.ReservasTodasGestionar), h.CancelarReserva)
	// RF-08.14: cambiar una reserva de máquina sin partir la clase en dos
	// grupos.
	reservation.Patch("/reservas/:id/equipo", autenticado, middleware.RequireAlgunoDePermisos(autorizacion.ReservasPropiasGestionar, autorizacion.ReservasTodasGestionar), h.CambiarEquipoDeReserva)
	reservation.Post("/grupos/:id/cancelar", autenticado, middleware.RequireAlgunoDePermisos(autorizacion.ReservasPropiasGestionar, autorizacion.ReservasTodasGestionar), h.CancelarOcurrenciaRecurrente)
	reservation.Get("/grupos/:id", autenticado, middleware.RequireAlgunoDePermisos(autorizacion.ReservasPropiasGestionar, autorizacion.ReservasTodasLeer), h.ObtenerReservaGrupo)
	reservation.Post("/bloqueos", autenticado, middleware.RequirePermiso(autorizacion.ReservasTodasGestionar), h.BloquearEquipos)
	reservation.Post("/bloqueos/:id/levantar", autenticado, middleware.RequirePermiso(autorizacion.ReservasTodasGestionar), h.LevantarBloqueo)

	// RF-04.4: el calendario de una PC lo puede ver cualquier usuario
	// autenticado.
	reservation.Get("/equipos/:equipoId/calendario", autenticado, h.CalendarioDeEquipo)

	// RF-04.2 y RF-04.11: las dos mitades de la franja — los equipos libres, de
	// los que el docente tilda los que necesita, y los que ya tiene alguien, con
	// quién los tiene.
	reservation.Get("/equipos-disponibles", autenticado, h.ListarEquiposDisponibles)

	// RF-04.12: pedirle al que lo tiene que lo libere.
	reservation.Post("/reservas/:id/pedido-de-liberacion", autenticado, middleware.RequirePermiso(autorizacion.ReservasPropiasGestionar), h.PedirLiberacionDeReserva)

	// RF-08: entregas y devoluciones.
	reservation.Get("/prestamos", autenticado, middleware.RequirePermiso(autorizacion.PrestamosLeer), h.ListarPrestamosAbiertos)
	reservation.Post("/prestamos/por-reserva", autenticado, middleware.RequirePermiso(autorizacion.EquiposEntregar), h.EntregarPorReserva)
	reservation.Post("/prestamos/recibir", autenticado, middleware.RequirePermiso(autorizacion.EquiposRecibir), h.RecibirEquipos)
	reservation.Post("/prestamos", autenticado, middleware.RequirePermiso(autorizacion.EquiposEntregar), h.EntregarSuelta)
	reservation.Get("/equipos/:equipoId/prestamos", autenticado, middleware.RequirePermiso(autorizacion.PrestamosLeer), h.HistorialDePrestamosDeEquipo)
}
