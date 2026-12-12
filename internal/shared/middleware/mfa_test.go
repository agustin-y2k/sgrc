package middleware

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/agustin-y2k/sgrc/internal/shared/autorizacion"
	"github.com/gofiber/fiber/v2"
)

type verificadorMFADeTest struct{ claims Claims }

func (v verificadorMFADeTest) Validar(context.Context, string) (*Claims, error) {
	copia := v.claims
	return &copia, nil
}
func (v verificadorMFADeTest) TokenCSRF(string) string { return "csrf" }

func TestMFA_LosPerfilesPrivilegiadosNecesitanSegundoFactor(t *testing.T) {
	for _, rol := range []string{"ADMIN", "OPERADOR", "AUDITOR"} {
		t.Run(rol, func(t *testing.T) {
			app := fiber.New()
			aut := Autenticacion{Secret: []byte("secreto-de-prueba"), ExigirMFA: true,
				Sesiones: verificadorMFADeTest{claims: Claims{SesionID: "sesion", Rol: "DOCENTE"}},
				Vigente: func(context.Context, string) (EstadoDeCuenta, error) {
					return EstadoDeCuenta{Vigente: true, Rol: rol}, nil
				}}
			app.Get("/operacion", aut.Requerida(), func(c *fiber.Ctx) error { return c.SendStatus(200) })
			app.Get("/preparar-mfa", aut.RequeridaSinMFA(), func(c *fiber.Ctx) error { return c.SendStatus(200) })
			for _, caso := range []struct {
				ruta   string
				codigo int
			}{{"/operacion", 403}, {"/preparar-mfa", 200}} {
				resp, err := app.Test(httptest.NewRequest("GET", caso.ruta, nil))
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				if resp.StatusCode != caso.codigo {
					t.Errorf("%s: esperaba %d, recibió %d", caso.ruta, caso.codigo, resp.StatusCode)
				}
			}
		})
	}
}

func TestMFA_NoAceptaPruebasViejasFuturasNiDeRecuperacion(t *testing.T) {
	ahora := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	for _, caso := range []struct {
		nombre           string
		antiguedad       time.Duration
		recuperacion     bool
		valida, reciente bool
	}{
		{"reciente", -time.Minute, false, true, true},
		{"requiere nueva prueba", -6 * time.Minute, false, true, false},
		{"jornada vencida", -9 * time.Hour, false, false, false},
		{"timestamp futuro", time.Hour, false, false, false},
		{"recuperacion restringida", -time.Minute, true, false, false},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			instante := ahora.Add(caso.antiguedad)
			claims := &Claims{SesionID: "sesion", MFAVerificadaEn: &instante, MFARecuperacion: caso.recuperacion}
			if MFAValidaEn(claims, ahora) != caso.valida || MFARecienteEn(claims, ahora) != caso.reciente {
				t.Fatal("se aceptó un nivel de verificación incorrecto")
			}
		})
	}
	if MFAValidaEn(nil, ahora) || MFAValidaEn(&Claims{}, ahora) {
		t.Fatal("una sesión sin prueba obtuvo MFA")
	}
}

func TestMFA_UnTokenNoPuedeDeclararSuPropiaVerificacion(t *testing.T) {
	var claims Claims
	err := json.Unmarshal([]byte(`{"SesionID":"inventada","MFAVerificadaEn":"2026-12-11T10:00:00Z","mfa":true}`), &claims)
	if err != nil {
		t.Fatal(err)
	}
	if claims.SesionID != "" || claims.MFAVerificadaEn != nil {
		t.Fatal("los claims externos consiguieron declarar evidencia de MFA")
	}
}

func TestPermisos_OperadorYAuditorNoAdministranRoles(t *testing.T) {
	for _, rol := range []string{"OPERADOR", "AUDITOR", "DOCENTE", "DESCONOCIDO"} {
		t.Run(rol, func(t *testing.T) {
			app := fiber.New()
			app.Post("/roles", func(c *fiber.Ctx) error {
				c.Locals("claims", &Claims{Rol: rol})
				return c.Next()
			}, RequirePermiso(autorizacion.RolesAsignar), func(c *fiber.Ctx) error {
				t.Fatal("se ejecutó una operación de roles sin autorización")
				return nil
			})
			resp, err := app.Test(httptest.NewRequest("POST", "/roles", nil))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != 403 {
				t.Fatalf("esperaba 403, recibió %d", resp.StatusCode)
			}
		})
	}
}

func TestMFA_AccionSensibleRechazaContextoAusenteYPruebaNoReciente(t *testing.T) {
	for _, caso := range []struct {
		nombre   string
		contexto bool
		edad     time.Duration
		codigo   int
	}{
		{"sin contexto", false, time.Minute, 503},
		{"prueba vieja", true, 6 * time.Minute, 403},
		{"prueba reciente", true, time.Minute, 200},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			app := fiber.New()
			app.Post("/accion", func(c *fiber.Ctx) error {
				instante := time.Now().Add(-caso.edad)
				c.Locals("claims", &Claims{SesionID: "sesion", MFAVerificadaEn: &instante})
				if caso.contexto {
					c.Locals(claveExigenciaMFA, true)
				}
				return c.Next()
			}, RequireMFAReciente(), func(c *fiber.Ctx) error { return c.SendStatus(200) })
			resp, err := app.Test(httptest.NewRequest("POST", "/accion", nil))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != caso.codigo {
				t.Fatalf("esperaba %d, recibió %d", caso.codigo, resp.StatusCode)
			}
		})
	}
}
