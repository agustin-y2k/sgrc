package autorizacion

import "testing"

func TestDeniegaRolesYPermisosDesconocidos(t *testing.T) {
	for _, rol := range []string{"", "admin", "SUPERADMIN", "*"} {
		if Permite(rol, RolesAsignar) || len(PermisosDe(rol)) != 0 {
			t.Errorf("el rol desconocido %q obtuvo acceso", rol)
		}
	}
	for _, permiso := range []Permiso{"", "*", "roles.asignar.todos"} {
		if Permite("ADMIN", permiso) {
			t.Errorf("ADMIN obtuvo el permiso desconocido %q", permiso)
		}
	}
}

func TestDocenteNoObtieneCapacidadesAdministrativas(t *testing.T) {
	for _, permiso := range []Permiso{
		RolesAsignar, UsuariosAprobar, UsuariosResetearPassword, UsuariosEliminar,
		EquiposEntregar, EquiposRecibir, CredencialesReservadasRevelar,
		AuditoriaLeer, DatosExportar, ConfiguracionGestionar,
	} {
		if Permite("DOCENTE", permiso) {
			t.Errorf("DOCENTE obtuvo %q", permiso)
		}
	}
	if !Permite("DOCENTE", ReservasPropiasGestionar) || !Permite("DOCENTE", InventarioLeer) {
		t.Fatal("el docente perdió sus funciones propias")
	}
}

func TestListaDePermisosNoPermiteModificarLaPolitica(t *testing.T) {
	permisos := PermisosDe("DOCENTE")
	if len(permisos) == 0 {
		t.Fatal("faltan permisos del docente")
	}
	permisos[0] = RolesAsignar
	if Permite("DOCENTE", RolesAsignar) || PermisosDe("DOCENTE")[0] == RolesAsignar {
		t.Fatal("modificar una respuesta alteró la política del servidor")
	}
}

func TestOperadorEntregaSinAdministrarIdentidadesNiSecretos(t *testing.T) {
	if !Permite("OPERADOR", EquiposEntregar) || !Permite("OPERADOR", EquiposRecibir) {
		t.Fatal("faltan funciones de mostrador")
	}
	for _, permiso := range []Permiso{RolesAsignar, UsuariosAprobar, UsuariosResetearPassword,
		CredencialesPublicasRevelar, CredencialesReservadasRevelar, CredencialesGestionar,
		AuditoriaLeer, DatosExportar, InventarioGestionar, ReservasTodasGestionar} {
		if Permite("OPERADOR", permiso) {
			t.Errorf("OPERADOR obtuvo %q", permiso)
		}
	}
}

func TestAuditorConsultaSinEscriturasNiRevelacionDeSecretos(t *testing.T) {
	if !Permite("AUDITOR", AuditoriaLeer) || !Permite("AUDITOR", ReportesLeer) {
		t.Fatal("faltan funciones de auditoría")
	}
	for _, permiso := range []Permiso{RolesAsignar, EquiposEntregar, EquiposRecibir,
		UsuariosAprobar, UsuariosEliminar, AcademicoGestionar, InventarioGestionar,
		CredencialesPublicasRevelar, CredencialesReservadasRevelar, DatosExportar,
		ReservasPropiasGestionar, ReservasTodasGestionar, IncidenciasCrear} {
		if Permite("AUDITOR", permiso) {
			t.Errorf("AUDITOR obtuvo %q", permiso)
		}
	}
}
