package application

import (
	"context"
	"errors"
	"testing"

	"github.com/agustin-y2k/sgrc/internal/auth/domain"
)

func repositorioPerfilesDeTest() *fakeRepo {
	return &fakeRepo{usuarios: map[string]*domain.Usuario{
		"actor":   {ID: "actor", Rol: domain.RolAdmin, Estado: domain.EstadoAprobada},
		"destino": {ID: "destino", Rol: domain.RolDocente, Estado: domain.EstadoAprobada},
	}}
}

func TestAsignarPerfil_RevocaVersionYCambiaSoloUnPerfilAprobado(t *testing.T) {
	for _, perfil := range []domain.Rol{domain.RolAdmin, domain.RolOperador, domain.RolAuditor} {
		t.Run(string(perfil), func(t *testing.T) {
			repo := repositorioPerfilesDeTest()
			if err := nuevoServicioDeTest(repo).AsignarPerfil(context.Background(), "destino", "actor", perfil); err != nil {
				t.Fatal(err)
			}
			u := repo.usuarios["destino"]
			if u.Rol != perfil || u.VersionSesion != 1 || u.Estado != domain.EstadoAprobada {
				t.Fatalf("cambio incorrecto: %+v", u)
			}
		})
	}
}

func TestAsignarPerfil_DeniegaActoresNoAdministrativos(t *testing.T) {
	for _, rol := range []domain.Rol{domain.RolDocente, domain.RolOperador, domain.RolAuditor} {
		t.Run(string(rol), func(t *testing.T) {
			repo := repositorioPerfilesDeTest()
			repo.usuarios["actor"].Rol = rol
			err := nuevoServicioDeTest(repo).AsignarPerfil(context.Background(), "destino", "actor", domain.RolAdmin)
			if !errors.Is(err, ErrAsignacionRolNoAutorizada) {
				t.Fatalf("el actor obtuvo asignación de permisos: %v", err)
			}
			if repo.usuarios["destino"].Rol != domain.RolDocente {
				t.Fatal("se modificó el destino")
			}
		})
	}
}

func TestAsignarPerfil_NoPermiteAutoCambioNiAprobarPorElCambioDeRol(t *testing.T) {
	repo := repositorioPerfilesDeTest()
	svc := nuevoServicioDeTest(repo)
	if err := svc.AsignarPerfil(context.Background(), "actor", "actor", domain.RolDocente); !errors.Is(err, ErrAutoDegradacion) {
		t.Fatalf("autocambio permitido: %v", err)
	}
	repo.usuarios["destino"].Estado = domain.EstadoPendiente
	if err := svc.AsignarPerfil(context.Background(), "destino", "actor", domain.RolOperador); !errors.Is(err, domain.ErrPromocionInvalida) {
		t.Fatalf("se aprobó mediante el perfil: %v", err)
	}
	if repo.usuarios["destino"].Estado != domain.EstadoPendiente || repo.usuarios["destino"].Rol != domain.RolDocente {
		t.Fatal("se modificó una cuenta pendiente")
	}
}

func TestAsignarPerfil_ElMismoPerfilNoRevocaSesiones(t *testing.T) {
	repo := repositorioPerfilesDeTest()
	if err := nuevoServicioDeTest(repo).AsignarPerfil(context.Background(), "destino", "actor", domain.RolDocente); err != nil {
		t.Fatal(err)
	}
	if repo.usuarios["destino"].VersionSesion != 0 {
		t.Fatal("un cambio vacío revocó sesiones")
	}
}
