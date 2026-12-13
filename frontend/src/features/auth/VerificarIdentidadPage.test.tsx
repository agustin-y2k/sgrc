import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { render, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter, Route, Routes } from "react-router"
import { useAuth } from "@/features/auth/AuthContext"
import * as mfaApi from "@/features/auth/mfa-api"
import { VerificarIdentidadPage } from "@/features/auth/VerificarIdentidadPage"
import type { Usuario } from "@/features/auth/types"
import { ProtectedRoute } from "@/routes/ProtectedRoute"
import * as disponibilidadApi from "@/features/disponibilidad/api"

vi.mock("@/features/auth/AuthContext")
vi.mock("@/features/auth/mfa-api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/features/auth/mfa-api")>()
  return {
    ...actual,
    registrarPasskey: vi.fn(),
    verificarPasskey: vi.fn(),
    recuperarMFA: vi.fn(),
  }
})
vi.mock("@/features/disponibilidad/api")

function usuario(): Usuario {
  return {
    id: "admin",
    nombre: "Ada",
    apellido: "Lovelace",
    email: "ada@example.test",
    rol: "ADMIN",
    estado: "APROBADA",
    fechaRegistro: "2026-01-01",
    fechaAprobacion: null,
    debeCambiarPassword: false,
    mfa: {
      requerida: true,
      configurada: false,
      verificada: false,
      reciente: false,
      recuperacion: false,
      credenciales: [],
    },
  }
}

let actual: Usuario
const recargar = vi.fn<() => Promise<void>>()

beforeEach(() => {
  vi.clearAllMocks()
  actual = usuario()
  recargar.mockResolvedValue(undefined)
  vi.mocked(useAuth).mockImplementation(() => ({
    user: actual,
    isLoading: false,
    errorDeSesion: null,
    motivoDeCierre: null,
    refetchUser: recargar,
    logout: vi.fn(),
    login: vi.fn(),
    loginConGoogle: vi.fn(),
  }))
  vi.mocked(mfaApi.verificarPasskey).mockResolvedValue(undefined)
})

function montar(ruta = "/verificar-identidad", conGuardia = false) {
  const consultas = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={consultas}>
      <MemoryRouter initialEntries={[ruta]}>
        <Routes>
          {conGuardia ? (
            <Route element={<ProtectedRoute />}>
              <Route path="/" element={<p>Operaciones del sistema</p>} />
              <Route
                path="/verificar-identidad"
                element={<p>Segundo factor requerido</p>}
              />
              <Route
                path="/cambiar-password"
                element={<p>Cambiar contraseña temporal</p>}
              />
            </Route>
          ) : (
            <>
              <Route path="/verificar-identidad" element={<VerificarIdentidadPage />} />
              <Route path="/" element={<p>Inicio verificado</p>} />
              <Route path="/perfil" element={<p>Mi perfil verificado</p>} />
            </>
          )}
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>
  )
}

it("muestra los códigos una vez y pide guardarlos antes de continuar", async () => {
  vi.mocked(mfaApi.registrarPasskey).mockResolvedValue(["rc1.codigo-de-prueba"])
  const user = userEvent.setup()
  montar()
  await user.click(screen.getByRole("button", { name: "Registrar llave de acceso" }))
  expect(await screen.findByText("rc1.codigo-de-prueba")).toBeInTheDocument()
  expect(screen.getByRole("button", { name: "Continuar" })).toBeDisabled()
  await user.click(
    screen.getByRole("checkbox", { name: "Guardé mis códigos en un lugar seguro" })
  )
  await user.click(screen.getByRole("button", { name: "Continuar" }))
  expect(await screen.findByText("Inicio verificado")).toBeInTheDocument()
  expect(recargar).toHaveBeenCalled()
})

it("verifica una llave existente y rechaza un retorno a un sitio externo", async () => {
  actual.mfa!.configurada = true
  const user = userEvent.setup()
  montar("/verificar-identidad?volver=https://externo.example.test")
  await user.click(
    screen.getByRole("button", { name: "Verificar con mi llave de acceso" })
  )
  expect(await screen.findByText("Inicio verificado")).toBeInTheDocument()
  expect(mfaApi.verificarPasskey).toHaveBeenCalledOnce()
})

it("la recuperación lleva al registro de reemplazo sin abrir operaciones", async () => {
  actual.mfa!.configurada = true
  vi.mocked(mfaApi.recuperarMFA).mockImplementation(async () => {
    actual.mfa!.recuperacion = true
  })
  const user = userEvent.setup()
  montar()
  await user.click(screen.getByText("Perdí mi llave de acceso"))
  await user.type(screen.getByLabelText("Código de recuperación"), "rc1.codigo-de-prueba")
  await user.click(
    screen.getByRole("button", { name: "Recuperar acceso y registrar otra llave" })
  )
  expect(
    await screen.findByRole("button", { name: "Registrar llave de acceso" })
  ).toBeInTheDocument()
  expect(screen.getByText(/El acceso está restringido/)).toBeInTheDocument()
  expect(screen.queryByText("Inicio verificado")).not.toBeInTheDocument()
})

it.each(["ADMIN", "OPERADOR", "AUDITOR"] as const)(
  "%s pendiente de MFA no carga datos operativos",
  async (rol) => {
    actual.rol = rol
    montar("/", true)
    expect(await screen.findByText("Segundo factor requerido")).toBeInTheDocument()
    await waitFor(() =>
      expect(disponibilidadApi.jornadaDeLaInstitucion).not.toHaveBeenCalled()
    )
    expect(screen.queryByText("Operaciones del sistema")).not.toBeInTheDocument()
  }
)

it("la contraseña temporal se cambia antes de configurar MFA", async () => {
  actual.debeCambiarPassword = true
  montar("/", true)
  expect(await screen.findByText("Cambiar contraseña temporal")).toBeInTheDocument()
})
