package main

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	academichttp "github.com/agustin-y2k/sgrc/internal/academic/interfaces/http"
	auditoriahttp "github.com/agustin-y2k/sgrc/internal/auditoria/interfaces/http"
	authhttp "github.com/agustin-y2k/sgrc/internal/auth/interfaces/http"
	configuracionhttp "github.com/agustin-y2k/sgrc/internal/configuracion/interfaces/http"
	inventoryhttp "github.com/agustin-y2k/sgrc/internal/inventory/interfaces/http"
	reportinghttp "github.com/agustin-y2k/sgrc/internal/reporting/interfaces/http"
	reservationhttp "github.com/agustin-y2k/sgrc/internal/reservation/interfaces/http"
	"github.com/agustin-y2k/sgrc/internal/shared/middleware"
	"github.com/gofiber/fiber/v2"
)

type sesionPerfilDeTest struct{ verificada bool }

func (s sesionPerfilDeTest) Validar(context.Context, string) (*middleware.Claims, error) {
	c := &middleware.Claims{UserID: "00000000-0000-0000-0000-000000000001", SesionID: "00000000-0000-0000-0000-000000000002", Rol: "ADMIN"}
	if s.verificada {
		ahora := time.Now()
		c.MFAVerificadaEn = &ahora
	}
	return c, nil
}
func (s sesionPerfilDeTest) TokenCSRF(string) string { return "csrf" }

func appDePermisosDeTest(rol string, verificada bool) *fiber.App {
	app := fiber.New()
	aut := middleware.Autenticacion{Secret: []byte("secreto-de-prueba"), ExigirMFA: true, Sesiones: sesionPerfilDeTest{verificada: verificada},
		Vigente: func(context.Context, string) (middleware.EstadoDeCuenta, error) {
			return middleware.EstadoDeCuenta{Vigente: true, Rol: rol}, nil
		}}
	authhttp.RegisterRoutes(app, &authhttp.Handler{}, aut)
	academichttp.RegisterRoutes(app, &academichttp.Handler{}, aut)
	inventoryhttp.RegisterRoutes(app, &inventoryhttp.Handler{}, aut)
	reservationhttp.RegisterRoutes(app, &reservationhttp.Handler{}, aut)
	auditoriahttp.RegisterRoutes(app, &auditoriahttp.Handler{}, aut)
	reportinghttp.RegisterRoutes(app, &reportinghttp.Handler{}, aut)
	configuracionhttp.RegisterRoutes(app, nil, aut)
	return app
}

func TestPerfilesHTTP_LosPerfilesLimitadosNoHeredanADMINDelToken(t *testing.T) {
	for _, rol := range []string{"OPERADOR", "AUDITOR", "DOCENTE"} {
		t.Run(rol, func(t *testing.T) {
			app := appDePermisosDeTest(rol, true)
			for _, caso := range []struct{ metodo, ruta string }{
				{"GET", "/api/auth/usuarios"}, {"POST", "/api/auth/admins"},
				{"PATCH", "/api/auth/usuarios/otro/rol"}, {"POST", "/api/auth/usuarios/otro/reset-password"},
				{"POST", "/api/auth/usuarios/otro/promover-a-admin"}, {"POST", "/api/auth/usuarios/otro/degradar-a-docente"},
				{"DELETE", "/api/auth/usuarios/otro"}, {"POST", "/api/equipos"}, {"PATCH", "/api/equipos/otro"},
				{"PUT", "/api/configuracion/operacion/"}, {"POST", "/api/ciclos"}, {"POST", "/api/bloqueos"},
				{"GET", "/api/licencias"},
			} {
				resp, err := app.Test(httptest.NewRequest(caso.metodo, caso.ruta, nil))
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != 403 {
					t.Errorf("%s %s: esperaba 403, recibió %d", caso.metodo, caso.ruta, resp.StatusCode)
				}
			}
			if rol != "DOCENTE" {
				for _, ruta := range []string{"/api/cuentas/otra/password", "/api/reservas", "/api/pedidos-de-materia"} {
					resp, err := app.Test(httptest.NewRequest("POST", ruta, nil))
					if err != nil {
						t.Fatal(err)
					}
					resp.Body.Close()
					if resp.StatusCode != 403 {
						t.Errorf("%s: esperaba 403, recibió %d", ruta, resp.StatusCode)
					}
				}
			}
			if rol == "AUDITOR" {
				for _, ruta := range []string{"/api/prestamos", "/api/prestamos/recibir", "/api/incidencias"} {
					resp, err := app.Test(httptest.NewRequest("POST", ruta, nil))
					if err != nil {
						t.Fatal(err)
					}
					resp.Body.Close()
					if resp.StatusCode != 403 {
						t.Errorf("%s: esperaba 403, recibió %d", ruta, resp.StatusCode)
					}
				}
			}
		})
	}
}

func TestPerfilesHTTP_TampocoSeConsultaAuditoriaSinMFA(t *testing.T) {
	app := appDePermisosDeTest("AUDITOR", false)
	resp, err := app.Test(httptest.NewRequest("GET", "/api/auditoria/", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 403 || resp.Header.Get(middleware.HeaderMFARequerida) != "verificacion" {
		t.Fatal("la consulta no exigió MFA")
	}
}

func TestPerfilesHTTP_SalidaDeAuditoriaExigeLecturaYMFA(t *testing.T) {
	for _, rol := range []string{"DOCENTE", "OPERADOR", "AUDITOR", "ADMIN"} {
		for _, mfa := range []bool{false, true} {
			app := appDePermisosDeTest(rol, mfa)
			resp, err := app.Test(httptest.NewRequest("GET", "/api/auditoria/salida", nil))
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			esperado := 403
			if mfa && (rol == "AUDITOR" || rol == "ADMIN") {
				esperado = 503
			} // El fixture no tiene repositorio; llegó al handler.
			if resp.StatusCode != esperado {
				t.Fatalf("rol=%s mfa=%v estado=%d", rol, mfa, resp.StatusCode)
			}
		}
	}
}
