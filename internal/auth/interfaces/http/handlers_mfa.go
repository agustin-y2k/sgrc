package http

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/agustin-y2k/sgrc/internal/auth/application"
	"github.com/agustin-y2k/sgrc/internal/shared/middleware"
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) ConMFA(mfa application.GestorMFA) *Handler {
	h.mfa = mfa
	return h
}

func (h *Handler) registrarRutasMFA(auth fiber.Router, aut middleware.Autenticacion) {
	if h.mfa == nil {
		return
	}
	mfa := auth.Group("/mfa", aut.RequeridaSinMFA(), middleware.RateLimit(30, time.Minute), func(c *fiber.Ctx) error {
		c.Set(fiber.HeaderCacheControl, "no-store")
		c.Set("Pragma", "no-cache")
		return c.Next()
	})
	mfa.Get("/", h.EstadoMFA)
	mfa.Post("/registro/inicio", h.IniciarRegistroMFA)
	mfa.Post("/registro/fin", h.CompletarRegistroMFA)
	mfa.Post("/verificacion/inicio", h.IniciarVerificacionMFA)
	mfa.Post("/verificacion/fin", h.CompletarVerificacionMFA)
	mfa.Post("/recuperacion", middleware.RateLimit(5, time.Minute), h.RecuperarMFA)
	mfa.Post("/codigos/renovar", middleware.RequireMFAReciente(), h.RenovarCodigosMFA)
	mfa.Delete("/credenciales/:id", h.EliminarCredencialMFA)
}

func referenciaMFA(c *fiber.Ctx) (application.ReferenciaSesion, error) {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return application.ReferenciaSesion{}, err
	}
	if claims.SesionID == "" {
		return application.ReferenciaSesion{}, fiber.ErrUnauthorized
	}
	return application.ReferenciaSesion{UsuarioID: claims.UserID, SesionID: claims.SesionID}, nil
}

func mapearErrorMFA(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, middleware.ErrSesionNoVigente):
		return fiber.NewError(fiber.StatusUnauthorized, "la sesión cambió; volvé a ingresar")
	case errors.Is(err, application.ErrMFARecienteNecesaria):
		c.Set(middleware.HeaderMFARequerida, "reciente")
		return fiber.NewError(fiber.StatusForbidden, err.Error())
	case errors.Is(err, application.ErrMFAPrimariaRecienteNecesaria),
		errors.Is(err, application.ErrMFAUltimaCredencial), errors.Is(err, application.ErrMFALimiteCredenciales):
		return fiber.NewError(fiber.StatusConflict, err.Error())
	case errors.Is(err, application.ErrMFADesafioVencido), errors.Is(err, application.ErrMFAInvalida):
		return fiber.NewError(fiber.StatusForbidden, err.Error())
	default:
		return fiber.NewError(fiber.StatusServiceUnavailable, "no se pudo completar la verificación; volvé a intentar")
	}
}

func (h *Handler) EstadoMFA(c *fiber.Ctx) error {
	ref, err := referenciaMFA(c)
	if err != nil {
		return err
	}
	estado, err := h.mfa.Estado(c.UserContext(), ref)
	if err != nil {
		return mapearErrorMFA(c, err)
	}
	return c.JSON(estado)
}

func (h *Handler) IniciarRegistroMFA(c *fiber.Ctx) error {
	ref, err := referenciaMFA(c)
	if err != nil {
		return err
	}
	desafio, err := h.mfa.IniciarRegistro(c.UserContext(), ref)
	if err != nil {
		return mapearErrorMFA(c, err)
	}
	return c.JSON(desafio)
}

func (h *Handler) IniciarVerificacionMFA(c *fiber.Ctx) error {
	ref, err := referenciaMFA(c)
	if err != nil {
		return err
	}
	desafio, err := h.mfa.IniciarVerificacion(c.UserContext(), ref)
	if err != nil {
		return mapearErrorMFA(c, err)
	}
	return c.JSON(desafio)
}

type completarMFARequest struct {
	DesafioID  string          `json:"desafioId"`
	Nombre     string          `json:"nombre"`
	Credencial json.RawMessage `json:"credencial"`
}

func (h *Handler) CompletarRegistroMFA(c *fiber.Ctx) error {
	return h.completarMFA(c, true)
}

func (h *Handler) CompletarVerificacionMFA(c *fiber.Ctx) error {
	return h.completarMFA(c, false)
}

func (h *Handler) completarMFA(c *fiber.Ctx, registro bool) error {
	ref, err := referenciaMFA(c)
	if err != nil {
		return err
	}
	var req completarMFARequest
	if len(c.Body()) > 140000 || c.BodyParser(&req) != nil || len(req.Credencial) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "respuesta de verificación inválida")
	}
	var resultado application.ResultadoMFA
	if registro {
		resultado, err = h.mfa.CompletarRegistro(c.UserContext(), ref, req.DesafioID, req.Nombre, req.Credencial)
	} else {
		resultado, err = h.mfa.CompletarVerificacion(c.UserContext(), ref, req.DesafioID, req.Credencial)
	}
	if err != nil {
		return mapearErrorMFA(c, err)
	}
	return h.responderMFA(c, resultado)
}

func (h *Handler) responderMFA(c *fiber.Ctx, resultado application.ResultadoMFA) error {
	token, err := h.publicarSesionEmitida(c, resultado.Sesion)
	if err != nil {
		return err
	}
	return c.JSON(struct {
		Token               string   `json:"token"`
		CodigosRecuperacion []string `json:"codigosRecuperacion,omitempty"`
	}{Token: token, CodigosRecuperacion: resultado.CodigosRecuperacion})
}

func (h *Handler) RecuperarMFA(c *fiber.Ctx) error {
	ref, err := referenciaMFA(c)
	if err != nil {
		return err
	}
	var req struct {
		Codigo string `json:"codigo"`
	}
	if len(c.Body()) > 1024 || c.BodyParser(&req) != nil {
		return fiber.NewError(fiber.StatusBadRequest, "código de recuperación inválido")
	}
	resultado, err := h.mfa.Recuperar(c.UserContext(), ref, req.Codigo)
	if err != nil {
		return mapearErrorMFA(c, err)
	}
	return h.responderMFA(c, resultado)
}

func (h *Handler) EliminarCredencialMFA(c *fiber.Ctx) error {
	ref, err := referenciaMFA(c)
	if err != nil {
		return err
	}
	if err := h.mfa.EliminarCredencial(c.UserContext(), ref, c.Params("id")); err != nil {
		return mapearErrorMFA(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) RenovarCodigosMFA(c *fiber.Ctx) error {
	ref, err := referenciaMFA(c)
	if err != nil {
		return err
	}
	codigos, err := h.mfa.RenovarCodigos(c.UserContext(), ref)
	if err != nil {
		return mapearErrorMFA(c, err)
	}
	return c.JSON(struct {
		Codigos []string `json:"codigosRecuperacion"`
	}{Codigos: codigos})
}
