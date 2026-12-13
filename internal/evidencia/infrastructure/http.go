package infrastructure

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/agustin-y2k/sgrc/internal/evidencia/application"
	"github.com/google/uuid"
)

type DestinoHTTP struct {
	URL   string
	Token string
}

type ReceptorHTTP struct {
	instancia string
	destinos  map[application.Tipo]DestinoHTTP
	cliente   *http.Client
}

func NuevoReceptorHTTP(instancia string, destinos map[application.Tipo]DestinoHTTP, cliente *http.Client) (*ReceptorHTTP, error) {
	if _, err := uuid.Parse(instancia); err != nil {
		return nil, errors.New("AUDIT_INSTANCE_ID debe ser un UUID estable de la instalación")
	}
	copia := make(map[application.Tipo]DestinoHTTP)
	if len(destinos) == 0 {
		return nil, errors.New("configurar al menos un destino de auditoría")
	}
	for tipo, d := range destinos {
		if tipo != application.Evidencia && tipo != application.Alerta {
			return nil, errors.New("tipo de destino de auditoría inválido")
		}
		u, err := url.Parse(d.URL)
		if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, errors.New("destino de auditoría inválido")
		}
		ip := net.ParseIP(u.Hostname())
		local := u.Scheme == "http" && (u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback()))
		if u.Scheme != "https" && !local {
			return nil, errors.New("los destinos de auditoría requieren HTTPS; HTTP sólo se admite en loopback")
		}
		if len(d.Token) < 32 || strings.ContainsAny(d.Token, "\r\n") {
			return nil, errors.New("cada destino requiere un token propio de al menos 32 bytes")
		}
		copia[tipo] = d
	}
	if cliente == nil {
		transporte := http.DefaultTransport.(*http.Transport).Clone()
		transporte.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		transporte.ResponseHeaderTimeout = 5 * time.Second
		transporte.DisableCompression = true
		cliente = &http.Client{Transport: transporte, Timeout: 5 * time.Second}
	}
	// Un redirect podría enviar la credencial o los eventos a otro destino.
	copiaCliente := *cliente
	copiaCliente.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if copiaCliente.Timeout <= 0 || copiaCliente.Timeout > 5*time.Second {
		copiaCliente.Timeout = 5 * time.Second
	}
	return &ReceptorHTTP{instancia: instancia, destinos: copia, cliente: &copiaCliente}, nil
}

func fallo(codigo string) error { return &application.FalloEntrega{Codigo: codigo} }

func (r *ReceptorHTTP) Entregar(ctx context.Context, tipo application.Tipo, e application.Entrega) error {
	d, ok := r.destinos[tipo]
	if !ok || len(e.Datos) > 65536 || !json.Valid(e.Datos) {
		return fallo("payload")
	}
	if _, err := uuid.Parse(e.ID); err != nil {
		return fallo("payload")
	}
	var identidad struct {
		ID string `json:"eventoId"`
	}
	if json.Unmarshal(e.Datos, &identidad) != nil || identidad.ID != e.ID {
		return fallo("payload")
	}
	cuerpo, err := json.Marshal(struct {
		Instancia string           `json:"instanciaId"`
		Tipo      application.Tipo `json:"tipo"`
		Secuencia int64            `json:"secuencia,omitempty"`
		Evento    json.RawMessage  `json:"evento"`
	}{r.instancia, tipo, e.Secuencia, e.Datos})
	if err != nil {
		return fallo("payload")
	}
	huella := sha256.Sum256(cuerpo)
	esperada := hex.EncodeToString(huella[:])
	peticion, err := http.NewRequestWithContext(ctx, http.MethodPost, d.URL, bytes.NewReader(cuerpo))
	if err != nil {
		return fallo("configuracion")
	}
	peticion.Header.Set("Content-Type", "application/json")
	peticion.Header.Set("Authorization", "Bearer "+d.Token)
	peticion.Header.Set("Idempotency-Key", r.instancia+":"+e.ID)
	peticion.Header.Set("X-Evidence-SHA256", esperada)
	respuesta, err := r.cliente.Do(peticion)
	if err != nil {
		return fallo("transporte")
	}
	defer func() { _ = respuesta.Body.Close() }()
	if respuesta.StatusCode < 200 || respuesta.StatusCode >= 300 {
		return fallo("estado-http")
	}
	contenido, err := io.ReadAll(io.LimitReader(respuesta.Body, 4097))
	if err != nil || len(contenido) > 4096 {
		return fallo("recibo")
	}
	var recibo struct {
		ID     string `json:"eventoId"`
		SHA256 string `json:"sha256"`
	}
	if json.Unmarshal(contenido, &recibo) != nil || recibo.ID != e.ID || recibo.SHA256 != esperada {
		return fallo("recibo")
	}
	return nil
}
