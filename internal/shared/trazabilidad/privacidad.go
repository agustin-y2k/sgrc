package trazabilidad

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net"
	"strings"
)

// Privacidad produce referencias seudónimas para correlacionar intentos sin
// copiar IP o email al registro de seguridad. La clave es propia del propósito.
type Privacidad struct{ clave []byte }

func NuevaPrivacidad(clave []byte) (*Privacidad, error) {
	if len(clave) < 32 || strings.Contains(strings.ToLower(string(clave)), "cambiar") {
		return nil, errors.New("AUDIT_CORRELATION_SECRET requiere una clave aleatoria propia de al menos 32 bytes")
	}
	return &Privacidad{clave: append([]byte(nil), clave...)}, nil
}

func (p *Privacidad) referencia(tipo, valor string) string {
	if valor == "" {
		return ""
	}
	mac := hmac.New(sha256.New, p.clave)
	_, _ = mac.Write([]byte("sgrc:auditoria:" + tipo + ":" + valor))
	return tipo + "1." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (p *Privacidad) Origen(ip string) string {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return ""
	}
	return p.referencia("o", parsed.String())
}

func (p *Privacidad) Sujeto(email string) string {
	if len(email) > 254 {
		return ""
	}
	return p.referencia("u", strings.ToLower(strings.TrimSpace(email)))
}
