package main

import (
	"context"
	"log"
	"time"

	"github.com/agustin-y2k/sgrc/internal/shared/audit"
)

// La misma ruta de evidencia transporta el control periódico. El receptor
// externo puede detectar ausencia aunque el proceso o su host dejen de existir.
func iniciarControlDeAuditoria(ctx context.Context, registro audit.RegistroSeguridad, omitidos func() int64) error {
	var ultimoConfirmado int64
	publicar := func() error {
		actual := omitidos()
		ctx, cancelar := context.WithTimeout(ctx, 5*time.Second)
		defer cancelar()
		err := registro.RegistrarSeguridad(ctx, audit.EventoSeguridad{
			Accion: audit.ControlAuditoria, Resultado: audit.Exito, Codigo: "sistema", Omitidos: actual - ultimoConfirmado})
		if err == nil {
			ultimoConfirmado = actual
		}
		return err
	}
	if err := publicar(); err != nil {
		return err
	}
	go func() {
		reloj := time.NewTicker(time.Minute)
		defer reloj.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-reloj.C:
				if err := publicar(); err != nil {
					log.Print("seguridad: no se pudo persistir el control periódico de auditoría")
				}
			}
		}
	}()
	return nil
}
