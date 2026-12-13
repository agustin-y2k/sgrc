package middleware

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/agustin-y2k/sgrc/internal/shared/audit"
	"github.com/agustin-y2k/sgrc/internal/shared/trazabilidad"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type registroDeRechazos struct {
	eventos   []audit.EventoSeguridad
	contextos []trazabilidad.Datos
	fallar    bool
}

func (r *registroDeRechazos) RegistrarSeguridad(ctx context.Context, e audit.EventoSeguridad) error {
	r.eventos = append(r.eventos, e)
	r.contextos = append(r.contextos, trazabilidad.De(ctx))
	if r.fallar {
		return errors.New("privado")
	}
	return nil
}

func TestAuditoriaSeguridad_PrivacidadLimiteYFalloIndependiente(t *testing.T) {
	privacidad, err := trazabilidad.NuevaPrivacidad([]byte(strings.Repeat("s", 40)))
	if err != nil {
		t.Fatal(err)
	}
	registro := &registroDeRechazos{}
	a := NuevaAuditoriaSeguridad(registro, privacidad)
	// Mantener una misma ventana sin depender de la velocidad de la máquina.
	a.limite.inicio = time.Now().Add(time.Minute)
	app := fiber.New()
	app.Use(a.Observar())
	app.Post("/api/auth/login", func(*fiber.Ctx) error { return fiber.ErrUnauthorized })
	var anterior string
	for i := 0; i < 53; i++ {
		req := httptest.NewRequest("POST", "/api/auth/login?password=no-registrar", strings.NewReader(`{"email":"Persona@prueba.test","password":"no-registrar"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Request-ID", "id-controlado-por-el-cliente")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Fatal("el registro modificó el rechazo")
		}
		id := resp.Header.Get("X-Request-ID")
		if _, err := uuid.Parse(id); err != nil || id == anterior {
			t.Fatal("la correlación no fue generada por el servidor")
		}
		anterior = id
	}
	if len(registro.eventos) != 50 || a.Omitidos() != 3 {
		t.Fatal("la saturación debe contabilizarse sin llenar la base")
	}
	for i, e := range registro.eventos {
		if e.Accion != audit.LoginRechazado || e.Resultado != audit.Rechazado || e.ActorID != "" || registro.contextos[i].SujetoRef != privacidad.Sujeto("persona@prueba.test") {
			t.Fatal("clasificación o seudonimización incorrecta")
		}
	}
	registro.fallar = true
	a.limite.inicio = time.Time{}
	resp, err := app.Test(httptest.NewRequest("POST", "/api/auth/login", nil))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 401 || a.Omitidos() != 4 {
		t.Fatal("un fallo del registro concedió acceso o se omitió sin contar")
	}
}
