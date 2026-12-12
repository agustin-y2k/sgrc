package http

import (
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/agustin-y2k/sgrc/internal/shared/autorizacion"
	"github.com/agustin-y2k/sgrc/internal/shared/middleware"
)

// RegisterRoutes monta todas las rutas de academic bajo /api.
func RegisterRoutes(app *fiber.App, h *Handler, aut middleware.Autenticacion) {
	// El prefijo es "/api" y no "/api": lo que va en la URL es el
	// RECURSO, no el módulo de Go que lo sirve. Con el nombre del módulo, pedir
	// el calendario de una máquina obligaba a saber que el calendario lo sirve
	// `reservation` aunque la máquina sea de `inventory` — o sea, a aprender
	// cómo está partido el servidor por dentro. Mismo criterio que /api/jornada,
	// que ya lo hacía.
	academic := app.Group("/api")

	autenticado := aut.Requerida()

	// PÚBLICA: el formulario de registro se abre sin sesión, y necesita poder
	// ofrecer los cursos y las materias que existen para que no se escriban a
	// mano. Devuelve sólo nombres del ciclo activo (ver el handler).
	//
	// Con rate limit porque es la única ruta de este módulo que contesta sin
	// token: sin él, es un listado gratis para cualquiera que la descubra.
	academic.Get("/registro/opciones", middleware.RateLimit(30, time.Minute), h.OpcionesDeRegistro)

	// Ciclo lectivo
	academic.Post("/ciclos", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.CrearCiclo)
	academic.Get("/ciclos/:id", autenticado, h.ObtenerCiclo)
	academic.Get("/ciclos", autenticado, h.ListarCiclos)

	// RF-04.1: en qué materias puede reservar quien está autenticado.
	academic.Get("/mis-materias", autenticado, h.ListarMisMaterias)
	// Quién dicta qué en un ciclo, para las dos pantallas que muestran la
	// relación docente-materia (RF-02.6).
	academic.Get("/ciclos/:cicloId/asignaciones", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.ListarAsignaciones)
	// La misma pregunta sobre otra persona, para el mostrador (RF-08.23).
	academic.Get("/docentes/:usuarioId/materias", autenticado, middleware.RequirePermiso(autorizacion.MateriasDeDocenteLeer), h.ListarMateriasDeDocente)
	// Corregir y eliminar un ciclo: las dos existen para deshacer uno creado con
	// el año equivocado, que hasta acá se quedaba con ese año para siempre.
	academic.Patch("/ciclos/:id", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.CorregirCiclo)
	academic.Delete("/ciclos/:id", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.EliminarCiclo)
	academic.Post("/ciclos/:id/archivar", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.ArchivarCiclo)

	// La estructura entera del ciclo —cursos con sus materias— para descargarla
	// y volver a cargarla (RF-02.12). Las dos rutas son la misma para que el
	// verbo diga la dirección y el cuerpo sea el mismo en las dos.
	academic.Get("/ciclos/:cicloId/estructura", autenticado, middleware.RequirePermiso(autorizacion.DatosExportar), middleware.RequireMFAReciente(), h.ExportarEstructura)
	academic.Post("/ciclos/:cicloId/estructura", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.ImportarEstructura)

	// Curso
	academic.Post("/ciclos/:cicloId/cursos", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.CrearCurso)
	academic.Get("/ciclos/:cicloId/cursos", autenticado, h.ListarCursos)
	academic.Get("/cursos/:id", autenticado, h.ObtenerCurso)
	academic.Post("/cursos/:id/impacto-prioridades", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.ImpactoEdicionCurso)
	academic.Patch("/cursos/:id", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.EditarCurso)
	academic.Delete("/cursos/:id", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.EliminarCurso)
	academic.Post("/cursos/:id/copiar-materias", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.CopiarMaterias)

	// Espacios (RF-02.13): Dirección, Biblioteca, Preceptoría. Colección
	// hermana de /cursos y no un curso con una bandera — son otra cosa, y la
	// URL lo dice.
	//
	// NO hay rutas de materias acá: estos lugares no dictan materias. Se
	// reserva PARA el espacio, y la fila de materia que lo hace posible la crea
	// y la mantiene el repositorio sin que nadie la vea (ver CrearEspacio).
	academic.Post("/ciclos/:cicloId/espacios", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.CrearEspacio)
	academic.Get("/ciclos/:cicloId/espacios", autenticado, h.ListarEspacios)
	academic.Get("/espacios/:id", autenticado, h.ObtenerEspacio)
	academic.Patch("/espacios/:id", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.EditarEspacio)
	academic.Delete("/espacios/:id", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.EliminarEspacio)

	// Materia
	academic.Post("/cursos/:cursoId/materias", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.CrearMateria)
	academic.Get("/cursos/:cursoId/materias", autenticado, h.ListarMaterias)
	academic.Get("/materias/:id", autenticado, h.ObtenerMateria)
	academic.Patch("/materias/:id", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.EditarMateria)
	academic.Delete("/materias/:id", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.EliminarMateria)

	// Pedidos para dictar una materia (RF-02: la asignación docente-materia deja
	// de depender de encontrar a un Admin en el pasillo).
	academic.Post("/pedidos-de-materia", autenticado, middleware.RequirePermiso(autorizacion.MateriasSolicitar), middleware.RateLimit(5, time.Minute), h.PedirMateria)
	// Ídem /api/mis-sugerencias: lo propio no es un id de la colección.
	academic.Get("/mis-pedidos-de-materia", autenticado, h.MisPedidosDeMateria)
	academic.Get("/pedidos-de-materia", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.ListarPedidosDeMateria)
	academic.Post("/pedidos-de-materia/:id/resolver", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.ResolverPedidoDeMateria)

	// DocenteMateria
	academic.Post("/materias/:materiaId/docentes", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.AsignarDocente)
	academic.Get("/materias/:materiaId/docentes", autenticado, h.ListarDocentesDeMateria)
	academic.Patch("/materias/:materiaId/docentes/:docenteMateriaId", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.CambiarRolDocente)
	academic.Delete("/materias/:materiaId/docentes/:docenteMateriaId", autenticado, middleware.RequirePermiso(autorizacion.AcademicoGestionar), h.RemoverDocenteMateria)
}
