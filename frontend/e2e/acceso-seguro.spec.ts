import { expect, test, type Page } from "@playwright/test"
import { login } from "./helpers"
import { completarMFAAislada } from "./mfa-aislada.mjs"

test.describe("perfiles y passkeys contra el backend real", () => {
  test.skip(
    process.env.E2E_ACCESO_SEGURO_AISLADO !== "1",
    "Requiere base efímera de regresión"
  )
  test.setTimeout(90_000)

  async function api(page: Page, method: string, ruta: string, data?: unknown) {
    const csrf = await page.evaluate(() => localStorage.getItem("sgrc_csrf"))
    return page.request.fetch(ruta, {
      method,
      data,
      headers: { Origin: new URL(page.url()).origin, "X-CSRF-Token": csrf ?? "" },
    })
  }

  test("la contraseña no habilita administración y la passkey invalida la credencial anterior", async ({
    page,
    playwright,
    baseURL,
  }) => {
    await page.goto("/login")
    await page.getByLabel(/email/i).fill(process.env.E2E_ADMIN_EMAIL!)
    await page.getByLabel(/contraseña/i).fill(process.env.E2E_ADMIN_PASSWORD!)
    await page.getByRole("button", { name: /iniciar sesión/i }).click()
    await expect(page).toHaveURL(/\/verificar-identidad/)
    const previa = (await page.context().cookies()).find((c) =>
      c.name.includes("sgrc_session")
    )!
    expect(previa.httpOnly).toBe(true)
    expect((await page.request.get("/api/auth/usuarios")).status()).toBe(403)
    await completarMFAAislada(page)
    expect((await page.request.get("/api/auth/usuarios")).status()).toBe(200)
    const ajena = await playwright.request.newContext({ baseURL })
    try {
      expect(
        (
          await ajena.get("/api/mi-perfil", {
            headers: { Authorization: `Bearer ${previa.value}` },
          })
        ).status()
      ).toBe(401)
    } finally {
      await ajena.dispose()
    }
    expect(
      await page.evaluate(() =>
        Object.keys(localStorage).some((k) => /passkey|recuperacion/i.test(k))
      )
    ).toBe(false)
  })

  test("OPERADOR entrega y recibe; AUDITOR consulta sin cambios ni secretos", async ({
    page,
    browser,
  }) => {
    await login(page, process.env.E2E_ADMIN_EMAIL!, process.env.E2E_ADMIN_PASSWORD!)
    const usuarios: { email: string; rol: "OPERADOR" | "AUDITOR"; id: string }[] = []
    for (const rol of ["OPERADOR", "AUDITOR"] as const) {
      const email = `${rol.toLowerCase()}@revision.test`
      expect(
        (
          await api(page, "POST", "/api/auth/registro", {
            nombre: rol,
            apellido: "Prueba",
            email,
            password: process.env.E2E_DOCENTE_PASSWORD!,
            cargoSolicitado: "DOCENTE",
            rolSolicitado: "TITULAR",
          })
        ).status()
      ).toBe(201)
      const todos = await (
        await page.request.get("/api/auth/usuarios?pageSize=200")
      ).json()
      const id = todos.data.find((u: { email: string }) => u.email === email).id
      expect(
        (
          await api(page, "PATCH", `/api/auth/usuarios/${id}/estado`, {
            estado: "APROBADA",
          })
        ).status()
      ).toBe(200)
      expect(
        (await api(page, "PATCH", `/api/auth/usuarios/${id}/rol`, { rol })).status()
      ).toBe(204)
      usuarios.push({ email, rol, id })
    }
    const equipos = (await (await page.request.get("/api/equipos")).json()).data
    for (const usuario of usuarios) {
      const contexto = await browser.newContext({ baseURL: new URL(page.url()).origin })
      try {
        const limitada = await contexto.newPage()
        await login(limitada, usuario.email, process.env.E2E_DOCENTE_PASSWORD!)
        await expect(limitada).toHaveURL(
          usuario.rol === "OPERADOR" ? /\/admin\/entregas/ : /\/admin\/auditoria/
        )
        expect((await limitada.request.get("/api/auth/usuarios")).status()).toBe(403)
        expect(
          (await limitada.request.get(`/api/equipos/${equipos[0].id}/cuentas`)).status()
        ).toBe(403)
        expect(
          (
            await api(limitada, "PATCH", `/api/auth/usuarios/${usuario.id}/rol`, {
              rol: "ADMIN",
            })
          ).status()
        ).toBe(403)
        expect(
          (
            await api(limitada, "POST", "/api/carros", { nombre: "No permitido" })
          ).status()
        ).toBe(403)
        if (usuario.rol === "OPERADOR") {
          const destinatarios = await (
            await limitada.request.get("/api/auth/usuarios/destinatarios-de-prestamo")
          ).json()
          expect(Object.keys(destinatarios.data[0]).sort()).toEqual([
            "apellido",
            "id",
            "nombre",
          ])
          const entrega = await api(limitada, "POST", "/api/prestamos", {
            equipoIds: [equipos[1].id],
            nombre: "Destinatario de prueba",
          })
          expect(entrega.ok()).toBe(true)
          const abiertos = (await (await limitada.request.get("/api/prestamos")).json())
            .data
          const prestamo = abiertos.find(
            (p: { equipoId: string }) => p.equipoId === equipos[1].id
          )
          expect(prestamo).toBeTruthy()
          expect(
            (
              await api(limitada, "POST", "/api/prestamos/recibir", {
                prestamoIds: [prestamo.id],
              })
            ).ok()
          ).toBe(true)
          await expect(
            limitada.getByRole("link", { name: "Usuarios", exact: true })
          ).toHaveCount(0)
        } else {
          expect((await limitada.request.get("/api/auditoria")).status()).toBe(200)
          expect(
            (
              await api(limitada, "POST", "/api/prestamos", {
                equipoIds: [equipos[2].id],
                nombre: "No permitido",
              })
            ).status()
          ).toBe(403)
          await limitada.goto("/admin/reportes")
          await expect(
            limitada.getByRole("heading", { name: /reportes/i }).first()
          ).toBeVisible()
          await expect(
            limitada.getByRole("button", { name: /descargar.*csv/i })
          ).toHaveCount(0)
          await limitada.goto("/reservas")
          await expect(
            limitada.getByRole("link", { name: "Nueva reserva", exact: true })
          ).toHaveCount(0)
          await expect(
            limitada.getByRole("button", { name: /cancelar|cambiar computadora/i })
          ).toHaveCount(0)
        }
      } finally {
        await contexto.close()
      }
    }
  })
})
