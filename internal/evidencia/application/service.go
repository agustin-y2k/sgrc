package application

import (
	"context"
	"errors"
	"time"
)

type Servicio struct {
	repo     Repositorio
	receptor Receptor
	politica Politica
	ahora    func() time.Time
}

func NuevoServicio(repo Repositorio, receptor Receptor, politica Politica, ahora func() time.Time) (*Servicio, error) {
	if repo == nil || ahora == nil {
		return nil, errors.New("la auditoría requiere repositorio y reloj")
	}
	if err := politica.Validar(); err != nil {
		return nil, err
	}
	return &Servicio{repo: repo, receptor: receptor, politica: politica, ahora: ahora}, nil
}

func espera(intentos int) time.Duration {
	if intentos < 0 {
		intentos = 0
	}
	if intentos > 10 {
		intentos = 10
	}
	return time.Duration(1<<intentos) * time.Second
}

// EntregarLote nunca mantiene un bloqueo de base mientras espera al receptor.
// Cada ID se confirma por separado: admite reenvíos y commits fuera de orden.
func (s *Servicio) EntregarLote(ctx context.Context, tipo Tipo, maximo int) (int, error) {
	if s.receptor == nil {
		return 0, errors.New("no hay receptor externo configurado")
	}
	if maximo < 1 || maximo > 100 {
		return 0, errors.New("lote de entrega inválido")
	}
	confirmados := 0
	var fallos []error
	for i := 0; i < maximo; i++ {
		if ctx.Err() != nil {
			return confirmados, errors.Join(append(fallos, ctx.Err())...)
		}
		// Se toma una lease inmediatamente antes de usarla. Un lote lento no
		// puede vencer las leases de filas que todavía esperan su turno.
		filas, err := s.repo.Reclamar(ctx, tipo, 1, 90*time.Second)
		if err != nil {
			return confirmados, errors.Join(append(fallos, err)...)
		}
		if len(filas) == 0 {
			break
		}
		fila := filas[0]
		var fallo error
		if tipo == Evidencia {
			if err := s.evaluar(ctx, fila); err != nil {
				var especifico *FalloEntrega
				if errors.As(err, &especifico) {
					fallo = err
				} else {
					fallo = &FalloEntrega{Codigo: "persistencia"}
				}
			}
		}
		if fallo == nil {
			fallo = s.receptor.Entregar(ctx, tipo, fila)
		}
		if fallo == nil {
			if err := s.repo.Confirmar(ctx, tipo, fila.ID, fila.LeaseID); err != nil {
				fallos = append(fallos, err)
			} else {
				confirmados++
			}
			continue
		}
		codigo := "transporte"
		var entregaErr *FalloEntrega
		if errors.As(fallo, &entregaErr) {
			codigo = entregaErr.Codigo
		}
		if err := s.repo.Reintentar(ctx, tipo, fila.ID, fila.LeaseID, codigo, espera(fila.Intentos)); err != nil {
			fallos = append(fallos, err)
		}
		fallos = append(fallos, &FalloEntrega{Codigo: codigo})
	}

	return confirmados, errors.Join(fallos...)
}

// ProcesarAlertas funciona sin receptor externo. La marca sólo avanza después
// de persistir todos los avisos; los reintentos concurrentes son idempotentes.
func (s *Servicio) ProcesarAlertas(ctx context.Context, maximo int) error {
	filas, err := s.repo.PorEvaluar(ctx, maximo)
	if err != nil {
		return err
	}
	var fallos []error
	for _, e := range filas {
		if err := s.evaluar(ctx, e); err != nil {
			fallos = append(fallos, err)
			continue
		}
		if err := s.repo.MarcarEvaluada(ctx, e.ID); err != nil {
			fallos = append(fallos, err)
		}
	}
	return errors.Join(fallos...)
}
