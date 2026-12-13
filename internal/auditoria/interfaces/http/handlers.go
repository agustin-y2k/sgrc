package http

import (
	"time"

	evidencia "github.com/agustin-y2k/sgrc/internal/evidencia/application"

	"github.com/gofiber/fiber/v2"

	"github.com/agustin-y2k/sgrc/internal/auditoria/application"
	"github.com/agustin-y2k/sgrc/internal/auditoria/domain"
	"github.com/agustin-y2k/sgrc/internal/shared/paginacion"
)

type Handler struct {
	svc    *application.Service
	salida evidencia.Consulta
}

func NewHandler(svc *application.Service) *Handler {
	return &Handler{svc: svc}
}

// GET /api/auditoria (ADMIN y AUDITOR)
//
// Nota deliberada: consultar el registro NO se audita. Una auditoría que se
// audita a sí misma crece con cada consulta y entierra los cambios de verdad
// bajo el ruido de quien fue a mirarlos.
func (h *Handler) Listar(c *fiber.Ctx) error {
	pagina, err := paginacion.Parsear(c.Query("page"), c.Query("pageSize"))
	if err != nil {
		return mapearError(err)
	}

	filtro := domain.Filtro{
		Accion:    c.Query("accion"),
		Entidad:   c.Query("entidad"),
		EntidadID: c.Query("entidadId"),
		UsuarioID: c.Query("usuarioId"),
	}

	if v := c.Query("desde"); v != "" {
		desde, err := time.Parse(time.DateOnly, v)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "«desde» tiene que ser una fecha con formato AAAA-MM-DD")
		}
		filtro.Desde = &desde
	}
	if v := c.Query("hasta"); v != "" {
		hasta, err := time.Parse(time.DateOnly, v)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "«hasta» tiene que ser una fecha con formato AAAA-MM-DD")
		}
		filtro.Hasta = &hasta
	}

	entradas, total, err := h.svc.Listar(c.UserContext(), filtro, pagina)
	if err != nil {
		return mapearError(err)
	}

	data := make([]entradaResponse, len(entradas))
	for i, e := range entradas {
		data[i] = toEntradaResponse(e)
	}
	return c.JSON(fiber.Map{"data": data, "meta": pagina.Meta(total)})
}

// GET /api/auditoria/opciones (ADMIN y AUDITOR): acciones, entidades e
// identidades presentes en el registro, sin consultar el listado administrativo.
func (h *Handler) Opciones(c *fiber.Ctx) error {
	opciones, err := h.svc.OpcionesDeFiltro(c.UserContext())
	if err != nil {
		return mapearError(err)
	}
	actores := make([]actorResponse, len(opciones.Actores))
	for i, a := range opciones.Actores {
		actores[i] = actorResponse{ID: a.ID, Nombre: a.Nombre, Apellido: a.Apellido}
	}
	return c.JSON(opcionesResponse{Acciones: opciones.Acciones, Entidades: opciones.Entidades, Actores: actores})
}

func (h *Handler) ConSalida(salida evidencia.Consulta) *Handler { h.salida = salida; return h }

func (h *Handler) Salida(c *fiber.Ctx) error {
	if h.salida == nil {
		return fiber.NewError(503, "estado de auditoría no disponible")
	}
	estado, err := h.salida.Estado(c.UserContext())
	if err != nil {
		return fiber.NewError(503, "no se pudo consultar el estado de auditoría")
	}
	avisos, err := h.salida.AvisosRecientes(c.UserContext())
	if err != nil {
		return fiber.NewError(503, "no se pudieron consultar los avisos de seguridad")
	}
	return c.JSON(fiber.Map{"estado": estado, "avisos": avisos})
}
