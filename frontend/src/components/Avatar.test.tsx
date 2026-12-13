import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { render, screen, waitFor } from "@testing-library/react"

import { Avatar } from "@/components/Avatar"
import { setToken, clearToken } from "@/lib/token-store"

function renderAvatar(props: Partial<Parameters<typeof Avatar>[0]> = {}) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  // El avatar es decorativo —aria-hidden, alt vacío— así que no expone rol y
  // hay que buscarlo por el DOM.
  return render(
    <QueryClientProvider client={queryClient}>
      <Avatar usuarioId="u1" nombre="Ada" apellido="Lovelace" {...props} />
    </QueryClientProvider>
  )
}

describe("Avatar", () => {
  const fetchOriginal = globalThis.fetch

  beforeEach(() => {
    clearToken()
    // jsdom no implementa createObjectURL.
    globalThis.URL.createObjectURL = vi.fn(() => "blob:la-foto")
    globalThis.URL.revokeObjectURL = vi.fn()
  })

  afterEach(() => {
    globalThis.fetch = fetchOriginal
    clearToken()
  })

  // El bug que esto fija: la foto se pedía con un <img src> pelado, y una
  // etiqueta <img> no manda ningún header. Como el token vive en
  // localStorage, el pedido llegaba sin autenticar a una ruta que exige
  // estarlo: TODA foto daba 401 y nadie lo notaba, porque caer a las
  // iniciales se ve intencional.
  it("pide la foto con la cookie y sin exponer una credencial en headers", async () => {
    setToken("un-token")
    const espia: ReturnType<typeof vi.fn<typeof fetch>> = vi.fn(async () =>
      // Response es de Node; el Blob de jsdom carece de stream(). El payload
      // binario evita mezclar ambos realms y Response.blob() genera el Blob.
      Promise.resolve(new Response(new Uint8Array([120]), { status: 200 }))
    )
    globalThis.fetch = espia

    const { container } = renderAvatar()

    await waitFor(() => expect(espia).toHaveBeenCalled())
    const llamada = espia.mock.calls[0]
    expect(llamada).toBeDefined()
    const [url, opciones] = llamada!
    expect(String(url)).toContain("/api/auth/usuarios/u1/foto")
    expect(new Headers(opciones?.headers).get("Authorization")).toBeNull()
    expect(opciones?.credentials).toBe("include")
    expect(new Headers(opciones?.headers).get("X-SGRC-Client")).toBe("browser")
    // Y el token NO viaja en la URL: nginx registra la ruta completa en su
    // log de acceso, así que ahí quedaría un JWT escrito en disco.
    expect(String(url)).not.toContain("un-token")

    await waitFor(() =>
      expect(container.querySelector("img")).toHaveAttribute("src", "blob:la-foto")
    )
  })

  // Que alguien no tenga foto es el caso más común, no un error.
  it("sin foto dibuja las iniciales", async () => {
    setToken("un-token")
    globalThis.fetch = (async () =>
      new Response("", { status: 404 })) as unknown as typeof fetch

    const { container } = renderAvatar()

    expect(await screen.findByText("AL")).toBeInTheDocument()
    expect(container.querySelector("img")).toBeNull()
  })

  /**
   * "Sin foto" es una RESPUESTA y por eso se cachea. Mientras el 404 se
   * traducía a una excepción, react-query lo trataba como consulta fallida —y
   * `staleTime` no aplica a una que falló, así que la reintentaba en cada
   * montaje—: había un 404 por cada navegación, para siempre y para la mayoría
   * de la gente, que no sube foto.
   */
  it("no vuelve a pedir la foto de quien no tiene, al remontarse", async () => {
    setToken("un-token")
    const espia: ReturnType<typeof vi.fn<typeof fetch>> = vi.fn(
      async () => new Response("", { status: 404 })
    )
    globalThis.fetch = espia

    // Un solo QueryClient para los dos montajes, como al navegar entre
    // pantallas: el avatar se desmonta y se vuelve a montar.
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    const avatar = (
      <QueryClientProvider client={queryClient}>
        <Avatar usuarioId="u1" nombre="Ada" apellido="Lovelace" />
      </QueryClientProvider>
    )

    const primera = render(avatar)
    expect(await screen.findByText("AL")).toBeInTheDocument()
    await waitFor(() => expect(espia).toHaveBeenCalledTimes(1))
    primera.unmount()

    render(avatar)
    expect(await screen.findByText("AL")).toBeInTheDocument()
    expect(espia).toHaveBeenCalledTimes(1)
  })

  // Cuando la pantalla ya sabe que no hay foto, ni se pide.
  it("con tieneFoto en false no consulta nada", async () => {
    const espia: ReturnType<typeof vi.fn<typeof fetch>> = vi.fn()
    globalThis.fetch = espia

    renderAvatar({ tieneFoto: false })

    expect(screen.getByText("AL")).toBeInTheDocument()
    expect(espia).not.toHaveBeenCalled()
  })
})
