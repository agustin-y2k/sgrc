package http

import (
	"fmt"
	"github.com/agustin-y2k/sgrc/internal/shared/autorizacion"
	"log"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/agustin-y2k/sgrc/internal/reservation/application"
	"github.com/agustin-y2k/sgrc/internal/reservation/domain"
	"github.com/agustin-y2k/sgrc/internal/shared/audit"
	"github.com/agustin-y2k/sgrc/internal/shared/middleware"
	"github.com/agustin-y2k/sgrc/internal/shared/paginacion"
	"github.com/agustin-y2k/sgrc/internal/shared/pgtransaccion"
	"github.com/agustin-y2k/sgrc/internal/shared/respuesta"
)

type Handler struct {
	svc     *application.Service
	auditor audit.Auditor
}

func NewHandler(svc *application.Service, auditor audit.Auditor) *Handler {
	return &Handler{svc: svc, auditor: auditor}
}

// auditar participa de la unidad de trabajo HTTP: un fallo impide el commit.
func (h *Handler) auditar(c *fiber.Ctx, actorID, accion, entidad string, entidadID *string, detalle map[string]any) {
	if err := h.auditor.Registrar(c.UserContext(), audit.Entrada{
		UsuarioID: actorID,
		Accion:    accion,
		Entidad:   entidad,
		EntidadID: entidadID,
		Detalle:   detalle,
		IPOrigen:  middleware.IPCliente(c),
	}); err != nil {
		pgtransaccion.Rechazar(c.UserContext(), err)
		log.Printf("auditoría: no se pudo registrar %s sobre %s", accion, entidad)
	}
}

func claimsDelContexto(c *fiber.Ctx) (*middleware.Claims, error) {
	claims := middleware.ClaimsFromCtx(c)
	if claims == nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "no autenticado")
	}
	return claims, nil
}

// POST /api/reservas (cualquier usuario autenticado — la
// validación real de "está asignado a esa materia" la hace application/)
func (h *Handler) CrearReserva(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	var req crearReservaRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}

	fecha, err := parseFecha(req.Fecha)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	horaInicio, err := parseHora(req.HoraInicio)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	horaFin, err := parseHora(req.HoraFin)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	// RF-04.1: un Admin puede reservar para cualquier materia no archivada,
	// sin estar asignado a ella.
	grupo, reservas, impacto, err := h.svc.CrearReserva(c.UserContext(), req.MateriaID, claims.UserID,
		claims.Rol == "ADMIN", fecha, horaInicio, horaFin, req.EquipoIDs, req.EquiposATomar)
	if err != nil {
		return mapearError(err)
	}

	reservasResp := make([]reservaResponse, len(reservas))
	for i, r := range reservas {
		reservasResp[i] = toReservaResponse(r)
	}
	// El Location apunta al GRUPO y no a una de las reservas: lo que se creó es
	// una clase —una materia en un horario— que ocupa N máquinas, y el grupo es
	// el recurso que la representa entera.
	return respuesta.Creado(c, "/api/grupos", grupo.ID, crearReservaResponse{
		Grupo: toReservaGrupoResponse(grupo), Reservas: reservasResp,
		ReservasCanceladas: impacto.ReservasCanceladas, ReservasReubicadas: impacto.ReservasReubicadas, DocentesAfectados: impacto.DocentesAfectados,
	})
}

// POST /api/reservas/recurrentes (cualquier usuario autenticado)
func (h *Handler) CrearReservaRecurrente(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	var req crearReservaRecurrenteRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}

	diaSemana, err := domain.ParseDiaSemana(req.DiaSemana)
	if err != nil {
		return mapearError(err)
	}
	horaInicio, err := parseHora(req.HoraInicio)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	horaFin, err := parseHora(req.HoraFin)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	fechaInicio, err := parseFecha(req.FechaInicio)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	fechaFin, err := parseFecha(req.FechaFin)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	res, err := h.svc.CrearReservaRecurrente(c.UserContext(), req.MateriaID, claims.UserID,
		claims.Rol == "ADMIN", diaSemana, horaInicio, horaFin, fechaInicio, fechaFin, req.EquipoIDs, req.EquiposATomar)
	if err != nil {
		return mapearError(err)
	}

	grupos := make([]reservaGrupoResponse, len(res.Grupos))
	for i, g := range res.Grupos {
		grupos[i] = toReservaGrupoResponse(g)
	}
	return c.Status(fiber.StatusCreated).JSON(crearReservaRecurrenteResponse{
		ReglaID: res.Regla.ID, Grupos: grupos,
		ReservasCanceladas: res.Impacto.ReservasCanceladas, ReservasReubicadas: res.Impacto.ReservasReubicadas, DocentesAfectados: res.Impacto.DocentesAfectados,
	})
}

// POST /api/reservas/recurrentes/previsualizar: consulta sin efectos persistentes.
func (h *Handler) PrevisualizarReservaRecurrente(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}
	var req crearReservaRecurrenteRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}
	dia, err := domain.ParseDiaSemana(req.DiaSemana)
	if err != nil {
		return mapearError(err)
	}
	inicio, err := parseHora(req.HoraInicio)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	fin, err := parseHora(req.HoraFin)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	desde, err := parseFecha(req.FechaInicio)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	hasta, err := parseFecha(req.FechaFin)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	res, err := h.svc.PrevisualizarReservaRecurrente(c.UserContext(), req.MateriaID, claims.UserID, claims.Rol == "ADMIN", dia, inicio, fin, desde, hasta, req.EquipoIDs)
	if err != nil {
		return mapearError(err)
	}
	return c.JSON(res)
}

// POST /api/reservas/{id}/cancelar — RF-04.4. Un Admin puede
// cancelar cualquier reserva; un docente solo las suyas.
func (h *Handler) CancelarReserva(c *fiber.Ctx) error {
	id := c.Params("id")
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	var req cancelarReservaRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}

	// Quién puede cancelar qué, y si hace falta motivo, lo decide el servicio
	// (ver application.puedeCancelar). Acá sólo se le pasa quién pide y si es
	// Admin: la regla es del dominio y tiene que valer para cualquier llamador,
	// no sólo para el que entra por HTTP.
	if err := h.svc.CancelarReserva(c.UserContext(), id, claims.UserID, claims.Rol == "ADMIN", req.Motivo); err != nil {
		return mapearError(err)
	}
	if claims.Rol == "ADMIN" {
		h.auditar(c, claims.UserID, audit.ReservaCanceladaPorAdmin, "reserva", &id, map[string]any{"motivo": req.Motivo})
	}
	return c.SendStatus(fiber.StatusOK)
}

// POST /api/grupos/{id}/cancelar — RF-04.6, con soloEsta /
// esta-y-siguientes. Mismo criterio de titularidad que CancelarReserva.
func (h *Handler) CancelarOcurrenciaRecurrente(c *fiber.Ctx) error {
	id := c.Params("id")
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	var req cancelarOcurrenciaRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}

	// Mismo criterio que CancelarReserva: la regla vive en el servicio.
	n, err := h.svc.CancelarOcurrenciaRecurrente(c.UserContext(), id,
		claims.UserID, claims.Rol == "ADMIN", req.Motivo, req.SoloEsta)
	if err != nil {
		return mapearError(err)
	}
	if claims.Rol == "ADMIN" {
		h.auditar(c, claims.UserID, audit.ReservaCanceladaPorAdmin, "reserva_grupo", &id,
			map[string]any{"motivo": req.Motivo, "soloEsta": req.SoloEsta, "reservasCanceladas": n})
	}
	return c.JSON(cancelarOcurrenciaResponse{ReservasCanceladas: n})
}

// POST /api/bloqueos (Admin)
func (h *Handler) BloquearEquipos(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	var req bloquearRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}

	fecha, err := parseFecha(req.Fecha)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	horaInicio, err := parseHora(req.HoraInicio)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	horaFin, err := parseHora(req.HoraFin)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	usuarioID := claims.UserID
	res, err := h.svc.BloquearEquipos(c.UserContext(), req.EquipoIDs, &usuarioID, fecha, horaInicio, horaFin, req.Motivo)
	if err != nil {
		return mapearError(err)
	}
	h.auditar(c, claims.UserID, audit.BloqueoCreado, "reserva", nil, map[string]any{
		"equipoIds":           req.EquipoIDs,
		"fecha":               req.Fecha,
		"motivo":              req.Motivo,
		"reservasCanceladas":  res.ReservasCanceladas,
		"docentesNotificados": res.DocentesNotificados,
	})
	return c.Status(fiber.StatusCreated).JSON(toBloquearResponse(res))
}

// GET /api/grupos/{id} — la reserva propia; un Admin puede ver
// cualquiera.
func (h *Handler) ObtenerReservaGrupo(c *fiber.Ctx) error {
	id := c.Params("id")
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	grupo, err := h.svc.ObtenerReservaGrupo(c.UserContext(), id, claims.UserID, autorizacion.Permite(claims.Rol, autorizacion.ReservasTodasLeer))
	if err != nil {
		return mapearError(err)
	}

	return c.JSON(toReservaGrupoResponse(grupo))
}

// GET /api/reservas — lista reservas con filtros opcionales
// (materiaId, equipoId, desde, hasta, incluirCanceladas).
func (h *Handler) ListarReservas(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	filtro := application.FiltroReservas{
		IncluirCanceladas: c.Query("incluirCanceladas") == "true",
	}
	if v := c.Query("estado"); v != "" {
		estado, err := domain.ParseEstadoReserva(v)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "estado de reserva inválido")
		}
		filtro.Estado = &estado
		if estado == domain.ReservaCancelada {
			filtro.IncluirCanceladas = true
		}
	}
	filtro.Busqueda = strings.TrimSpace(c.Query("busqueda"))
	if len([]rune(filtro.Busqueda)) > 100 {
		return fiber.NewError(fiber.StatusBadRequest, "la búsqueda admite hasta 100 caracteres")
	}
	switch c.Query("porClases") {
	case "true":
		filtro.PorClases = true
	case "", "false":
	default:
		return fiber.NewError(fiber.StatusBadRequest, "porClases debe ser true o false")
	}

	if autorizacion.Permite(claims.Rol, autorizacion.ReservasTodasLeer) {
		if v := c.Query("creadoPor"); v != "" {
			filtro.CreadoPor = &v
		}
	} else {
		usuarioID := claims.UserID
		filtro.CreadoPor = &usuarioID
	}

	if v := c.Query("materiaId"); v != "" {
		filtro.MateriaID = &v
	}
	if v := c.Query("equipoId"); v != "" {
		filtro.EquipoID = &v
	}
	if v := c.Query("desde"); v != "" {
		desde, err := parseFecha(v)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, err.Error())
		}
		filtro.Desde = &desde
	}
	if v := c.Query("hasta"); v != "" {
		hasta, err := parseFecha(v)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, err.Error())
		}
		filtro.Hasta = &hasta
	}
	if filtro.Desde != nil && filtro.Hasta != nil && filtro.Desde.After(*filtro.Hasta) {
		return fiber.NewError(fiber.StatusBadRequest, "hasta debe ser igual o posterior a desde")
	}

	pagina, err := paginacion.Parsear(c.Query("page"), c.Query("pageSize"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	filtro.Pagina = pagina

	reservas, total, err := h.svc.ListarReservas(c.UserContext(), filtro, claims.UserID, autorizacion.Permite(claims.Rol, autorizacion.ReservasTodasLeer))
	if err != nil {
		return mapearError(err)
	}

	data := make([]reservaDetalladaResponse, len(reservas))
	for i, r := range reservas {
		data[i] = toReservaDetalladaResponse(r)
	}
	return c.JSON(listarReservasResponse{
		Data: data,
		Meta: pagina.Meta(total),
	})
}

// GET /api/equipos/{equipoId}/calendario?desde&hasta — RF-04.4.
// Cualquier usuario autenticado puede consultarlo: un docente necesita ver
// qué equipos están libres antes de elegir cuáles reservar.
func (h *Handler) CalendarioDeEquipo(c *fiber.Ctx) error {
	equipoID := c.Params("equipoId")

	desde, err := parseFecha(c.Query("desde"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "desde: "+err.Error())
	}
	hasta, err := parseFecha(c.Query("hasta"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "hasta: "+err.Error())
	}

	etiqueta, bloques, err := h.svc.CalendarioDeEquipo(c.UserContext(), equipoID, desde, hasta)
	if err != nil {
		return mapearError(err)
	}

	resp := calendarioEquipoResponse{
		EquipoID: equipoID,
		Etiqueta: etiqueta,
		Desde:    desde.Format("2006-01-02"),
		Hasta:    hasta.Format("2006-01-02"),
		Bloques:  make([]bloqueCalendarioResponse, len(bloques)),
	}
	for i, b := range bloques {
		resp.Bloques[i] = toBloqueCalendarioResponse(b)
	}
	return c.JSON(resp)
}

// GET /api/equipos-disponibles?fecha&horaInicio&horaFin —
// RF-04.2. La lista de la que el docente tilda las PCs que necesita; no está
// restringida a un solo carro.
func (h *Handler) ListarEquiposDisponibles(c *fiber.Ctx) error {
	fecha, err := parseFecha(c.Query("fecha"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "fecha: "+err.Error())
	}
	horaInicio, err := parseHora(c.Query("horaInicio"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "horaInicio: "+err.Error())
	}
	horaFin, err := parseHora(c.Query("horaFin"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "horaFin: "+err.Error())
	}

	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	// materiaId es opcional: ordena la lista de libres y decide qué ocupados se
	// pueden robar (RF-03.21). Sin él —un Admin que todavía no eligió una— sale
	// el orden de siempre, y ningún ocupado se ofrece como robable.
	materiaID := strings.TrimSpace(c.Query("materiaId"))

	// Con serieDesdeGrupoId, los libres son los que están libres en TODAS las
	// fechas que le quedan a esa serie (RF-08.14): ofrecer los de hoy y rechazar
	// el cambio cuando choca en la tercera fecha es hacerle adivinar al docente.
	var equipos []application.EquipoDisponible
	if grupoID := strings.TrimSpace(c.Query("serieDesdeGrupoId")); grupoID != "" {
		equipos, err = h.svc.ListarEquiposLibresEnLaSerie(c.UserContext(), grupoID)
	} else {
		equipos, err = h.svc.ListarEquiposDisponiblesEn(c.UserContext(), fecha, horaInicio, horaFin, materiaID)
	}
	if err != nil {
		return mapearError(err)
	}

	ocupados, err := h.svc.ListarEquiposOcupadosEn(c.UserContext(), fecha, horaInicio, horaFin, claims.UserID, materiaID)
	if err != nil {
		return mapearError(err)
	}

	data := make([]equipoDisponibleResponse, len(equipos))
	for i, p := range equipos {
		data[i] = toEquipoDisponibleResponse(p)
	}
	tomados := make([]equipoOcupadoResponse, len(ocupados))
	for i, o := range ocupados {
		tomados[i] = toEquipoOcupadoResponse(o)
	}
	return c.JSON(equiposDisponiblesResponse{Data: data, Ocupados: tomados})
}

// PATCH /api/reservas/{id}/equipo — cambiar una reserva de
// máquina.
func (h *Handler) CambiarEquipoDeReserva(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	var req cambiarEquipoRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}
	if strings.TrimSpace(req.EquipoID) == "" {
		return fiber.NewError(fiber.StatusBadRequest, "hay que indicar el equipo nuevo")
	}
	soloEsta := req.SoloEsta == nil || *req.SoloEsta

	reserva, err := h.svc.CambiarEquipoDeReserva(c.UserContext(), c.Params("id"), req.EquipoID,
		claims.UserID, claims.Rol == "ADMIN", soloEsta)
	if err != nil {
		return mapearError(err)
	}
	return c.JSON(toReservaResponse(reserva))
}

// POST /api/reservas/{id}/pedido-de-liberacion — RF-04.12. Le
// manda al dueño de esa reserva un aviso y un correo diciendo que otro
// docente necesita ese equipo.
func (h *Handler) PedirLiberacionDeReserva(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	var req pedirLiberacionRequest
	// El cuerpo es opcional: pedir sin explicar nada es válido.
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&req); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
		}
	}
	mensaje := strings.TrimSpace(req.Mensaje)
	if len([]rune(mensaje)) > maxMensajeDelPedido {
		return fiber.NewError(fiber.StatusBadRequest,
			fmt.Sprintf("el mensaje no puede pasar de %d caracteres", maxMensajeDelPedido))
	}

	if err := h.svc.PedirLiberacionDeReserva(c.UserContext(), c.Params("id"), claims.UserID, mensaje); err != nil {
		return mapearError(err)
	}
	return c.SendStatus(fiber.StatusAccepted)
}

// maxMensajeDelPedido acota el texto libre del pedido.
const maxMensajeDelPedido = 500

// GET /api/reservas/{id} — la reserva propia; un Admin ve cualquiera.
//
// Completa el par con GET /api/grupos/{id}: una reserva es una máquina en un
// horario, el grupo es la clase entera. Se podía cancelar y cambiarle el equipo
// a una reserva que no se podía pedir.
func (h *Handler) ObtenerReserva(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	r, err := h.svc.ObtenerReserva(c.UserContext(), c.Params("id"), claims.UserID, autorizacion.Permite(claims.Rol, autorizacion.ReservasTodasLeer))
	if err != nil {
		return mapearError(err)
	}
	return c.JSON(toReservaResponse(r))
}
