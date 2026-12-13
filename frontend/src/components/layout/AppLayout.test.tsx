import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter } from "react-router"

import { AppLayout } from "@/components/layout/AppLayout"
import { useAuth } from "@/features/auth/AuthContext"
import type { Rol } from "@/features/auth/types"
import type { Permiso } from "@/features/auth/permisos"
import * as notificacionesApi from "@/features/notificaciones/api"
import type { Notificacion } from "@/features/notificaciones/types"
import { paginada } from "@/test/respuestas"

import * as reservasApi from "@/features/reservas/api"

vi.mock("@/features/auth/AuthContext")
vi.mock("@/features/notificaciones/api")
vi.mock("@/features/reservas/api")

/** Cuántas computadoras figuran fuera del laboratorio. */
function afuera(cuantas: number) {
  vi.mocked(reservasApi.listarPrestamosAbiertos).mockResolvedValue({
    data: Array.from({ length: cuantas }, (_, i) => ({ id: `p${i}` })),
  } as Awaited<ReturnType<typeof reservasApi.listarPrestamosAbiertos>>)
}

function notificacion(id: string): Notificacion {
  return {
    id,
    mensaje: "Se canceló tu reserva",
    tipo: "RESERVA_CANCELADA",
    estado: "NO_LEIDA",
    creadaEn: "2026-08-01T11:30:00Z",
  }
}

function renderLayout(
  rol: Rol = "DOCENTE",
  debeCambiarPassword = false,
  permisos?: Permiso[]
) {
  vi.mocked(useAuth).mockReturnValue({
    user: {
      id: "u1",
      nombre: "Ada",
      apellido: "Lovelace",
      email: "ada@escuela.test",
      rol,
      permisos,
      estado: "APROBADA",
      fechaRegistro: "2026-01-01T00:00:00Z",
      fechaAprobacion: null,
      debeCambiarPassword,
    },
    isLoading: false,
    login: vi.fn(),
    logout: vi.fn(),
    loginConGoogle: vi.fn(),
    errorDeSesion: null,
    motivoDeCierre: null,
    refetchUser: vi.fn(),
  })

  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <AppLayout />
      </MemoryRouter>
    </QueryClientProvider>
  )
}

describe("AppLayout", () => {
  it.each([
    [
      "OPERADOR",
      ["equipos.entregar", "prestamos.leer", "guardia.propia.gestionar"],
      "Entregas",
      "Auditoría",
    ],
    ["AUDITOR", ["reportes.leer", "auditoria.leer"], "Auditoría", "Entregas"],
  ] as const)(
    "%s sólo ofrece sus tareas autorizadas",
    async (rol, permisos, visible, oculta) => {
      renderLayout(rol, false, [...permisos])
      await userEvent
        .setup()
        .click(screen.getByRole("button", { name: "Administración" }))
      expect(screen.getByRole("link", { name: visible })).toBeVisible()
      expect(screen.queryByRole("link", { name: oculta })).not.toBeInTheDocument()
      for (const nombre of [
        "Usuarios",
        "Configuración",
        "Inventario y soporte",
        "Licencias",
      ])
        expect(screen.queryByRole("link", { name: nombre })).not.toBeInTheDocument()
    }
  )
  it("Escape devuelve el foco al disparador si estaba dentro de Administración", async () => {
    const user = userEvent.setup()
    renderLayout("ADMIN")
    const boton = screen.getByRole("button", { name: "Administración" })
    await user.click(boton)
    screen.getByRole("link", { name: "Académico" }).focus()
    await user.keyboard("{Escape}")
    expect(boton).toHaveFocus()
    expect(boton).toHaveAttribute("aria-expanded", "false")
  })

  it("Escape no mueve el foco cuando está fuera del desplegable", async () => {
    const user = userEvent.setup()
    renderLayout("ADMIN")
    await user.click(screen.getByRole("button", { name: "Administración" }))
    const inicio = screen.getByRole("link", { name: "Inicio" })
    inicio.focus()
    await user.keyboard("{Escape}")
    expect(inicio).toHaveFocus()
  })

  it.each(["ADMIN", "DOCENTE"] as const)(
    "la contraseña temporal limita la navegación de %s sin consultas prohibidas",
    (rol) => {
      renderLayout(rol, true)
      expect(screen.queryByRole("navigation")).not.toBeInTheDocument()
      expect(screen.getByRole("button", { name: "Cerrar sesión" })).toBeVisible()
      expect(notificacionesApi.listarNotificaciones).not.toHaveBeenCalled()
      expect(reservasApi.listarPrestamosAbiertos).not.toHaveBeenCalled()
    }
  )

  it.each(["ADMIN", "DOCENTE"] as const)(
    "la entrada de soporte explica la acción de %s",
    async (rol) => {
      const user = userEvent.setup()
      renderLayout(rol)
      const nombre = rol === "ADMIN" ? "Responder consultas" : "Pedir ayuda"
      expect(screen.getByRole("button", { name: nombre })).toBeInTheDocument()
      await user.click(screen.getByRole("button", { name: /^Menú/ }))
      expect(screen.getByRole("link", { name: nombre })).toHaveAttribute(
        "href",
        rol === "ADMIN"
          ? "/notificaciones?soporte=consultas"
          : "/notificaciones?soporte=nuevo"
      )
    }
  )
  it.each(["ADMIN", "DOCENTE"] as const)(
    "Mi cuenta lleva al perfil también en el menú de %s",
    async (rol) => {
      const user = userEvent.setup()
      renderLayout(rol)
      await user.click(screen.getByRole("button", { name: /^Menú/ }))
      for (const enlace of screen.getAllByRole("link", { name: "Mi cuenta" }))
        expect(enlace).toHaveAttribute("href", "/perfil")
    }
  )
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(notificacionesApi.listarNotificaciones).mockResolvedValue(paginada([]))
    afuera(0)
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  // RF-05.7: las notificaciones tienen que verse al ingresar al sistema.
  it("muestra la cantidad de avisos sin leer", async () => {
    vi.mocked(notificacionesApi.listarNotificaciones).mockResolvedValue(
      paginada([notificacion("n1"), notificacion("n2"), notificacion("n3")])
    )
    renderLayout()

    expect(await screen.findByLabelText("3 sin leer")).toBeInTheDocument()
  })

  it("no muestra el contador si no hay avisos sin leer", async () => {
    renderLayout()

    expect(await screen.findByRole("link", { name: /Avisos/ })).toBeInTheDocument()
    expect(screen.queryByLabelText(/sin leer/)).not.toBeInTheDocument()
  })

  it("consulta solo las no leídas para el contador", async () => {
    renderLayout()

    expect(notificacionesApi.listarNotificaciones).toHaveBeenCalledWith("NO_LEIDA")
  })

  it("un docente no ve los enlaces de administración", async () => {
    renderLayout("DOCENTE")

    expect(await screen.findByRole("link", { name: "Reservas" })).toBeInTheDocument()
    // Ni los enlaces ni el grupo que los contiene: sin el botón no hay forma
    // de llegar, y su ausencia es más fácil de comprobar que la de cada
    // enlace por separado.
    expect(
      screen.queryByRole("button", { name: /Administración/ })
    ).not.toBeInTheDocument()
    expect(screen.queryByRole("link", { name: "Académico" })).not.toBeInTheDocument()
    expect(screen.queryByRole("link", { name: "Usuarios" })).not.toBeInTheDocument()
    expect(screen.queryByRole("link", { name: "Aprobación" })).not.toBeInTheDocument()
    // RF-04.7 es solo de Admin y cancela reservas ajenas: que no se filtre.
    expect(
      screen.queryByRole("link", { name: "Bloquear equipos" })
    ).not.toBeInTheDocument()
  })

  // RF-07.2: la disponibilidad de los Admins la consulta cualquier usuario
  // autenticado.
  it("un docente sí ve la disponibilidad de los Admins", async () => {
    renderLayout("DOCENTE")

    expect(
      await screen.findByRole("link", { name: "Horario de atención" })
    ).toBeInTheDocument()
  })

  // Aprobación queda suelta en la barra a propósito: es la única tarea de
  // administración que es diaria y que hace esperar a otra persona.
  it("un Admin ve Aprobación en la barra, sin abrir nada", async () => {
    renderLayout("ADMIN")

    expect(await screen.findByRole("link", { name: "Aprobación" })).toBeInTheDocument()
  })

  it("un Admin llega al resto abriendo el grupo Administración", async () => {
    renderLayout("ADMIN")

    const grupo = await screen.findByRole("button", { name: /Administración/ })
    expect(grupo).toHaveAttribute("aria-expanded", "false")
    expect(screen.queryByRole("link", { name: "Académico" })).not.toBeInTheDocument()

    await userEvent.click(grupo)

    expect(grupo).toHaveAttribute("aria-expanded", "true")
    expect(screen.getByRole("link", { name: "Académico" })).toBeInTheDocument()
    expect(screen.getByRole("link", { name: "Usuarios" })).toBeInTheDocument()
    expect(screen.getByRole("link", { name: "Reportes" })).toBeInTheDocument()
  })

  // Un desplegable que solo se cierra con el mismo botón que lo abrió es
  // una trampa: se aprieta Escape o se hace clic afuera y no pasa nada.
  it("Escape cierra el grupo Administración", async () => {
    renderLayout("ADMIN")

    const grupo = await screen.findByRole("button", { name: /Administración/ })
    await userEvent.click(grupo)
    expect(screen.getByRole("link", { name: "Reportes" })).toBeInTheDocument()

    await userEvent.keyboard("{Escape}")

    expect(screen.queryByRole("link", { name: "Reportes" })).not.toBeInTheDocument()
  })

  // El aviso del cierre de jornada sale una sola vez, así que la huella de una
  // máquina que no volvió tiene que estar acá: este número no se va hasta que
  // alguien la recibe.
  it("muestra cuántas computadoras están afuera, junto a Entregas", async () => {
    afuera(3)
    renderLayout("ADMIN")

    const grupo = await screen.findByRole("button", { name: /Administración/ })
    await userEvent.click(grupo)

    expect(screen.getByLabelText("3 fuera del laboratorio")).toBeInTheDocument()
  })

  it("sin nada afuera no dibuja el contador", async () => {
    afuera(0)
    renderLayout("ADMIN")

    const grupo = await screen.findByRole("button", { name: /Administración/ })
    await userEvent.click(grupo)

    expect(screen.getByRole("link", { name: "Entregas" })).toBeInTheDocument()
    expect(screen.queryByLabelText(/fuera del laboratorio/)).not.toBeInTheDocument()
  })

  // El camino de vuelta a la portada tiene que estar ESCRITO. Apretar el logo
  // también volvía, pero eso se sabe por costumbre de navegar la web, no
  // porque la barra lo diga — y la portada del Admin es la pantalla del
  // mostrador, la que más se usa.
  it("el camino de vuelta a la portada se llama Inicio", async () => {
    renderLayout("ADMIN")

    const inicio = await screen.findByRole("link", { name: "Inicio" })
    expect(inicio).toHaveAttribute("href", "/")
  })

  // El logo es el nombre del sistema, no un control: un botón que no se
  // anuncia como botón no es un camino, es un dato que hay que saber de antes.
  it("el logo no es un enlace", async () => {
    renderLayout("ADMIN")

    await screen.findByRole("link", { name: "Inicio" })
    expect(screen.getByText("SGRC")).toBeInTheDocument()
    expect(screen.queryByRole("link", { name: /SGRC/ })).not.toBeInTheDocument()
  })

  // Un docente no tiene la pantalla de entregas ni permiso para consultarla:
  // pedirla igual sería un 403 en cada carga de página.
  it("a un docente no se le consultan los préstamos", async () => {
    renderLayout("DOCENTE")

    await screen.findByRole("link", { name: /Reservas/ })
    expect(reservasApi.listarPrestamosAbiertos).not.toHaveBeenCalled()
  })
})
