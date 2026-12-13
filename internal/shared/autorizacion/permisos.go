// Package autorizacion define permisos por tarea sin depender del transporte,
// de la base de datos ni de un proveedor de identidad.
package autorizacion

type Permiso string

const MateriasSolicitar Permiso = "materias.solicitar"
const MateriasDeDocenteLeer Permiso = "materias.docente.leer"
const InventarioEstadoLeer Permiso = "inventario.estado.leer"

const (
	PerfilEditar                  Permiso = "perfil.editar"
	AcademicoLeer                 Permiso = "academico.leer"
	AcademicoGestionar            Permiso = "academico.gestionar"
	InventarioLeer                Permiso = "inventario.leer"
	InventarioGestionar           Permiso = "inventario.gestionar"
	IncidenciasCrear              Permiso = "incidencias.crear"
	ReservasPropiasGestionar      Permiso = "reservas.propias.gestionar"
	ReservasTodasLeer             Permiso = "reservas.todas.leer"
	ReservasTodasGestionar        Permiso = "reservas.todas.gestionar"
	PrestamosLeer                 Permiso = "prestamos.leer"
	EquiposEntregar               Permiso = "equipos.entregar"
	EquiposRecibir                Permiso = "equipos.recibir"
	UsuariosLeer                  Permiso = "usuarios.leer"
	UsuariosAprobar               Permiso = "usuarios.aprobar"
	UsuariosDeshabilitar          Permiso = "usuarios.deshabilitar"
	UsuariosResetearPassword      Permiso = "usuarios.password.resetear"
	UsuariosEliminar              Permiso = "usuarios.eliminar"
	RolesAsignar                  Permiso = "roles.asignar"
	CredencialesPublicasRevelar   Permiso = "credenciales.publicas.revelar"
	CredencialesReservadasRevelar Permiso = "credenciales.reservadas.revelar"
	CredencialesGestionar         Permiso = "credenciales.gestionar"
	LicenciasGestionar            Permiso = "licencias.gestionar"
	AuditoriaLeer                 Permiso = "auditoria.leer"
	ReportesLeer                  Permiso = "reportes.leer"
	DatosExportar                 Permiso = "datos.exportar"
	SoporteGestionar              Permiso = "soporte.gestionar"
	GuardiaPropiaGestionar        Permiso = "guardia.propia.gestionar"
	JornadaGestionar              Permiso = "jornada.gestionar"
	ConfiguracionGestionar        Permiso = "configuracion.gestionar"
)

// El catálogo es cerrado: ADMIN tampoco recibe permisos desconocidos por
// medio de un comodín. Cada capacidad nueva requiere una decisión explícita.
var catalogo = [...]Permiso{
	PerfilEditar, AcademicoLeer, AcademicoGestionar, MateriasSolicitar, MateriasDeDocenteLeer, InventarioLeer, InventarioEstadoLeer, InventarioGestionar,
	IncidenciasCrear, ReservasPropiasGestionar, ReservasTodasLeer, ReservasTodasGestionar,
	PrestamosLeer, EquiposEntregar, EquiposRecibir, UsuariosLeer, UsuariosAprobar,
	UsuariosDeshabilitar, UsuariosResetearPassword, UsuariosEliminar, RolesAsignar,
	CredencialesPublicasRevelar, CredencialesReservadasRevelar, CredencialesGestionar,
	LicenciasGestionar, AuditoriaLeer, ReportesLeer, DatosExportar, SoporteGestionar,
	GuardiaPropiaGestionar, JornadaGestionar, ConfiguracionGestionar,
}

// Permite evalúa el rol vigente que comprobó el servidor. Nunca se reciben
// permisos declarados por el navegador como fuente de autorización.
func Permite(rol string, permiso Permiso) bool {
	conocido := false
	for _, p := range catalogo {
		if p == permiso {
			conocido = true
			break
		}
	}
	if !conocido {
		return false
	}
	switch rol {
	case "ADMIN":
		return true
	case "DOCENTE":
		switch permiso {
		case PerfilEditar, AcademicoLeer, InventarioLeer, IncidenciasCrear, MateriasSolicitar,
			ReservasPropiasGestionar, CredencialesPublicasRevelar:
			return true
		}
	case "OPERADOR":
		switch permiso {
		case PerfilEditar, AcademicoLeer, InventarioLeer, InventarioEstadoLeer, MateriasDeDocenteLeer, IncidenciasCrear,
			ReservasTodasLeer, PrestamosLeer, EquiposEntregar, EquiposRecibir, GuardiaPropiaGestionar:
			return true
		}
	case "AUDITOR":
		switch permiso {
		case PerfilEditar, AcademicoLeer, InventarioLeer, InventarioEstadoLeer, ReservasTodasLeer,
			PrestamosLeer, AuditoriaLeer, ReportesLeer:
			return true
		}
	}
	return false
}

// PermisosDe devuelve una copia para informar al cliente qué acciones puede
// mostrar; cada petición vuelve a comprobar su permiso en el servidor.
func PermisosDe(rol string) []Permiso {
	resultado := make([]Permiso, 0, len(catalogo))
	for _, p := range catalogo {
		if Permite(rol, p) {
			resultado = append(resultado, p)
		}
	}
	return resultado
}

// RequiereMFA identifica perfiles con acceso a datos o tareas privilegiadas.
func RequiereMFA(rol string) bool {
	return rol == "ADMIN" || rol == "OPERADOR" || rol == "AUDITOR"
}

func RolConocido(rol string) bool {
	return rol == "ADMIN" || rol == "DOCENTE" || rol == "OPERADOR" || rol == "AUDITOR"
}
