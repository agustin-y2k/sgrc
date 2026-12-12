package http

import (
	"github.com/agustin-y2k/sgrc/internal/auth/domain"
	"github.com/agustin-y2k/sgrc/internal/shared/paginacion"
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) AsignarPerfil(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}
	var req struct {
		Rol string `json:"rol"`
	}
	if len(c.Body()) > 1024 || c.BodyParser(&req) != nil || len(req.Rol) > 10 {
		return fiber.NewError(fiber.StatusBadRequest, "perfil inválido")
	}
	rol, err := domain.ParseRol(req.Rol)
	if err != nil {
		return mapearError(err)
	}
	if err := h.svc.AsignarPerfil(c.UserContext(), c.Params("id"), claims.UserID, rol); err != nil {
		return mapearError(err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// DestinatariosDePrestamo expone sólo las identidades aprobadas que
// necesita el mostrador; no habilita la consulta administrativa de usuarios.
func (h *Handler) DestinatariosDePrestamo(c *fiber.Ctx) error {
	pagina, err := paginacion.Parsear(c.Query("page"), c.Query("pageSize"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	estado := domain.EstadoAprobada
	usuarios, total, err := h.svc.Listar(c.UserContext(), &estado, nil, pagina)
	if err != nil {
		return mapearError(err)
	}
	type destinatario struct {
		ID       string `json:"id"`
		Nombre   string `json:"nombre"`
		Apellido string `json:"apellido"`
	}
	data := make([]destinatario, len(usuarios))
	for i, u := range usuarios {
		data[i] = destinatario{ID: u.ID, Nombre: u.Nombre, Apellido: u.Apellido}
	}
	return c.JSON(fiber.Map{"data": data, "meta": pagina.Meta(total)})
}
