package http

import (
	"github.com/gofiber/fiber/v2"

	"github.com/agustin-y2k/sgrc/internal/shared/autorizacion"
	"github.com/agustin-y2k/sgrc/internal/shared/middleware"
)

// RegisterRoutes monta todas las rutas de inventory bajo /api.
func RegisterRoutes(app *fiber.App, h *Handler, aut middleware.Autenticacion) {
	// El prefijo es "/api" y no "/api": lo que va en la URL es el
	// RECURSO, no el módulo de Go que lo sirve. Con el nombre del módulo, pedir
	// el calendario de una máquina obligaba a saber que el calendario lo sirve
	// `reservation` aunque la máquina sea de `inventory` — o sea, a aprender
	// cómo está partido el servidor por dentro. Mismo criterio que /api/jornada,
	// que ya lo hacía.
	inventory := app.Group("/api")

	autenticado := aut.Requerida()

	// Carro
	inventory.Post("/carros", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.CrearCarro)
	inventory.Get("/carros", autenticado, h.ListarCarros)
	inventory.Get("/carros/:id", autenticado, h.ObtenerCarro)
	inventory.Patch("/carros/:id", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.EditarCarro)
	// Baja LÓGICA, no DELETE de la fila: el nombre del carro vive congelado en
	// el histórico de uso de cada equipo que tuvo adentro.
	inventory.Delete("/carros/:id", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.DarDeBajaCarro)
	inventory.Post("/carros/:id/reactivar", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.ReactivarCarro)

	// Equipo — las computadoras de un carro y todo lo demás que se presta.
	inventory.Get("/equipos", autenticado, h.ListarEquipos)
	inventory.Get("/equipos/:id", autenticado, h.ObtenerEquipo)
	inventory.Post("/equipos", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.CrearEquipo)
	inventory.Post("/carros/:carroId/equipos", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.CrearEquipoDeCarro)
	inventory.Get("/carros/:carroId/equipos", autenticado, h.ListarEquiposPorCarro)
	inventory.Patch("/equipos/:id", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.EditarEquipo)
	inventory.Patch("/equipos/:id/rotulo", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.RenumerarEquipo)
	inventory.Patch("/equipos/:id/estado", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.CambiarEstadoEquipo)
	inventory.Delete("/equipos/:id", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.DarDeBajaEquipo)
	inventory.Post("/equipos/:id/reactivar", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.ReactivarEquipo)

	// Las categorías de falla ya usadas son su propia colección y no algo
	// colgado de `/incidencias`: no son incidencias, son el vocabulario con el
	// que se las clasifica.
	inventory.Get("/categorias-de-falla", autenticado, h.ListarCategoriasDeFalla)

	// Incidencia
	inventory.Post("/incidencias", autenticado, middleware.RequirePermiso(autorizacion.IncidenciasCrear), h.CrearIncidencia)
	inventory.Get("/equipos/:equipoId/incidencias", autenticado, h.ListarIncidenciasPorEquipo)
	inventory.Patch("/incidencias/:id", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.EditarIncidencia)
	inventory.Get("/incidencias/:id", autenticado, h.ObtenerIncidencia)

	// Licencias de software (RF-03.11 a RF-03.14).
	inventory.Get("/licencias", autenticado, middleware.RequirePermiso(autorizacion.LicenciasGestionar), h.ListarLicencias)
	inventory.Get("/licencias/:id", autenticado, middleware.RequirePermiso(autorizacion.LicenciasGestionar), h.ObtenerLicencia)
	inventory.Post("/licencias", autenticado, middleware.RequirePermiso(autorizacion.LicenciasGestionar), h.CrearLicencias)
	inventory.Post("/licencias/renovar", autenticado, middleware.RequirePermiso(autorizacion.LicenciasGestionar), h.RenovarLicencias)
	inventory.Patch("/licencias/:id", autenticado, middleware.RequirePermiso(autorizacion.LicenciasGestionar), h.EditarLicencia)
	inventory.Delete("/licencias/:id", autenticado, middleware.RequirePermiso(autorizacion.LicenciasGestionar), h.BorrarLicencia)
	inventory.Get("/equipos/:equipoId/licencias", autenticado, middleware.RequirePermiso(autorizacion.LicenciasGestionar), h.ListarLicenciasPorEquipo)

	// Cuentas de usuario de cada equipo (RF-03.22).
	//
	// El listado NO es soloAdmin: la cuenta y su privilegio no son el secreto,
	// y un docente parado frente a la notebook necesita saber con qué usuario
	// entrar. Lo que se protege es la CONTRASEÑA, y esa decisión la toma el
	// servicio cuenta por cuenta — no la ruta, que no puede mirar la
	// visibilidad de cada fila.
	inventory.Get("/equipos/:equipoId/cuentas", autenticado, middleware.RequirePermiso(autorizacion.CredencialesPublicasRevelar), h.ListarCuentasDeEquipo)
	inventory.Get("/clases-de-cuenta", autenticado, middleware.RequirePermiso(autorizacion.CredencialesGestionar), h.ListarClasesDeCuenta)
	inventory.Post("/equipos/:equipoId/cuentas", autenticado, middleware.RequirePermiso(autorizacion.CredencialesGestionar), middleware.RequireMFAReciente(), h.CrearCuentaDeEquipo)
	inventory.Patch("/cuentas/:id", autenticado, middleware.RequirePermiso(autorizacion.CredencialesGestionar), middleware.RequireMFAReciente(), h.EditarCuentaDeEquipo)
	inventory.Get("/cuentas/:id", autenticado, middleware.RequirePermiso(autorizacion.CredencialesPublicasRevelar), h.ObtenerCuentaDeEquipo)
	inventory.Delete("/cuentas/:id", autenticado, middleware.RequirePermiso(autorizacion.CredencialesGestionar), middleware.RequireMFAReciente(), h.BorrarCuentaDeEquipo)
	// Revelar una contraseña tampoco es soloAdmin, por lo mismo: el servicio
	// responde 403 si esa cuenta puntual es reservada.
	inventory.Post("/cuentas/:id/password", autenticado, middleware.RequirePermiso(autorizacion.CredencialesPublicasRevelar), middleware.RequireMFARecienteSiPrivilegiado(), h.RevelarPasswordDeCuenta)

	// Preferencia de materia por equipo (RF-03.21).
	inventory.Get("/equipos/:equipoId/preferencias", autenticado, h.ListarPreferenciasDeEquipo)
	// Va con soloAdmin y no con `autenticado` como la de un equipo: esta la usa
	// únicamente el alta masiva del panel de inventario.
	inventory.Get("/carros/:carroId/preferencias", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.ListarPreferenciasDeCarro)
	inventory.Get("/catalogo-prioridades", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.CatalogoDePrioridades)
	inventory.Get("/materias-en-uso", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.ListarMateriasEnUso)
	// Las marcas que quedaron apuntando a una materia renombrada o borrada. Va
	// antes de /preferencias/:id para que el router no lea "huerfanas" como un id.
	inventory.Get("/preferencias/huerfanas", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.ListarPreferenciasHuerfanas)
	inventory.Post("/preferencias", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.MarcarPreferencia)
	inventory.Patch("/preferencias/:id", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.EditarPreferencia)
	inventory.Get("/preferencias/:id", autenticado, h.ObtenerPreferencia)
	inventory.Delete("/preferencias/:id", autenticado, middleware.RequirePermiso(autorizacion.InventarioGestionar), h.BorrarPreferencia)
}
