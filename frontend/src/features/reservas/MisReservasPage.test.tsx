import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { render, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter, Route, Routes } from "react-router"

import { useAuth } from "@/features/auth/AuthContext"
import type { Usuario } from "@/features/auth/types"
import { MisReservasPage } from "@/features/reservas/MisReservasPage"
import * as reservasApi from "@/features/reservas/api"
import type { ReservaDetallada } from "@/features/reservas/types"
import { ApiError } from "@/lib/api-client"
import * as adminApi from "@/features/admin/api"
import { paginada } from "@/test/respuestas"

vi.mock("@/features/reservas/api")
vi.mock("@/features/auth/AuthContext")
vi.mock("@/features/admin/api")

const DOCENTE: Usuario = {
  id: "docente1",
  nombre: "Ada",
  apellido: "Lovelace",
  email: "ada@test.com",
  rol: "DOCENTE",
  estado: "APROBADA",
  fechaRegistro: "2026-01-01T00:00:00Z",
  fechaAprobacion: null,
  debeCambiarPassword: false,
}

function mockUsuario(u: Usuario) {
  vi.mocked(useAuth).mockReturnValue({
    user: u,
    isLoading: false,
    errorDeSesion: null,
    motivoDeCierre: null,
    login: vi.fn(),
    logout: vi.fn(),
    loginConGoogle: vi.fn(),
    refetchUser: vi.fn(),
  })
}

function reserva(over: Partial<ReservaDetallada> = {}): ReservaDetallada {
  return {
    id: "r1",
    reservaGrupoId: "grupo1",
    equipoId: "pc1",
    fecha: "2026-03-09",
    horaInicio: "08:00",
    horaFin: "09:00",
    estado: "CONFIRMADA",
    tipo: "NORMAL",
    creadoPor: "docente1",
    nombreDocenteSnapshot: "Ada Lovelace",
    identificador: 1,
    carroNombre: "Carro 1",
    materiaNombre: "Matemáticas",
    cursoNombre: "1°A",
    etiqueta: `PC ${over.identificador ?? 1}`,
    ...over,
  }
}

function renderPagina(estado?: { confirmacion: string }, search = "") {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[{ pathname: "/reservas", search, state: estado }]}>
        <Routes>
          <Route path="/reservas" element={<MisReservasPage />} />
          <Route path="/reservas/nueva" element={<div>Nueva</div>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>
  )
}

describe("MisReservasPage", () => {
  it.each(["OPERADOR", "AUDITOR"] as const)(
    "%s puede leer clases sin controles de escritura",
    async (rol) => {
      mockUsuario({ ...DOCENTE, rol, permisos: ["reservas.todas.leer"] })
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(paginada([reserva()]))
      renderPagina(undefined, "?vista=todas")
      expect(await screen.findByText(/^PC 1/)).toBeVisible()
      expect(
        screen.queryByRole("link", { name: "Nueva reserva" })
      ).not.toBeInTheDocument()
      expect(screen.queryByRole("button", { name: /^Cancelar$/ })).not.toBeInTheDocument()
      expect(
        screen.queryByRole("button", { name: "Cambiar computadora" })
      ).not.toBeInTheDocument()
      expect(adminApi.listarUsuarios).not.toHaveBeenCalled()
    }
  )
  beforeEach(() => {
    vi.clearAllMocks()
    mockUsuario(DOCENTE)
    vi.mocked(adminApi.listarUsuarios).mockResolvedValue(paginada([DOCENTE]))
    vi.mocked(reservasApi.cancelarReserva).mockResolvedValue(undefined)
    vi.mocked(reservasApi.levantarBloqueo).mockResolvedValue({
      bloqueoOperacionId: "operacion-admin-1",
      reservasCanceladas: 3,
      reservasYaCanceladas: 0,
      reservasNoVigentes: 0,
    })
    vi.mocked(reservasApi.cancelarGrupo).mockResolvedValue({ reservasCanceladas: 3 })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  // El otro extremo de lo que deja NuevaReservaPage al navegar acá: sin esto,
  // la única señal de que la reserva se creó era haber cambiado de pantalla.
  it("muestra la confirmación con la que se llega desde Nueva reserva", async () => {
    vi.mocked(reservasApi.listarReservas).mockResolvedValue(paginada([reserva()]))
    renderPagina({ confirmacion: "Reserva confirmada para el lunes 9 de marzo." })

    expect(
      await screen.findByText("Reserva confirmada para el lunes 9 de marzo.")
    ).toBeInTheDocument()
  })

  it.each(["canceladas", "incluirCanceladas"])(
    "abre canceladas desde el calendario con %s y permite ocultarlas",
    async (parametro) => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([reserva({ estado: "CANCELADA" })])
      )
      renderPagina(undefined, `?${parametro}=true`)
      await screen.findByText("Matemáticas — 1°A")
      const campo = screen.getByRole("checkbox", {
        name: "Mostrar también las canceladas",
      })
      expect(campo).toBeChecked()
      expect(reservasApi.listarReservas).toHaveBeenCalledWith(
        expect.objectContaining({ incluirCanceladas: true })
      )
      await userEvent.setup().click(campo)
      await waitFor(() =>
        expect(reservasApi.listarReservas).toHaveBeenLastCalledWith(
          expect.objectContaining({ incluirCanceladas: false })
        )
      )
      expect(campo).not.toBeChecked()
    }
  )

  it("no inventa una confirmación si se entra directo al listado", async () => {
    vi.mocked(reservasApi.listarReservas).mockResolvedValue(paginada([reserva()]))
    renderPagina()

    await screen.findByText("Matemáticas — 1°A")
    expect(screen.queryByRole("status")).not.toBeInTheDocument()
  })

  it("conserva fecha, búsqueda y estado al paginar y reinicia la página al cambiar la vista", async () => {
    const user = userEvent.setup()
    vi.mocked(reservasApi.listarReservas).mockImplementation(async (f) =>
      paginada([reserva()], { total: 41, page: f?.page ?? 1, pageSize: 20 })
    )
    renderPagina()
    await screen.findByText("Matemáticas — 1°A")
    await user.clear(screen.getByLabelText("Desde"))
    await user.type(screen.getByLabelText("Desde"), "2026-11-02")
    await user.type(screen.getByLabelText("Hasta"), "2026-11-16")
    await user.type(screen.getByLabelText("Buscar materia, curso o modalidad"), "TIC")
    await user.selectOptions(screen.getByLabelText("Estado de los equipos"), "CONFIRMADA")
    await user.click(screen.getByRole("button", { name: "Aplicar filtros" }))
    await waitFor(() =>
      expect(reservasApi.listarReservas).toHaveBeenLastCalledWith(
        expect.objectContaining({
          desde: "2026-11-02",
          hasta: "2026-11-16",
          estado: "CONFIRMADA",
          busqueda: "TIC",
          page: 1,
        })
      )
    )
    await user.click(screen.getByRole("button", { name: "Siguiente" }))
    await waitFor(() =>
      expect(reservasApi.listarReservas).toHaveBeenLastCalledWith(
        expect.objectContaining({
          desde: "2026-11-02",
          hasta: "2026-11-16",
          estado: "CONFIRMADA",
          busqueda: "TIC",
          page: 2,
        })
      )
    )
    await user.click(screen.getByRole("button", { name: "Historial" }))
    await waitFor(() =>
      expect(reservasApi.listarReservas).toHaveBeenLastCalledWith(
        expect.objectContaining({
          desde: undefined,
          hasta: expect.stringMatching(/^\d{4}-\d{2}-\d{2}$/),
          page: 1,
        })
      )
    )
  })

  it("bloquea un rango invertido antes de consultar y no muestra una lista vacía", async () => {
    const user = userEvent.setup()
    vi.mocked(reservasApi.listarReservas).mockResolvedValue(paginada([reserva()]))
    renderPagina()
    await screen.findByText("Matemáticas — 1°A")
    const llamadas = vi.mocked(reservasApi.listarReservas).mock.calls.length
    await user.clear(screen.getByLabelText("Desde"))
    await user.type(screen.getByLabelText("Desde"), "2026-11-16")
    await user.type(screen.getByLabelText("Hasta"), "2026-11-02")
    await user.click(screen.getByRole("button", { name: "Aplicar filtros" }))
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "La fecha «Hasta» debe ser igual o posterior"
    )
    expect(reservasApi.listarReservas).toHaveBeenCalledTimes(llamadas)
    expect(screen.queryByText("Todavía no hay reservas.")).not.toBeInTheDocument()
  })

  it("el filtro de canceladas queda explícito y una cuenta docente no envía otro actor", async () => {
    vi.mocked(reservasApi.listarReservas).mockResolvedValue(
      paginada([reserva({ estado: "CANCELADA" })])
    )
    renderPagina(undefined, "?vista=todas&estado=CANCELADA&creadoPor=otra-cuenta")
    await screen.findByText("Matemáticas — 1°A")
    expect(reservasApi.listarReservas).toHaveBeenCalledWith(
      expect.objectContaining({
        creadoPor: undefined,
        incluirCanceladas: true,
        estado: "CANCELADA",
      })
    )
    expect(screen.getByLabelText("Mostrar también las canceladas")).toBeChecked()
    expect(screen.getByLabelText("Mostrar también las canceladas")).toBeDisabled()
  })

  it("lista las reservas con su materia, horario y estado", async () => {
    vi.mocked(reservasApi.listarReservas).mockResolvedValue(paginada([reserva()]))
    renderPagina()

    expect(await screen.findByText("Matemáticas — 1°A")).toBeInTheDocument()
    expect(screen.getByText("Lunes, 9 de marzo")).toBeInTheDocument()
    expect(screen.getByText("Confirmada", { selector: "span" })).toBeInTheDocument()
  })

  // El glosario define ReservaGrupo como "la reserva tal como la percibe el
  // docente": sin agrupar, una reserva de varias equipos se ve como N
  // tarjetas idénticas.
  describe("agrupación por reserva", () => {
    const tresEquipos = [
      reserva({ id: "r1", equipoId: "pc1", identificador: 3 }),
      reserva({ id: "r2", equipoId: "pc2", identificador: 7 }),
      reserva({ id: "r3", equipoId: "pc3", identificador: 12, carroNombre: "Carro 2" }),
    ]

    it("solicita clases completas y confirma todos los equipos de una clase grande", async () => {
      const equipos = Array.from({ length: 70 }, (_, i) =>
        reserva({ id: `r${i}`, equipoId: `pc${i}`, identificador: i + 1 })
      )
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada(equipos, { total: 1, page: 1, pageSize: 20 })
      )
      const user = userEvent.setup()
      renderPagina()
      await screen.findByText("PC 70 · Carro 1")
      expect(reservasApi.listarReservas).toHaveBeenCalledWith(
        expect.objectContaining({
          incluirCanceladas: false,
          page: 1,
          porClases: true,
          pageSize: 20,
        })
      )
      expect(screen.getAllByRole("button", { name: "Cancelar" })).toHaveLength(1)
      await user.click(screen.getByRole("button", { name: "Cancelar" }))
      expect(
        screen.getByText("Se cancelan 70 equipos de esta reserva.")
      ).toBeInTheDocument()
      await user.click(screen.getByRole("button", { name: "Confirmar cancelación" }))
      expect(reservasApi.cancelarGrupo).toHaveBeenCalledWith("grupo1", "", true)
    })

    it("muestra una sola tarjeta con todas sus equipos", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(paginada(tresEquipos))
      renderPagina()

      expect(await screen.findByText("PC 3 · Carro 1")).toBeInTheDocument()
      expect(screen.getByText("PC 7 · Carro 1")).toBeInTheDocument()
      // RF-04.2: una reserva puede combinar equipos de carros distintos.
      expect(screen.getByText("PC 12 · Carro 2")).toBeInTheDocument()

      // Una sola tarjeta, no tres: un solo botón de cancelar.
      expect(screen.getAllByRole("button", { name: "Cancelar" })).toHaveLength(1)
    })

    it("separa las reservas de grupos distintos", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([
          reserva({ id: "r1", reservaGrupoId: "grupo1" }),
          reserva({ id: "r2", reservaGrupoId: "grupo2", fecha: "2026-03-10" }),
        ])
      )
      renderPagina()

      await screen.findByText("Lunes, 9 de marzo")
      expect(screen.getByText("Martes, 10 de marzo")).toBeInTheDocument()
      expect(screen.getAllByRole("button", { name: "Cancelar" })).toHaveLength(2)
    })

    // RF-04.7 / RF-03.8: una cascada puede cancelar algunas equipos y dejar
    // el resto en pie.
    it("muestra el motivo de cada equipo cancelada dentro del grupo", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([
          reserva({ id: "r1", identificador: 3 }),
          reserva({
            id: "r2",
            identificador: 7,
            estado: "CANCELADA",
            motivoCancelacion: "el equipo pasó a FUERA_DE_SERVICIO",
          }),
        ])
      )
      renderPagina()

      expect(
        await screen.findByText("PC 7: el equipo pasó a FUERA_DE_SERVICIO")
      ).toBeInTheDocument()
      // El grupo sigue vivo porque queda un equipo confirmado.
      expect(screen.getByText("Confirmada", { selector: "span" })).toBeInTheDocument()
      expect(screen.getByRole("button", { name: "Cancelar" })).toBeInTheDocument()
    })
  })

  describe("cancelación", () => {
    // Cancelar la propia no exige motivo (RF-04.8 solo lo pide para ajenas).
    it("cancelar una reserva propia sin motivo funciona", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(paginada([reserva()]))
      const user = userEvent.setup()
      renderPagina()

      await user.click(await screen.findByRole("button", { name: "Cancelar" }))
      await user.click(screen.getByRole("button", { name: "Confirmar cancelación" }))

      expect(reservasApi.cancelarGrupo).toHaveBeenCalledWith("grupo1", "", true)
    })

    // RF-04.8: un Admin cancelando la reserva de un docente debe dar motivo,
    // porque ese texto es el que recibe el docente en la notificación.
    it("un Admin no puede cancelar una reserva ajena sin motivo", async () => {
      mockUsuario({ ...DOCENTE, id: "admin1", rol: "ADMIN" })
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([reserva({ creadoPor: "otroDocente" })])
      )
      const user = userEvent.setup()
      renderPagina()

      await user.click(await screen.findByRole("button", { name: "Cancelar" }))

      expect(screen.getByRole("button", { name: "Confirmar cancelación" })).toBeDisabled()
      expect(screen.getByText(/el motivo es obligatorio/i)).toBeInTheDocument()
    })

    it("con motivo, el Admin sí puede cancelar la reserva ajena", async () => {
      mockUsuario({ ...DOCENTE, id: "admin1", rol: "ADMIN" })
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([reserva({ creadoPor: "otroDocente" })])
      )
      const user = userEvent.setup()
      renderPagina()

      await user.click(await screen.findByRole("button", { name: "Cancelar" }))
      await user.type(screen.getByLabelText(/Motivo/), "se necesita el laboratorio")
      await user.click(screen.getByRole("button", { name: "Confirmar cancelación" }))

      expect(reservasApi.cancelarGrupo).toHaveBeenCalledWith(
        "grupo1",
        "se necesita el laboratorio",
        true
      )
    })

    // RF-04.6: la elección se aplica "a todos los equipos del grupo en esa
    // fecha (o rango)".
    it("'solo esta fecha' cancela el grupo entero, no un equipo suelta", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([
          reserva({ id: "r1", identificador: 3, reglaRecurrenciaId: "regla1" }),
          reserva({ id: "r2", identificador: 7, reglaRecurrenciaId: "regla1" }),
        ])
      )
      const user = userEvent.setup()
      renderPagina()

      await user.click(await screen.findByRole("button", { name: "Cancelar" }))
      await user.click(screen.getByRole("button", { name: "Confirmar cancelación" }))

      expect(reservasApi.cancelarGrupo).toHaveBeenCalledWith("grupo1", "", true)
      expect(reservasApi.cancelarReserva).not.toHaveBeenCalled()
    })

    it("'esta y todas las siguientes' alcanza a las fechas futuras", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([reserva({ reglaRecurrenciaId: "regla1" })])
      )
      const user = userEvent.setup()
      renderPagina()

      await user.click(await screen.findByRole("button", { name: "Cancelar" }))
      await user.click(screen.getByLabelText("Esta fecha y todas las siguientes"))
      await user.click(screen.getByRole("button", { name: "Confirmar cancelación" }))

      expect(reservasApi.cancelarGrupo).toHaveBeenCalledWith("grupo1", "", false)
    })

    // El alcance de la serie solo tiene sentido si la reserva es recurrente.
    it("una reserva puntual no ofrece el alcance de la serie", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([reserva({ reglaRecurrenciaId: undefined })])
      )
      const user = userEvent.setup()
      renderPagina()

      await user.click(await screen.findByRole("button", { name: "Cancelar" }))

      expect(
        screen.queryByText("Esta fecha y todas las siguientes")
      ).not.toBeInTheDocument()
    })

    it("avisa cuántos equipos se van a cancelar", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([
          reserva({ id: "r1", identificador: 3 }),
          reserva({ id: "r2", identificador: 7 }),
        ])
      )
      const user = userEvent.setup()
      renderPagina()

      await user.click(await screen.findByRole("button", { name: "Cancelar" }))

      expect(
        screen.getByText(/se cancelan 2 equipos de esta reserva/i)
      ).toBeInTheDocument()
    })

    // El caso de uno solo es el más común —una clase con una máquina— y era
    // justamente el que salía mal: "Se cancela los 1 equipo de esta reserva".
    it("con un solo equipo, el aviso está bien escrito", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([reserva({ id: "r1", identificador: 3 })])
      )
      const user = userEvent.setup()
      renderPagina()

      await user.click(await screen.findByRole("button", { name: "Cancelar" }))

      expect(screen.getByText(/se cancela 1 equipo de esta reserva/i)).toBeInTheDocument()
      expect(screen.queryByText(/los 1 equipo/i)).not.toBeInTheDocument()
    })
  })

  it("una reserva cancelada muestra su motivo y no ofrece cancelarla de nuevo", async () => {
    vi.mocked(reservasApi.listarReservas).mockResolvedValue(
      paginada([
        reserva({ estado: "CANCELADA", motivoCancelacion: "Equipo fuera de servicio" }),
      ])
    )
    renderPagina()

    expect(await screen.findByText(/Equipo fuera de servicio/)).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: "Cancelar" })).not.toBeInTheDocument()
  })

  // Sin controles de página, las reservas más allá de las primeras 50
  // desaparecerían de la pantalla sin que nada lo diga.
  describe("paginación", () => {
    it("no muestra los controles si todo entra en una página", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(paginada([reserva()]))
      renderPagina()

      await screen.findByText("Matemáticas — 1°A")
      expect(screen.queryByRole("button", { name: "Siguiente" })).not.toBeInTheDocument()
    })

    it("pide la página siguiente y muestra cuántas reservas hay en total", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([reserva()], { total: 120, page: 1, pageSize: 50 })
      )
      const user = userEvent.setup()
      renderPagina()

      expect(await screen.findByText(/de 120 clases/)).toBeInTheDocument()
      expect(screen.getByText("Página 1 de 3")).toBeInTheDocument()
      expect(screen.getByRole("button", { name: "Anterior" })).toBeDisabled()

      await user.click(screen.getByRole("button", { name: "Siguiente" }))

      await waitFor(() => {
        expect(reservasApi.listarReservas).toHaveBeenLastCalledWith(
          expect.objectContaining({
            incluirCanceladas: false,
            page: 2,
            porClases: true,
            pageSize: 20,
          })
        )
      })
    })
  })

  // ── Bloqueos administrativos (RF-04.7) ──────────────────────────────── No
  // tienen ReservaGrupo en la base —no son la reserva de nadie— pero para el
  // Admin que los creó fueron UNA operación: eligió varias equipos, una fecha
  // y un horario, y confirmó una vez.
  describe("bloqueos administrativos", () => {
    // Los ve el Admin que los creó: al docente el backend le fuerza el
    // filtro por creador, así que nunca le aparecen.
    beforeEach(() => {
      mockUsuario({ ...DOCENTE, id: "admin1", rol: "ADMIN" })
    })

    const bloqueo = (id: string, equipo: number): ReservaDetallada =>
      reserva({
        id,
        reservaGrupoId: undefined,
        tipo: "BLOQUEO",
        bloqueoOperacionId: "operacion-admin-1",
        motivoBloqueo: "Jornada docente",
        creadoPor: "admin1",
        materiaNombre: undefined,
        cursoNombre: undefined,
        nombreDocenteSnapshot: undefined,
        equipoId: `equipo${equipo}`,
        identificador: equipo,
      })

    it("junta los equipos de un mismo bloqueo en una sola tarjeta", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([bloqueo("b1", 1), bloqueo("b2", 2), bloqueo("b3", 3)])
      )
      renderPagina()

      // Una tarjeta, no tres: antes bloquear tres equipos se veía como tres
      // bloqueos distintos.
      expect(await screen.findByText(/Jornada docente · 3 equipos/)).toBeInTheDocument()
      expect(screen.getAllByRole("button", { name: "Levantar bloqueo" })).toHaveLength(1)
      expect(screen.getByText("PC 1 · Carro 1")).toBeInTheDocument()
      expect(screen.getByText("PC 3 · Carro 1")).toBeInTheDocument()
    })

    it("una cuenta que ya no es administradora no ofrece levantar sus bloqueos anteriores", async () => {
      mockUsuario({ ...DOCENTE, id: "admin1", rol: "DOCENTE" })
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([bloqueo("b1", 1)])
      )
      renderPagina()
      await screen.findByText(/Jornada docente · 1 equipo/)
      expect(
        screen.queryByRole("button", { name: "Levantar bloqueo" })
      ).not.toBeInTheDocument()
    })

    // El botón no hacía nada: el panel de confirmación exigía un grupoId que
    // un bloqueo no tiene, así que nunca se abría.
    it("levantar el bloqueo abre la confirmación", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([bloqueo("b1", 1), bloqueo("b2", 2)])
      )
      const user = userEvent.setup()
      renderPagina()

      await user.click(await screen.findByRole("button", { name: "Levantar bloqueo" }))

      expect(screen.getByText(/Se liberan 2 equipos de este bloqueo/)).toBeInTheDocument()
      expect(
        screen.getByRole("button", { name: "Confirmar cancelación" })
      ).toBeInTheDocument()
    })

    // Liberar solo un equipo dejaría el aula a medio bloquear sin que nada lo
    // diga: la tarjeta representa la operación completa.
    it("libera todos los equipos del bloqueo, no solo el primero", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([bloqueo("b1", 1), bloqueo("b2", 2), bloqueo("b3", 3)])
      )
      const user = userEvent.setup()
      renderPagina()

      await user.click(await screen.findByRole("button", { name: "Levantar bloqueo" }))
      await user.click(screen.getByRole("button", { name: "Confirmar cancelación" }))

      await waitFor(() =>
        expect(reservasApi.levantarBloqueo).toHaveBeenCalledWith("operacion-admin-1", "")
      )
      expect(reservasApi.cancelarReserva).not.toHaveBeenCalled()
    })

    it("abre y cancela únicamente la operación elegida entre bloqueos coincidentes", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([
          bloqueo("b1", 1),
          bloqueo("b2", 2),
          {
            ...bloqueo("b3", 3),
            bloqueoOperacionId: "operacion-admin-2",
            motivoBloqueo: "Evaluación",
          },
        ])
      )
      renderPagina()
      const user = userEvent.setup()
      const botones = await screen.findAllByRole("button", { name: "Levantar bloqueo" })
      expect(botones).toHaveLength(2)
      await user.click(botones[0])
      expect(
        screen.getAllByRole("button", { name: "Confirmar cancelación" })
      ).toHaveLength(1)
      expect(screen.getByText(/Se liberan 2 equipos/)).toBeInTheDocument()
      await user.click(screen.getByRole("button", { name: "Confirmar cancelación" }))
      await waitFor(() => expect(reservasApi.levantarBloqueo).toHaveBeenCalledTimes(1))
      expect(reservasApi.levantarBloqueo).toHaveBeenCalledWith("operacion-admin-1", "")
      expect(reservasApi.cancelarReserva).not.toHaveBeenCalled()
    })

    it("refresca tras un fallo y permite reintentar la misma operación completa", async () => {
      let levantado = false
      vi.mocked(reservasApi.listarReservas).mockImplementation(async () =>
        paginada(levantado ? [] : [bloqueo("b1", 1), bloqueo("b2", 2)])
      )
      vi.mocked(reservasApi.levantarBloqueo)
        .mockRejectedValueOnce(new ApiError(503, "No se pudo completar el levantamiento"))
        .mockImplementationOnce(async () => {
          levantado = true
          return {
            bloqueoOperacionId: "operacion-admin-1",
            reservasCanceladas: 2,
            reservasYaCanceladas: 0,
            reservasNoVigentes: 0,
          }
        })
      const user = userEvent.setup()
      renderPagina()
      await user.click(await screen.findByRole("button", { name: "Levantar bloqueo" }))
      await user.click(screen.getByRole("button", { name: "Confirmar cancelación" }))
      await screen.findByText(/No se pudo completar el levantamiento/)
      await waitFor(() => expect(reservasApi.listarReservas).toHaveBeenCalledTimes(2))
      await waitFor(() =>
        expect(
          screen.getByRole("button", { name: "Confirmar cancelación" })
        ).toBeEnabled()
      )
      await user.click(screen.getByRole("button", { name: "Confirmar cancelación" }))
      await waitFor(() =>
        expect(
          screen.queryByRole("button", { name: "Confirmar cancelación" })
        ).not.toBeInTheDocument()
      )
      expect(reservasApi.levantarBloqueo).toHaveBeenCalledTimes(2)
      expect(vi.mocked(reservasApi.levantarBloqueo).mock.calls).toEqual([
        ["operacion-admin-1", ""],
        ["operacion-admin-1", ""],
      ])
      expect(reservasApi.cancelarReserva).not.toHaveBeenCalled()
    })

    it("reconcilia una respuesta perdida con el estado ya confirmado en el servidor", async () => {
      let levantado = false
      vi.mocked(reservasApi.listarReservas).mockImplementation(async () =>
        paginada(levantado ? [] : [bloqueo("b1", 1), bloqueo("b2", 2)])
      )
      vi.mocked(reservasApi.levantarBloqueo).mockImplementationOnce(async () => {
        levantado = true
        throw new ApiError(503, "No se recibió la respuesta")
      })
      const user = userEvent.setup()
      renderPagina()
      await user.click(await screen.findByRole("button", { name: "Levantar bloqueo" }))
      await user.click(screen.getByRole("button", { name: "Confirmar cancelación" }))
      await waitFor(() =>
        expect(
          screen.queryByRole("button", { name: "Confirmar cancelación" })
        ).not.toBeInTheDocument()
      )
      expect(reservasApi.listarReservas).toHaveBeenCalledTimes(2)
      expect(reservasApi.levantarBloqueo).toHaveBeenCalledTimes(1)
      expect(reservasApi.cancelarReserva).not.toHaveBeenCalled()
    })

    // Dos bloqueos distintos —otro horario— son dos tarjetas.
    it("no junta bloqueos de franjas distintas", async () => {
      vi.mocked(reservasApi.listarReservas).mockResolvedValue(
        paginada([
          bloqueo("b1", 1),
          {
            ...bloqueo("b2", 2),
            bloqueoOperacionId: "operacion-admin-2",
            horaInicio: "10:00",
            horaFin: "12:00",
          },
        ])
      )
      renderPagina()

      expect(await screen.findAllByText(/Jornada docente · 1 equipo/)).toHaveLength(2)
    })
  })

  it("explica un fallo del listado y ofrece reintentar", async () => {
    vi.mocked(reservasApi.listarReservas).mockRejectedValue(
      new ApiError(401, "token inválido o expirado")
    )
    renderPagina()

    expect(await screen.findByText(/No pudimos cargar las reservas/)).toBeInTheDocument()
  })

  /** El proyector se reserva pero no está en ningún carro. */
  it("nombra por su nombre lo que no está en ningún carro", async () => {
    vi.mocked(reservasApi.listarReservas).mockResolvedValue(
      paginada([
        reserva({
          id: "r1",
          equipoId: "eq1",
          etiqueta: "Proyector Epson",
          identificador: 0,
          carroNombre: "",
        }),
      ])
    )
    renderPagina()

    expect(await screen.findByText("Proyector Epson")).toBeInTheDocument()
    expect(screen.queryByText(/PC 0/)).not.toBeInTheDocument()
  })
})
