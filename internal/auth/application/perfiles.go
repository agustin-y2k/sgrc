package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/agustin-y2k/sgrc/internal/auth/domain"
	"github.com/agustin-y2k/sgrc/internal/shared/eventbus"
)

var ErrAsignacionRolNoAutorizada = errors.New("no tenés permiso para asignar perfiles")

// AsignarPerfil cambia sólo el perfil operativo, conserva los datos históricos
// y revoca las sesiones anteriores mediante la versión de sesión del repositorio.
func (s *Service) AsignarPerfil(ctx context.Context, usuarioID, actorID string, nuevo domain.Rol) error {
	if _, err := domain.ParseRol(string(nuevo)); err != nil {
		return err
	}
	if usuarioID == actorID {
		return ErrAutoDegradacion
	}
	return eventbus.EnOperacion(ctx, s.bus, func(ctx context.Context) error {
		return s.repo.EnTransaccion(ctx, func(repo Repo) error {
			// El adaptador bloquea los administradores contados en orden estable.
			// Se verifica al actor después de tomar esos bloqueos, antes del cambio.
			admins, err := repo.ContarAdminsAprobados(ctx)
			if err != nil {
				return err
			}
			actor, err := repo.BuscarPorID(ctx, actorID)
			if err != nil {
				return err
			}
			if !actor.EsAdmin() || !actor.EstaAprobado() {
				return ErrAsignacionRolNoAutorizada
			}
			u, err := repo.BuscarPorID(ctx, usuarioID)
			if err != nil {
				return err
			}
			if !u.EstaAprobado() {
				return fmt.Errorf("%w: primero hay que aprobar la cuenta", domain.ErrPromocionInvalida)
			}
			if u.Rol == nuevo {
				return nil
			}
			if u.EsAdmin() && admins <= 1 {
				return ErrUltimoAdmin
			}
			_, err = repo.CambiarRol(ctx, u, nuevo)
			return err
		})
	})
}
