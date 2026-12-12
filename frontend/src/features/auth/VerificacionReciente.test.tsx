import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { act, render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter, Outlet, Route, Routes } from "react-router"
import { AuthProvider } from "@/features/auth/AuthContext"
import * as authApi from "@/features/auth/api"
import * as mfaApi from "@/features/auth/mfa-api"
import type { Usuario } from "@/features/auth/types"
import { VerificacionReciente } from "@/features/auth/VerificacionReciente"
import { ProtectedRoute } from "@/routes/ProtectedRoute"
import { apiFetch, registrarManejadorMFARequerida } from "@/lib/api-client"
import { setToken } from "@/lib/token-store"

vi.mock("@/features/auth/api")
vi.mock("@/features/auth/mfa-api")

const persona: Usuario = {
  id: "operador",
  nombre: "Ada",
  apellido: "Lovelace",
  email: "ada@example.test",
  rol: "OPERADOR",
  estado: "APROBADA",
  fechaRegistro: "2026-01-01",
  fechaAprobacion: null,
  debeCambiarPassword: false,
  permisos: ["equipos.entregar"],
  mfa: {
    requerida: true,
    configurada: true,
    verificada: true,
    reciente: false,
    recuperacion: false,
    credenciales: [],
  },
}

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  setToken("csrf.anterior")
})
afterEach(() => {
  vi.unstubAllGlobals()
})

it("la verificación reciente conserva el formulario y no repite la escritura", async () => {
  vi.mocked(authApi.me).mockResolvedValueOnce(persona)
  let terminar!: (usuario: Usuario) => void
  vi.mocked(authApi.me).mockImplementationOnce(
    () =>
      new Promise((resolve) => {
        terminar = resolve
      })
  )
  vi.mocked(mfaApi.verificarPasskey).mockImplementation(async () => {
    setToken("csrf.nuevo")
  })
  const fetchMock = vi
    .fn()
    .mockResolvedValue(
      new Response("verificá tu identidad", {
        status: 403,
        headers: { "X-MFA-Requerida": "reciente" },
      })
    )
  vi.stubGlobal("fetch", fetchMock)
  const consultas = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={consultas}>
      <MemoryRouter>
        <AuthProvider>
          <Routes>
            <Route element={<ProtectedRoute />}>
              <Route element={<Outlet />}>
                <Route
                  path="/"
                  element={
                    <>
                      <input aria-label="Formulario pendiente" />
                      <VerificacionReciente />
                    </>
                  }
                />
              </Route>
            </Route>
          </Routes>
        </AuthProvider>
      </MemoryRouter>
    </QueryClientProvider>
  )
  const user = userEvent.setup()
  const formulario = await screen.findByLabelText("Formulario pendiente")
  await user.type(formulario, "Datos todavía sin confirmar")
  await act(async () => {
    await apiFetch("/api/accion-sensible", {
      method: "POST",
      body: { cambio: "pendiente" },
    }).catch(() => {})
  })
  await user.click(screen.getByRole("button", { name: "Verificar identidad" }))
  expect(screen.getByLabelText("Formulario pendiente")).toBe(formulario)
  expect(formulario).toHaveValue("Datos todavía sin confirmar")
  await act(async () => {
    terminar({ ...persona, mfa: { ...persona.mfa!, reciente: true } })
  })
  expect(await screen.findByText(/Identidad verificada/)).toBeInTheDocument()
  expect(screen.getByLabelText("Formulario pendiente")).toBe(formulario)
  expect(formulario).toHaveValue("Datos todavía sin confirmar")
  expect(fetchMock).toHaveBeenCalledTimes(1)
})

it("un rechazo de una credencial anterior no abre verificación en la sesión nueva", async () => {
  let responder!: (respuesta: Response) => void
  vi.stubGlobal(
    "fetch",
    vi.fn(
      () =>
        new Promise<Response>((resolve) => {
          responder = resolve
        })
    )
  )
  const manejar = vi.fn()
  const quitar = registrarManejadorMFARequerida(manejar)
  try {
    const pendiente = apiFetch("/api/accion", { method: "POST" }).catch(
      (err: unknown) => err
    )
    setToken("csrf.otra-sesion")
    responder(
      new Response("verificá tu identidad", {
        status: 403,
        headers: { "X-MFA-Requerida": "reciente" },
      })
    )
    await pendiente
    expect(manejar).not.toHaveBeenCalled()
  } finally {
    quitar()
  }
})
