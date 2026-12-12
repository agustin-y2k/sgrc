import type { Usuario } from "@/features/auth/types"

/** Catálogo del contrato de internal/shared/autorizacion. La API decide el acceso. */
export const PERMISOS_CONOCIDOS = [
  "materias.solicitar",
  "materias.docente.leer",
  "inventario.estado.leer",
  "perfil.editar",
  "academico.leer",
  "academico.gestionar",
  "inventario.leer",
  "inventario.gestionar",
  "incidencias.crear",
  "reservas.propias.gestionar",
  "reservas.todas.leer",
  "reservas.todas.gestionar",
  "prestamos.leer",
  "equipos.entregar",
  "equipos.recibir",
  "usuarios.leer",
  "usuarios.aprobar",
  "usuarios.deshabilitar",
  "usuarios.password.resetear",
  "usuarios.eliminar",
  "roles.asignar",
  "credenciales.publicas.revelar",
  "credenciales.reservadas.revelar",
  "credenciales.gestionar",
  "licencias.gestionar",
  "auditoria.leer",
  "reportes.leer",
  "datos.exportar",
  "soporte.gestionar",
  "guardia.propia.gestionar",
  "jornada.gestionar",
  "configuracion.gestionar",
] as const

export type Permiso = (typeof PERMISOS_CONOCIDOS)[number]

export function tienePermiso(
  usuario: Usuario | null | undefined,
  permiso: Permiso
): boolean {
  if (!usuario) return false
  if (usuario.permisos) return usuario.permisos.includes(permiso)
  // Compatibilidad con respuestas anteriores y adaptadores de prueba. Los
  // perfiles limitados siempre necesitan una lista explícita del servidor.
  if (usuario.rol === "ADMIN") return PERMISOS_CONOCIDOS.includes(permiso)
  if (usuario.rol === "DOCENTE") {
    return (
      [
        "perfil.editar",
        "academico.leer",
        "inventario.leer",
        "incidencias.crear",
        "reservas.propias.gestionar",
        "credenciales.publicas.revelar",
        "materias.solicitar",
      ] as Permiso[]
    ).includes(permiso)
  }
  return false
}

export const PERMISOS_RUTA: Record<string, Permiso> = {
  "/admin/aprobacion": "usuarios.aprobar",
  "/admin/usuarios": "usuarios.leer",
  "/admin/academico": "academico.gestionar",
  "/admin/entregas": "equipos.entregar",
  "/admin/inventario": "inventario.gestionar",
  "/admin/licencias": "licencias.gestionar",
  "/admin/reportes": "reportes.leer",
  "/admin/pedidos-de-materia": "academico.gestionar",
  "/admin/jornada": "jornada.gestionar",
  "/admin/configuracion": "configuracion.gestionar",
  "/admin/auditoria": "auditoria.leer",
  "/admin/bloquear-equipos": "reservas.todas.gestionar",
}
