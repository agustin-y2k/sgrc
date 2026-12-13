package infrastructure

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/agustin-y2k/sgrc/internal/evidencia/application"
	"github.com/google/uuid"
)

func TestReceptor_ExigeReciboYNoSigueRedirects(t *testing.T) {
	var filtraciones atomic.Int32
	otro := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		filtraciones.Add(1)
		w.WriteHeader(204)
	}))
	defer otro.Close()
	id, instancia := uuid.NewString(), uuid.NewString()
	e := application.Entrega{ID: id, Secuencia: 3, Datos: json.RawMessage(`{"eventoId":"` + id + `"}`)}
	for _, caso := range []string{"correcto", "id-ajeno", "huella-ajena", "sin-recibo", "grande", "redirect", "error"} {
		t.Run(caso, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
					return
				}
				h := sha256.Sum256(b)
				huella := hex.EncodeToString(h[:])
				if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("x", 40) || r.Header.Get("Idempotency-Key") != instancia+":"+id || r.Header.Get("X-Evidence-SHA256") != huella {
					t.Error("el envío no conserva autenticación e identidad")
				}
				switch caso {
				case "redirect":
					w.Header().Set("Location", otro.URL)
					w.WriteHeader(307)
					return
				case "error":
					w.WriteHeader(503)
					return
				case "sin-recibo":
					w.WriteHeader(204)
					return
				case "grande":
					_, _ = w.Write([]byte(strings.Repeat("x", 4097)))
					return
				}
				reciboID := id
				if caso == "id-ajeno" {
					reciboID = uuid.NewString()
				}
				if caso == "huella-ajena" {
					huella = strings.Repeat("0", 64)
				}
				_ = json.NewEncoder(w).Encode(map[string]string{"eventoId": reciboID, "sha256": huella})
			}))
			defer s.Close()
			d := DestinoHTTP{URL: s.URL, Token: strings.Repeat("x", 40)}
			r, err := NuevoReceptorHTTP(instancia, map[application.Tipo]DestinoHTTP{application.Evidencia: d, application.Alerta: d}, nil)
			if err != nil {
				t.Fatal(err)
			}
			err = r.Entregar(context.Background(), application.Evidencia, e)
			if (err == nil) != (caso == "correcto") {
				t.Fatalf("resultado inesperado: %v", err)
			}
		})
	}
	if filtraciones.Load() != 0 {
		t.Fatal("se siguió un redirect con evidencia o credenciales")
	}
}

func TestReceptor_RechazaDestinosInseguros(t *testing.T) {
	for _, u := range []string{"http://receptor.test", "https://user:password@receptor.test", "https://receptor.test?token=privado", "https://receptor.test#privado", "file:///tmp/evidencia"} {
		d := DestinoHTTP{URL: u, Token: strings.Repeat("x", 40)}
		if _, err := NuevoReceptorHTTP(uuid.NewString(), map[application.Tipo]DestinoHTTP{application.Evidencia: d, application.Alerta: d}, nil); err == nil {
			t.Fatalf("se admitió %s", u)
		}
	}
}
