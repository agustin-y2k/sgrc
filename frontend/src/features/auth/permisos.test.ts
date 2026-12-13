import { tienePermiso } from "@/features/auth/permisos"
import type { Usuario } from "@/features/auth/types"

const usuario: Usuario = {
  id: "u1",
  nombre: "Ada",
  apellido: "Lovelace",
  email: "ada@example.test",
  rol: "OPERADOR",
  estado: "APROBADA",
  fechaRegistro: "2026-01-01",
  fechaAprobacion: null,
  debeCambiarPassword: false,
}

it("los perfiles limitados necesitan permisos explícitos del servidor", () => {
  expect(tienePermiso(usuario, "equipos.entregar")).toBe(false)
  expect(tienePermiso({ ...usuario, rol: "AUDITOR" }, "auditoria.leer")).toBe(false)
  expect(
    tienePermiso({ ...usuario, permisos: ["equipos.entregar"] }, "equipos.entregar")
  ).toBe(true)
  expect(
    tienePermiso({ ...usuario, permisos: ["equipos.entregar"] }, "roles.asignar")
  ).toBe(false)
})

it("una lista vacía del servidor no cae en los permisos heredados del rol", () => {
  expect(tienePermiso({ ...usuario, rol: "ADMIN", permisos: [] }, "roles.asignar")).toBe(
    false
  )
  expect(tienePermiso(null, "roles.asignar")).toBe(false)
})
