import { createHash } from "node:crypto"
import { mkdir, open, readFile, writeFile } from "node:fs/promises"
import { join, resolve, sep } from "node:path"
import { tmpdir } from "node:os"

// Las claves privadas del autenticador virtual son sólo datos efímeros de
// prueba. Nunca se instala una llave automáticamente en una cuenta real.
export function carpetaMFAAislada(origen) {
  const carpeta = process.env.E2E_MFA_CARPETA
  if (
    process.env.E2E_MFA_AISLADA !== "1" ||
    !["localhost", "127.0.0.1", "[::1]"].includes(new URL(origen).hostname) ||
    !carpeta ||
    !resolve(carpeta).startsWith(resolve(tmpdir()) + sep)
  ) {
    throw new Error(
      "MFA virtual requiere un entorno E2E aislado, loopback y un directorio temporal explícito."
    )
  }
  return carpeta
}

export function tokenAdminAislado() {
  carpetaMFAAislada(process.env.E2E_BASE_URL)
  const token = process.env.E2E_ADMIN_TOKEN
  if (!token?.startsWith("s1."))
    throw new Error(
      "El entorno aislado debe preparar la sesión administrativa mediante passkey antes de sembrar los escenarios."
    )
  return token
}

export async function completarMFAAislada(page) {
  const perfil = await page.request.get("/api/mi-perfil")
  if (!perfil.ok())
    throw new Error(`No se pudo consultar el perfil de prueba: ${perfil.status()}`)
  const usuario = await perfil.json()
  if (!usuario.mfa?.requerida || usuario.mfa.verificada) return []
  const carpeta = carpetaMFAAislada(page.url())
  await mkdir(carpeta, { recursive: true, mode: 0o700 })
  const id = createHash("sha256")
    .update(new URL(page.url()).origin + usuario.id)
    .digest("hex")
  const archivo = join(carpeta, id + ".json")
  // Serializa inscripción y contadores entre workers/contextos del navegador.
  const bloqueo = archivo + ".lock"
  let cerrojo
  const limite = Date.now() + 25_000
  while (!cerrojo) {
    try {
      cerrojo = await open(bloqueo, "wx", 0o600)
    } catch (error) {
      if (error.code !== "EEXIST" || Date.now() > limite) throw error
      await new Promise((r) => setTimeout(r, 100))
    }
  }
  const cdp = await page.context().newCDPSession(page)
  try {
    await cdp.send("WebAuthn.enable")
    const { authenticatorId } = await cdp.send("WebAuthn.addVirtualAuthenticator", {
      options: {
        protocol: "ctap2",
        transport: "internal",
        hasResidentKey: true,
        hasUserVerification: true,
        isUserVerified: true,
        automaticPresenceSimulation: true,
      },
    })
    let credenciales = []
    try {
      credenciales = JSON.parse(await readFile(archivo, "utf8"))
    } catch (error) {
      if (error.code !== "ENOENT") throw error
    }
    for (const credential of credenciales)
      await cdp.send("WebAuthn.addCredential", { authenticatorId, credential })
    await page.waitForURL(/\/verificar-identidad/)
    const registrar = !usuario.mfa.configurada || usuario.mfa.recuperacion
    if (!registrar && !credenciales.length)
      throw new Error(
        "La cuenta ya tiene MFA y no pertenece al autenticador efímero de esta prueba."
      )
    const fin = page.waitForResponse(
      (r) =>
        new URL(r.url()).pathname ===
        `/api/auth/mfa/${registrar ? "registro" : "verificacion"}/fin`
    )
    await page
      .getByRole("button", {
        name: registrar
          ? "Registrar llave de acceso"
          : "Verificar con mi llave de acceso",
        exact: true,
      })
      .click()
    const respuesta = await fin
    if (!respuesta.ok()) throw new Error(`MFA de prueba rechazado: ${respuesta.status()}`)
    const codigos = (await respuesta.json()).codigosRecuperacion ?? []
    const actualizadas = await cdp.send("WebAuthn.getCredentials", { authenticatorId })
    await writeFile(archivo, JSON.stringify(actualizadas.credentials), { mode: 0o600 })
    if (codigos.length) {
      await page.getByLabel("Guardé mis códigos en un lugar seguro").check()
      await page.getByRole("button", { name: "Continuar", exact: true }).click()
    }
    await page.waitForURL((url) => url.pathname !== "/verificar-identidad")
    return codigos
  } finally {
    await cdp.send("WebAuthn.disable").catch(() => {})
    await cdp.detach()
    await cerrojo.close()
    const { unlink } = await import("node:fs/promises")
    await unlink(bloqueo)
  }
}
