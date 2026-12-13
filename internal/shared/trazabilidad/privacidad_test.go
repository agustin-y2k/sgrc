package trazabilidad

import (
	"strings"
	"testing"
)

func TestReferenciasNoExponenIdentidadYSeparanPropositos(t *testing.T) {
	p, err := NuevaPrivacidad([]byte(strings.Repeat("a", 48)))
	if err != nil {
		t.Fatal(err)
	}
	if p.Sujeto(" Ana@Escuela.test ") != p.Sujeto("ana@escuela.test") {
		t.Fatal("el email equivalente no correlaciona")
	}
	if p.Origen("::ffff:127.0.0.1") != p.Origen("127.0.0.1") {
		t.Fatal("la misma IP cambia de referencia")
	}
	if p.Origen("no-es-una-ip") != "" || p.Sujeto("") != "" {
		t.Fatal("se identificó un valor ausente o inválido")
	}
	ref := p.Sujeto("ana@escuela.test")
	if strings.Contains(ref, "ana") || strings.Contains(ref, "escuela") || len(ref) != 46 {
		t.Fatal("la referencia expone la identidad")
	}
	if p.referencia("o", "mismo") == p.referencia("u", "mismo") {
		t.Fatal("no hay separación de propósito")
	}
	otra, _ := NuevaPrivacidad([]byte(strings.Repeat("b", 48)))
	if ref == otra.Sujeto("ana@escuela.test") {
		t.Fatal("la referencia no depende de la clave")
	}
}
