package middleware

import (
	"context"
	"crypto/subtle"
	"errors"

	"github.com/gofiber/fiber/v2"
)

var ErrSesionNoVigente = errors.New("la sesión no está vigente")

// VerificadorSesion permite cambiar el almacenamiento sin cambiar el RBAC.
// El valor presentado por el cliente es opaco; nunca se persiste en claro.
type VerificadorSesion interface {
	Validar(context.Context, string) (*Claims, error)
	TokenCSRF(string) string
}

// TokenSesion acepta credenciales explícitas de clientes API o la cookie del
// navegador. En producción ambos caminos consultan sesiones revocables.
func TokenSesion(c *fiber.Ctx, nombreCookie string) string {
	if h := c.Get("Authorization"); len(h) > 7 && h[:7] == "Bearer " {
		return h[7:]
	}
	return c.Cookies(nombreCookie)
}

// CSRF exige origen permitido cuando lo presenta un navegador. Los clientes
// API sin cookies pueden usar su credencial explícita sin simular Origin.
func CSRF(origen, cookie string, sesiones VerificadorSesion) fiber.Handler {
	return func(c *fiber.Ctx) error {
		switch c.Method() {
		case "GET", "HEAD", "OPTIONS":
			return c.Next()
		}
		usaCookie := c.Cookies(cookie) != "" && c.Get("Authorization") == ""
		esNavegador := c.Get("X-SGRC-Client") == "browser" || usaCookie
		if o := c.Get("Origin"); (o != "" && o != origen) || (esNavegador && o != origen) {
			return fiber.NewError(fiber.StatusForbidden, "origen de la petición no permitido")
		}
		// El login no usa autorización ambiental: exige la contraseña o ID token.
		switch c.Path() {
		case "/api/auth/login", "/api/auth/registro", "/api/auth/google", "/api/auth/google/registro", "/api/auth/password/olvide", "/api/auth/password/restablecer":
			return c.Next()
		}
		if usaCookie {
			esperado := sesiones.TokenCSRF(c.Cookies(cookie))
			if recibido := c.Get("X-CSRF-Token"); recibido == "" || subtle.ConstantTimeCompare([]byte(recibido), []byte(esperado)) != 1 {
				return fiber.NewError(fiber.StatusForbidden, "no se pudo validar la petición; volvé a iniciar sesión")
			}
		}
		return c.Next()
	}
}
