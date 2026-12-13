import { chromium } from "../frontend/node_modules/@playwright/test/index.mjs"
import { carpetaMFAAislada, completarMFAAislada } from "../frontend/e2e/mfa-aislada.mjs"

// El proceso padre recibe la credencial por stdout capturado, nunca en logs.
const origen = process.env.E2E_BASE_URL
carpetaMFAAislada(origen)
const browser = await chromium.launch()
try {
  const contexto = await browser.newContext({ baseURL: origen })
  const page = await contexto.newPage()
  await page.goto("/login")
  await page.getByLabel(/email/i).fill(process.env.E2E_ADMIN_EMAIL)
  await page.getByLabel(/contraseña/i).fill(process.env.E2E_ADMIN_PASSWORD)
  await page.getByRole("button", { name: /iniciar sesión/i }).click()
  await page.waitForURL((url) => url.pathname !== "/login")
  await completarMFAAislada(page)
  const cookies = await contexto.cookies()
  const sesion = cookies.find((c) => c.name.includes("sgrc_session"))
  if (!sesion?.httpOnly) throw new Error("No se recibió una sesión HttpOnly de prueba")
  process.stdout.write(sesion.value)
} finally { await browser.close() }
