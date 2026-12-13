// Package trazabilidad transporta identificadores públicos de correlación.
// Nunca contiene credenciales de sesión, cuerpos HTTP ni secretos de factores.
package trazabilidad

import "context"

type Datos struct {
	SolicitudID string
	SesionID    string
	OrigenRef   string
	SujetoRef   string
}

type clave struct{}

func Con(ctx context.Context, datos Datos) context.Context {
	return context.WithValue(ctx, clave{}, datos)
}

func De(ctx context.Context) Datos {
	datos, _ := ctx.Value(clave{}).(Datos)
	return datos
}

func ConSesion(ctx context.Context, id string) context.Context {
	datos := De(ctx)
	datos.SesionID = id
	return Con(ctx, datos)
}
