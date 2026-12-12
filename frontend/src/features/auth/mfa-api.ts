import type { EstadoMFA } from "@/features/auth/types"
import { apiFetch } from "@/lib/api-client"
import { setToken } from "@/lib/token-store"

type DescriptorJSON = Omit<PublicKeyCredentialDescriptor, "id"> & { id: string }
type CreacionJSON = Omit<
  PublicKeyCredentialCreationOptions,
  "challenge" | "user" | "excludeCredentials"
> & {
  challenge: string
  user: Omit<PublicKeyCredentialUserEntity, "id"> & { id: string }
  excludeCredentials?: DescriptorJSON[]
}
type SolicitudJSON = Omit<
  PublicKeyCredentialRequestOptions,
  "challenge" | "allowCredentials"
> & {
  challenge: string
  allowCredentials?: DescriptorJSON[]
}
type Desafio<T> = { id: string; opciones: { publicKey: T } }
type ResultadoMFA = { token: string; codigosRecuperacion?: string[] }

function decodificar(valor: string): ArrayBuffer {
  return Uint8Array.from(atob(valor.replace(/-/g, "+").replace(/_/g, "/")), (c) =>
    c.charCodeAt(0)
  ).buffer
}

function codificar(valor: ArrayBuffer): string {
  return btoa(Array.from(new Uint8Array(valor), (b) => String.fromCharCode(b)).join(""))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/g, "")
}

function serializar(credencial: PublicKeyCredential): unknown {
  const base = {
    id: credencial.id,
    rawId: codificar(credencial.rawId),
    type: credencial.type,
    clientExtensionResults: credencial.getClientExtensionResults(),
  }
  const respuesta = credencial.response
  if ("attestationObject" in respuesta) {
    const registro = respuesta as AuthenticatorAttestationResponse
    return {
      ...base,
      response: {
        clientDataJSON: codificar(registro.clientDataJSON),
        attestationObject: codificar(registro.attestationObject),
        transports: registro.getTransports?.() ?? [],
      },
    }
  }
  const afirmacion = respuesta as AuthenticatorAssertionResponse
  return {
    ...base,
    response: {
      clientDataJSON: codificar(afirmacion.clientDataJSON),
      authenticatorData: codificar(afirmacion.authenticatorData),
      signature: codificar(afirmacion.signature),
      userHandle: afirmacion.userHandle ? codificar(afirmacion.userHandle) : null,
    },
  }
}

function comprobarSoporte() {
  if (
    !window.isSecureContext ||
    !navigator.credentials?.create ||
    !navigator.credentials?.get
  ) {
    throw new Error(
      "Abrí SGRC en un navegador compatible y una conexión segura para usar tu llave de acceso."
    )
  }
}

function guardarSesion(resultado: ResultadoMFA): string[] {
  // En el navegador sólo se guarda la protección CSRF; una credencial
  // bearer recibida por error nunca se copia a localStorage.
  if (!resultado.token.startsWith("csrf."))
    throw new Error("No se pudo actualizar la sesión.")
  setToken(resultado.token)
  return resultado.codigosRecuperacion ?? []
}

export function estadoMFA() {
  return apiFetch<EstadoMFA>("/api/auth/mfa/", { cache: "no-store" })
}

export async function registrarPasskey(nombre: string): Promise<string[]> {
  comprobarSoporte()
  const desafio = await apiFetch<Desafio<CreacionJSON>>("/api/auth/mfa/registro/inicio", {
    method: "POST",
    body: {},
    cache: "no-store",
  })
  const opciones = desafio.opciones.publicKey
  const credencial = await navigator.credentials.create({
    publicKey: {
      ...opciones,
      challenge: decodificar(opciones.challenge),
      user: { ...opciones.user, id: decodificar(opciones.user.id) },
      excludeCredentials: opciones.excludeCredentials?.map((c) => ({
        ...c,
        id: decodificar(c.id),
      })),
    },
  })
  if (!credencial || credencial.type !== "public-key")
    throw new Error("No se completó el registro de la llave.")
  const resultado = await apiFetch<ResultadoMFA>("/api/auth/mfa/registro/fin", {
    method: "POST",
    body: {
      desafioId: desafio.id,
      nombre,
      credencial: serializar(credencial as PublicKeyCredential),
    },
    cache: "no-store",
  })
  return guardarSesion(resultado)
}

export async function verificarPasskey(): Promise<void> {
  comprobarSoporte()
  const desafio = await apiFetch<Desafio<SolicitudJSON>>(
    "/api/auth/mfa/verificacion/inicio",
    { method: "POST", body: {}, cache: "no-store" }
  )
  const opciones = desafio.opciones.publicKey
  const credencial = await navigator.credentials.get({
    publicKey: {
      ...opciones,
      challenge: decodificar(opciones.challenge),
      allowCredentials: opciones.allowCredentials?.map((c) => ({
        ...c,
        id: decodificar(c.id),
      })),
    },
  })
  if (!credencial || credencial.type !== "public-key")
    throw new Error("No se completó la verificación de identidad.")
  const resultado = await apiFetch<ResultadoMFA>("/api/auth/mfa/verificacion/fin", {
    method: "POST",
    body: {
      desafioId: desafio.id,
      credencial: serializar(credencial as PublicKeyCredential),
    },
    cache: "no-store",
  })
  guardarSesion(resultado)
}

export async function recuperarMFA(codigo: string) {
  const resultado = await apiFetch<ResultadoMFA>("/api/auth/mfa/recuperacion", {
    method: "POST",
    body: { codigo },
    cache: "no-store",
  })
  guardarSesion(resultado)
}

export function eliminarPasskey(id: string) {
  return apiFetch<void>(`/api/auth/mfa/credenciales/${encodeURIComponent(id)}`, {
    method: "DELETE",
    cache: "no-store",
  })
}

export function renovarCodigosMFA() {
  return apiFetch<{ codigosRecuperacion: string[] }>("/api/auth/mfa/codigos/renovar", {
    method: "POST",
    body: {},
    cache: "no-store",
  })
}

export function mensajeErrorPasskey(error: unknown): string {
  if (error instanceof DOMException && error.name === "NotAllowedError") {
    return "No se completó la verificación. Podés volver a intentarlo con tu celular o llave de seguridad."
  }
  return error instanceof Error ? error.message : "No se pudo verificar tu identidad."
}
