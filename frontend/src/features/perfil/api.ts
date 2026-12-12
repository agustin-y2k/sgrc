import type {
  ActualizarMisDatosRequest,
  ActualizarMisDatosResponse,
} from "@/features/auth/types"
import type { PedidoDeMateria, RespuestaLista } from "@/features/perfil/types"
import { apiFetch, exigirRespuestaExitosa } from "@/lib/api-client"
import { getToken } from "@/lib/token-store"

// ── Mis datos ─────────────────────────────────────────────────────────

/** Cambia el nombre sin renovar el plazo absoluto de la sesión. */
export function actualizarMisDatos(req: ActualizarMisDatosRequest) {
  return apiFetch<ActualizarMisDatosResponse>("/api/mi-perfil", {
    method: "PATCH",
    body: req,
  })
}

// ── Foto de perfil ────────────────────────────────────────────────────

/** Descarga la foto con la cookie de sesión y conserva el tratamiento de 401. */
export async function descargarFoto(usuarioId: string): Promise<Blob | null> {
  const token = getToken()
  const respuesta = await fetch(
    `${import.meta.env.VITE_API_URL ?? ""}/api/auth/usuarios/${usuarioId}/foto`,
    {
      credentials: "include",
      headers: {
        "X-SGRC-Client": "browser",
        ...(token ? { "X-CSRF-Token": token } : {}),
      },
    }
  )
  // 404 es "esa persona no subió foto", que es el caso más común y una
  // RESPUESTA, no una falla. Devolverlo como null y no como excepción es lo
  // que hace que se pueda cachear: react-query no aplica `staleTime` a una
  // consulta que falló y la reintenta en cada montaje, así que mientras esto
  // lanzaba había un 404 por cada navegación, para siempre.
  if (respuesta.status === 404) {
    // Consumir el cuerpo cierra la descarga también cuando se muestran iniciales.
    await respuesta.arrayBuffer()
    return null
  }
  await exigirRespuestaExitosa(respuesta, token)
  return await respuesta.blob()
}

/** Sube la foto propia. */
export async function subirMiFoto(archivo: Blob) {
  const cuerpo = new FormData()
  cuerpo.append("foto", archivo, "perfil.webp")

  const token = getToken()
  const respuesta = await fetch(`${import.meta.env.VITE_API_URL ?? ""}/api/mi-foto`, {
    method: "PUT",
    credentials: "include",
    headers: { "X-SGRC-Client": "browser", ...(token ? { "X-CSRF-Token": token } : {}) },
    body: cuerpo,
  })
  await exigirRespuestaExitosa(respuesta, token)
  return (await respuesta.json()) as { tipo: string; actualizadaEn: string }
}

export function eliminarMiFoto() {
  return apiFetch<void>("/api/mi-foto", { method: "DELETE" })
}

// ── Pedidos para dictar una materia ───────────────────────────────────

/** Elegida de la lista. */
export function pedirMateriaExistente(materiaId: string, motivo: string) {
  return apiFetch<PedidoDeMateria>("/api/pedidos-de-materia", {
    method: "POST",
    body: { materiaId, motivo },
  })
}

/** Escrita a mano porque todavía no existe (igual que en el registro). */
export function pedirMateriaNueva(
  materiaSolicitada: string,
  cursoSolicitado: string,
  motivo: string
) {
  return apiFetch<PedidoDeMateria>("/api/pedidos-de-materia", {
    method: "POST",
    body: { materiaSolicitada, cursoSolicitado, motivo },
  })
}

export function misPedidos() {
  return apiFetch<RespuestaLista<PedidoDeMateria>>("/api/mis-pedidos-de-materia")
}

// ── Del lado del Admin ────────────────────────────────────────────────

export function listarPedidos(soloPendientes: boolean) {
  const query = soloPendientes ? "?pendientes=true" : ""
  return apiFetch<RespuestaLista<PedidoDeMateria>>(`/api/pedidos-de-materia${query}`)
}

export function resolverPedido(
  id: string,
  datos: { aprobar: boolean; respuesta: string; cursoId?: string; rol?: string }
) {
  return apiFetch<PedidoDeMateria>(`/api/pedidos-de-materia/${id}/resolver`, {
    method: "POST",
    body: datos,
  })
}
