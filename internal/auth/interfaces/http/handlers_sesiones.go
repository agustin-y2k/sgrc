package http

import (
	"errors"
	"time"

	"github.com/agustin-y2k/sgrc/internal/auth/application"
	"github.com/agustin-y2k/sgrc/internal/shared/middleware"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func (h *Handler) ConSesiones(s application.GestorSesiones, cookie string, segura bool) *Handler {
	h.sesiones, h.cookieSesion, h.cookieSegura = s, cookie, segura
	return h
}

func (h *Handler) esNavegador(c *fiber.Ctx) bool {
	return c.Get("X-SGRC-Client") == "browser" || c.Get("Origin") != "" || c.Cookies(h.cookieSesion) != ""
}

func (h *Handler) publicarSesion(c *fiber.Ctx, firmado string, reemplazo bool) (string, error) {
	if h.sesiones == nil {
		return firmado, nil
	} // Adaptadores de pruebas del contrato de aplicación.
	credencial, err := h.sesiones.Emitir(c.UserContext(), firmado, middleware.TokenSesion(c, h.cookieSesion), reemplazo)
	if errors.Is(err, middleware.ErrSesionNoVigente) {
		return "", fiber.NewError(fiber.StatusUnauthorized, "la sesión cambió; volvé a ingresar")
	}
	if err != nil {
		return "", fiber.NewError(fiber.StatusServiceUnavailable, "no se pudo guardar la sesión; volvé a ingresar")
	}
	return h.publicarSesionEmitida(c, credencial)
}

func (h *Handler) publicarSesionEmitida(c *fiber.Ctx, credencial application.SesionEmitida) (string, error) {
	if !h.esNavegador(c) {
		return credencial.Token, nil
	}
	if h.cookieSesion == "" {
		return "", fiber.NewError(fiber.StatusServiceUnavailable, "no se pudo establecer la sesión")
	}
	cookie := &fiber.Cookie{Name: h.cookieSesion, Value: credencial.Token, Path: "/", HTTPOnly: true, Secure: h.cookieSegura, SameSite: "Strict", SessionOnly: !credencial.Recordarme}
	if credencial.Recordarme {
		cookie.Expires = credencial.Expira
		cookie.MaxAge = int(time.Until(credencial.Expira).Seconds())
	}
	c.Cookie(cookie)
	// token conserva el nombre del contrato anterior, pero en el navegador es
	// únicamente un token CSRF: sin la cookie no permite autenticarse.
	return credencial.CSRF, nil
}

func (h *Handler) Logout(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}
	if claims.SesionID == "" {
		return fiber.ErrUnauthorized
	}
	if err := h.sesiones.RevocarID(c.UserContext(), claims.UserID, claims.SesionID); err != nil {
		return fiber.NewError(fiber.StatusServiceUnavailable, "no se pudo cerrar la sesión; probá de nuevo")
	}
	c.Cookie(&fiber.Cookie{Name: h.cookieSesion, Value: "", Path: "/", Secure: h.cookieSegura, HTTPOnly: true, SameSite: "Strict", MaxAge: -1, Expires: time.Unix(1, 0)})
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) ListarSesiones(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}
	lista, err := h.sesiones.Listar(c.UserContext(), claims.UserID, middleware.TokenSesion(c, h.cookieSesion))
	if err != nil {
		return fiber.NewError(fiber.StatusServiceUnavailable, "no se pudieron consultar las sesiones")
	}
	return c.JSON(fiber.Map{"data": lista})
}

func (h *Handler) RevocarSesion(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "sesión inválida")
	}
	if err := h.sesiones.RevocarID(c.UserContext(), claims.UserID, id.String()); err != nil {
		return fiber.NewError(fiber.StatusServiceUnavailable, "no se pudo cerrar la sesión")
	}
	return c.SendStatus(fiber.StatusNoContent)
}
