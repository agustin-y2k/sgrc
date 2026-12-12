package application

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrMFAInvalida                  = errors.New("no se pudo verificar la identidad; volvé a intentar")
	ErrMFADesafioVencido            = errors.New("la verificación venció o ya fue utilizada; volvé a intentar")
	ErrMFARecienteNecesaria         = errors.New("volvé a verificar tu identidad antes de modificar tus llaves de acceso")
	ErrMFAPrimariaRecienteNecesaria = errors.New("volvé a iniciar sesión antes de configurar o recuperar el segundo factor")
	ErrMFAUltimaCredencial          = errors.New("agregá otra llave de acceso antes de eliminar la última")
	ErrMFALimiteCredenciales        = errors.New("se alcanzó el máximo de diez llaves de acceso")
)

type ReferenciaSesion struct {
	UsuarioID string
	SesionID  string
}

type CredencialMFA struct {
	ID        string     `json:"id"`
	Nombre    string     `json:"nombre"`
	CreadaEn  time.Time  `json:"creadaEn"`
	UltimoUso *time.Time `json:"ultimoUso,omitempty"`
}

type EstadoMFA struct {
	Requerida    bool            `json:"requerida"`
	Configurada  bool            `json:"configurada"`
	Verificada   bool            `json:"verificada"`
	Reciente     bool            `json:"reciente"`
	Recuperacion bool            `json:"recuperacion"`
	Credenciales []CredencialMFA `json:"credenciales"`
}

type DesafioMFA struct {
	ID       string          `json:"id"`
	Opciones json.RawMessage `json:"opciones"`
}

type ResultadoMFA struct {
	Sesion              SesionEmitida
	CodigosRecuperacion []string
}

// GestorMFA no expone SQL, cookies ni tipos de una biblioteca criptográfica.
// La referencia siempre proviene de la sesión autenticada del servidor.
type GestorMFA interface {
	Estado(context.Context, ReferenciaSesion) (EstadoMFA, error)
	IniciarRegistro(context.Context, ReferenciaSesion) (DesafioMFA, error)
	CompletarRegistro(context.Context, ReferenciaSesion, string, string, json.RawMessage) (ResultadoMFA, error)
	IniciarVerificacion(context.Context, ReferenciaSesion) (DesafioMFA, error)
	CompletarVerificacion(context.Context, ReferenciaSesion, string, json.RawMessage) (ResultadoMFA, error)
	Recuperar(context.Context, ReferenciaSesion, string) (ResultadoMFA, error)
	EliminarCredencial(context.Context, ReferenciaSesion, string) error
	RenovarCodigos(context.Context, ReferenciaSesion) ([]string, error)
}
