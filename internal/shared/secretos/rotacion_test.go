package secretos

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestRotacionConservaDatosLegadosYVinculaContexto(t *testing.T) {
	anterior, _ := Nuevo(strings.Repeat("a", 48))
	nonce := make([]byte, anterior.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	// Formato real de la instalación anterior, sin versión ni AAD.
	legado := base64.StdEncoding.EncodeToString(anterior.aead.Seal(nonce, nonce, []byte("clave-anterior"), nil))
	jsonAnteriores, _ := json.Marshal([]string{strings.Repeat("a", 48)})
	actual, err := NuevoConAnteriores(strings.Repeat("b", 48), string(jsonAnteriores))
	if err != nil {
		t.Fatal(err)
	}
	contexto := "equipo_cuenta:equipo-1:cuenta-1"
	texto, err := actual.DescifrarConContexto(legado, contexto)
	if err != nil || texto != "clave-anterior" {
		t.Fatalf("lectura anterior: %v", err)
	}
	nuevo, err := actual.CifrarConContexto(texto, contexto)
	if err != nil || !actual.Vigente(nuevo, true) {
		t.Fatalf("nuevo formato: %v", err)
	}
	if _, err := actual.DescifrarConContexto(nuevo, "equipo_cuenta:otro:cuenta-1"); !errors.Is(err, ErrNoSePudoDescifrar) {
		t.Fatal("mover el ciphertext a otro registro debe fallar")
	}
	if _, err := actual.Descifrar(nuevo); !errors.Is(err, ErrNoSePudoDescifrar) {
		t.Fatal("no debe poder omitirse el contexto")
	}
	sinAnteriores, _ := Nuevo(strings.Repeat("b", 48))
	if recuperado, err := sinAnteriores.DescifrarConContexto(nuevo, contexto); err != nil || recuperado != texto {
		t.Fatal("el dato recifrado debe funcionar sin la clave anterior")
	}
	if _, err := sinAnteriores.Descifrar(legado); !errors.Is(err, ErrNoSePudoDescifrar) {
		t.Fatal("la clave nueva sola no debe abrir el backup anterior")
	}
	versionado, _ := anterior.Cifrar("dato-versionado")
	if texto, err := actual.Descifrar(versionado); err != nil || texto != "dato-versionado" {
		t.Fatalf("clave versionada anterior: %v", err)
	}
}

func TestClavesAnterioresInvalidasNoSeFiltranEnErrores(t *testing.T) {
	for _, lista := range []string{`["corta"]`, `{"secreto":"privado"}`, `["dato incompleto"`} {
		if _, err := NuevoConAnteriores(strings.Repeat("b", 48), lista); err == nil || strings.Contains(err.Error(), "dato incompleto") || strings.Contains(err.Error(), "privado") {
			t.Fatal("la configuración inválida debe rechazarse sin imprimir sus valores")
		}
	}
}
