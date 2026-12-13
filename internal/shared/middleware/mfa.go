package middleware

import (
	"time"

	"github.com/agustin-y2k/sgrc/internal/shared/autorizacion"
	"github.com/gofiber/fiber/v2"
)

const HeaderMFARequerida = "X-MFA-Requerida"
const claveExigenciaMFA = "sgrc-exigir-mfa"

// MFAValidaEn sólo acepta evidencia de la sesión de servidor. La sesión de
// recuperación permite registrar un reemplazo, pero no ejecutar tareas.
func MFAValidaEn(claims *Claims, ahora time.Time) bool {
	return claims != nil && claims.SesionID != "" && !claims.MFARecuperacion &&
		claims.MFAVerificadaEn != nil && !claims.MFAVerificadaEn.IsZero() &&
		!claims.MFAVerificadaEn.After(ahora.Add(30*time.Second)) &&
		!claims.MFAVerificadaEn.Before(ahora.Add(-8*time.Hour))
}

func MFARecienteEn(claims *Claims, ahora time.Time) bool {
	return MFAValidaEn(claims, ahora) && !claims.MFAVerificadaEn.Before(ahora.Add(-5*time.Minute))
}

func pedirMFA(c *fiber.Ctx, motivo string) error {
	c.Set(HeaderMFARequerida, motivo)
	return fiber.NewError(fiber.StatusForbidden, "verificá tu identidad para continuar")
}

// RequireMFAReciente protege acciones de alto impacto. El contexto de
// autenticación debe existir incluso en los adaptadores de prueba sin MFA.
func RequireMFAReciente() fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims := ClaimsFromCtx(c)
		if claims == nil {
			return fiber.ErrUnauthorized
		}
		exigir, configurada := c.Locals(claveExigenciaMFA).(bool)
		if !configurada {
			return fiber.NewError(fiber.StatusServiceUnavailable, "no se pudo comprobar la autenticación reforzada")
		}
		if exigir && !MFARecienteEn(claims, time.Now()) {
			return pedirMFA(c, "reciente")
		}
		return c.Next()
	}
}

// La revelación pública de una cuenta común sigue disponible al docente;
// cualquier revelación desde un perfil privilegiado exige MFA reciente.
func RequireMFARecienteSiPrivilegiado() fiber.Handler {
	verificar := RequireMFAReciente()
	return func(c *fiber.Ctx) error {
		claims := ClaimsFromCtx(c)
		if claims == nil {
			return fiber.ErrUnauthorized
		}
		if autorizacion.RequiereMFA(claims.Rol) {
			return verificar(c)
		}
		return c.Next()
	}
}
