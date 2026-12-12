// Package secretos cifra y descifra los datos que el sistema tiene que poder
// LEER de vuelta, a diferencia de una contraseña de usuario, que se hashea.
//
// Hoy lo usa una sola cosa: las contraseñas de las cuentas de cada equipo
// (RF-03.22). A un hash no se le puede preguntar cuál era la contraseña, y ahí
// el punto entero es poder decírsela a quien tiene que abrir la máquina.
//
// Qué protege y qué no, porque la diferencia importa:
//
//   - SÍ protege la copia del archivo. `make backup` produce un volcado SQL en
//     texto plano que se copia a un pendrive, se manda por correo o queda en
//     una carpeta compartida. Sin esto, ese archivo ES la lista de contraseñas
//     de todas las máquinas de la institución.
//   - NO protege de quien tenga la clave. Vive en el mismo `.env` que la
//     contraseña de la base, en el mismo servidor. Alguien que entra al
//     servidor tiene las dos cosas.
//   - NO decide quién ve qué. Eso es control de acceso y vive en la
//     aplicación, no acá.
package secretos

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrSinClave es lo que se responde cuando el despliegue no configuró
	// CUENTAS_SECRET. No es un fallo del sistema: es una función que ese
	// despliegue no habilitó, igual que el correo o el ingreso con Google.
	ErrSinClave = errors.New("este despliegue no tiene configurada la clave para guardar contraseñas (CUENTAS_SECRET en el .env)")

	// ErrSecretoCorto es el piso de entropía. No hay un RFC que lo fije para
	// esto como el 8725 §3.5 lo fija para HS256, pero el razonamiento es el
	// mismo: la clave de AES-256 sale de un SHA-256 del secreto, así que por más
	// que la clave derivada siempre mida 32 bytes, lo que un atacante tiene que
	// adivinar es el secreto, no la clave. Con un secreto corto, el volcado de
	// la base se abre probando palabras.
	//
	// Se pide el mismo mínimo que JWT_SECRET a propósito: son los dos secretos
	// del .env y no hay ninguna razón para que uno se valide y el otro no.
	ErrSecretoCorto = errors.New("el secreto es demasiado corto")

	// ErrNoSePudoDescifrar cubre los tres casos que son el mismo problema
	// desde afuera: la clave cambió, el texto se corrompió, o alguien lo
	// alteró. No se distinguen a propósito — un mensaje que dijera "la clave
	// es incorrecta" versus "el dato está alterado" le contaría a un atacante
	// cuál de las dos cosas tiene mal.
	ErrNoSePudoDescifrar = errors.New("no se pudo descifrar el dato guardado")
)

// MinLongitudSecreto es el largo mínimo que se le acepta a CUENTAS_SECRET, en
// bytes. Es el mismo número que el mínimo de JWT_SECRET; ver ErrSecretoCorto.
const MinLongitudSecreto = 32

// Cifrador guarda y recupera secretos con AES-256-GCM. GCM y no CBC porque
// además de cifrar autentica: un valor alterado en la base no descifra a
// basura silenciosa, falla.
type Cifrador struct {
	aead   cipher.AEAD
	id     string
	claves map[string]cipher.AEAD
}

// Nuevo deriva la clave de cifrado del secreto del .env. Devuelve nil sin
// error cuando el secreto está vacío: el despliegue que no lo configura sigue
// funcionando, solo que sin poder guardar contraseñas. Quien lo use tiene que
// tratar el nil como "esta función no está disponible" — Cifrar y Descifrar
// sobre un *Cifrador nil responden ErrSinClave en vez de romper.
func Nuevo(secreto string) (*Cifrador, error) {
	if secreto == "" {
		return nil, nil
	}
	// Vacío es "no configurado" y corto es "configurado mal": son dos casos
	// distintos y por eso uno devuelve nil y el otro un error. El corto tiene
	// que frenar el arranque, porque si no el despliegue queda cifrando las
	// contraseñas de todas las máquinas con algo que se adivina.
	if len(secreto) < MinLongitudSecreto {
		return nil, fmt.Errorf("%w: tiene %d bytes y hacen falta al menos %d "+
			"(generalo con `openssl rand -base64 48`)",
			ErrSecretoCorto, len(secreto), MinLongitudSecreto)
	}
	// SHA-256 del secreto y no el secreto crudo: AES-256 necesita una clave de
	// exactamente 32 bytes, y pedirle a quien despliega que escriba 32 bytes
	// exactos —ni uno más— es una restricción que no aporta nada y que se
	// equivoca fácil. El mínimo de arriba sí aporta; un máximo no.
	clave := sha256.Sum256([]byte(secreto))
	bloque, err := aes.NewCipher(clave[:])
	if err != nil {
		return nil, fmt.Errorf("armando el cifrador: %w", err)
	}
	aead, err := cipher.NewGCM(bloque)
	if err != nil {
		return nil, fmt.Errorf("armando GCM: %w", err)
	}
	huella := sha256.Sum256(append([]byte("sgrc:key-id:"), clave[:]...))
	id := hex.EncodeToString(huella[:8])
	return &Cifrador{aead: aead, id: id, claves: map[string]cipher.AEAD{id: aead}}, nil
}

// Las claves anteriores son sólo de lectura. JSON evita ambigüedad cuando
// un secreto contiene comas o espacios; nunca se incluyen valores en errores.
func NuevoConAnteriores(secreto, anterioresJSON string) (*Cifrador, error) {
	c, err := Nuevo(secreto)
	if err != nil {
		return nil, err
	}
	var anteriores []string
	if strings.TrimSpace(anterioresJSON) != "" {
		if err := json.Unmarshal([]byte(anterioresJSON), &anteriores); err != nil || len(anteriores) > 8 {
			return nil, errors.New("la lista de claves anteriores debe ser un array JSON de hasta ocho secretos")
		}
	}
	if c == nil && len(anteriores) > 0 {
		return nil, errors.New("las claves anteriores requieren una clave activa")
	}
	for _, secretoAnterior := range anteriores {
		anterior, err := Nuevo(secretoAnterior)
		if err != nil || anterior == nil {
			return nil, errors.New("hay una clave anterior inválida")
		}
		c.claves[anterior.id] = anterior.aead
	}
	return c, nil
}

// Disponible dice si este despliegue puede guardar secretos. Es lo que
// consulta la capa de aplicación para responder "esto no está configurado"
// antes de intentar nada.
func (c *Cifrador) Disponible() bool { return c != nil }

// Cifrar devuelve el texto listo para guardar en una columna de texto: el
// nonce y el resultado juntos, en base64.
//
// El nonce es nuevo en cada llamada, y por eso cifrar dos veces la misma
// contraseña da dos textos distintos. Es deliberado: con un nonce fijo, dos
// filas iguales se verían iguales en la base, y eso le diría a quien mire el
// volcado que dos máquinas comparten la contraseña sin necesidad de
// descifrar nada.
func (c *Cifrador) Cifrar(texto string) (string, error) {
	return c.CifrarConContexto(texto, "")
}

func (c *Cifrador) CifrarConContexto(texto, contexto string) (string, error) {
	if !c.Disponible() {
		return "", ErrSinClave
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generando el nonce: %w", err)
	}
	// Seal agrega el resultado atrás del nonce, así queda todo en un solo
	// valor y no hay que guardar dos columnas que podrían separarse.
	prefijo := "gcm1:" + c.id + ":"
	if contexto != "" {
		prefijo = "gcm2:" + c.id + ":"
	}
	sellado := c.aead.Seal(nonce, nonce, []byte(texto), []byte(prefijo+contexto))
	return prefijo + base64.StdEncoding.EncodeToString(sellado), nil
}

// Descifrar recupera el texto original de lo que devolvió Cifrar.
func (c *Cifrador) Descifrar(guardado string) (string, error) {
	return c.DescifrarConContexto(guardado, "")
}

func (c *Cifrador) DescifrarConContexto(guardado, contexto string) (string, error) {
	if !c.Disponible() {
		return "", ErrSinClave
	}
	var aad []byte
	claves := []cipher.AEAD{c.aead}
	if strings.HasPrefix(guardado, "gcm") {
		partes := strings.SplitN(guardado, ":", 3)
		if len(partes) != 3 || (partes[0] != "gcm1" && partes[0] != "gcm2") {
			return "", ErrNoSePudoDescifrar
		}
		clave, ok := c.claves[partes[1]]
		if !ok {
			return "", ErrNoSePudoDescifrar
		}
		if partes[0] == "gcm2" && contexto == "" {
			return "", ErrNoSePudoDescifrar
		}
		if partes[0] == "gcm1" {
			contexto = ""
		}
		aad = []byte(partes[0] + ":" + partes[1] + ":" + contexto)
		guardado = partes[2]
		claves = []cipher.AEAD{clave}
	} else {
		// Lectura de backups/datos del formato anterior sin versión ni AAD.
		for id, clave := range c.claves {
			if id != c.id {
				claves = append(claves, clave)
			}
		}
	}
	crudo, err := base64.StdEncoding.DecodeString(guardado)
	if err != nil {
		return "", ErrNoSePudoDescifrar
	}
	n := c.aead.NonceSize()
	if len(crudo) < n {
		return "", ErrNoSePudoDescifrar
	}
	for _, clave := range claves {
		claro, err := clave.Open(nil, crudo[:n], crudo[n:], aad)
		if err == nil {
			return string(claro), nil
		}
	}
	return "", ErrNoSePudoDescifrar
}

func (c *Cifrador) Vigente(guardado string, contextual bool) bool {
	if !c.Disponible() {
		return false
	}
	version := "gcm1:"
	if contextual {
		version = "gcm2:"
	}
	return strings.HasPrefix(guardado, version+c.id+":")
}
