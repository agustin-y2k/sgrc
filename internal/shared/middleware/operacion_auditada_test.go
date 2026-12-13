package middleware

import (
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestOperacionAuditada_NoPublicaSecretoNiCookieSiFallaCommit(t *testing.T) {
	llamadas := 0
	aut := Autenticacion{OperacionAuditada: func(ctx context.Context, fn func(context.Context) error) error {
		if err := fn(ctx); err != nil {
			return err
		}
		return errors.New("fallo de commit")
	}}
	app := fiber.New()
	app.Post("/api/cuentas/id/password", aut.continuar, func(c *fiber.Ctx) error {
		llamadas++
		c.Cookie(&fiber.Cookie{Name: "sesion", Value: "no-publicar"})
		c.Set(fiber.HeaderLocation, "/exito")
		return c.JSON(fiber.Map{"password": "secreto-no-publicar"})
	})
	resp, err := app.Test(httptest.NewRequest("POST", "/api/cuentas/id/password", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	cuerpo, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 503 || resp.Header.Get("Set-Cookie") != "" || resp.Header.Get("Location") != "" || strings.Contains(string(cuerpo), "secreto-no-publicar") || llamadas != 1 {
		t.Fatal("se publicó una respuesta de la operación no confirmada o se repitió el handler")
	}
}

func TestOperacionAuditada_RespuestaDeConflictoRevierteSinPerderElContrato(t *testing.T) {
	revertida := false
	aut := Autenticacion{OperacionAuditada: func(ctx context.Context, fn func(context.Context) error) error {
		err := fn(ctx)
		revertida = err != nil
		return err
	}}
	app := fiber.New()
	app.Patch("/api/equipos/id", aut.continuar, func(c *fiber.Ctx) error { return c.Status(409).JSON(fiber.Map{"codigo": "version-obsoleta"}) })
	resp, err := app.Test(httptest.NewRequest("PATCH", "/api/equipos/id", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	cuerpo, _ := io.ReadAll(resp.Body)
	if !revertida || resp.StatusCode != 409 || !strings.Contains(string(cuerpo), "version-obsoleta") {
		t.Fatal("se confirmó un rechazo o se alteró el contrato del conflicto")
	}
}

func TestOperacionAuditada_NoIncluyeLaCeremoniaMFAEnUnaTransaccionExterior(t *testing.T) {
	aut := Autenticacion{OperacionAuditada: func(context.Context, func(context.Context) error) error {
		t.Error("una ceremonia MFA no comparte el consumo del desafío con su verificación")
		return nil
	}}
	app := fiber.New()
	app.Post("/api/auth/mfa/verificacion/fin", aut.continuar, func(c *fiber.Ctx) error { return c.SendStatus(204) })
	resp, err := app.Test(httptest.NewRequest("POST", "/api/auth/mfa/verificacion/fin", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 204 {
		t.Fatal("no llegó al handler de MFA")
	}
}
