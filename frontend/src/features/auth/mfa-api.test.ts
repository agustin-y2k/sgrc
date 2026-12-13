import { apiFetch } from "@/lib/api-client"
import { getToken, setToken } from "@/lib/token-store"
import { registrarPasskey, verificarPasskey } from "@/features/auth/mfa-api"

vi.mock("@/lib/api-client", () => ({ apiFetch: vi.fn() }))

const buffer = () => new Uint8Array([1, 2, 3]).buffer
const descriptorOriginal = Object.getOwnPropertyDescriptor(navigator, "credentials")
const seguroOriginal = Object.getOwnPropertyDescriptor(window, "isSecureContext")

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  setToken("csrf.anterior")
  Object.defineProperty(window, "isSecureContext", { value: true, configurable: true })
})
afterEach(() => {
  if (descriptorOriginal)
    Object.defineProperty(navigator, "credentials", descriptorOriginal)
  else Reflect.deleteProperty(navigator, "credentials")
  if (seguroOriginal) Object.defineProperty(window, "isSecureContext", seguroOriginal)
  else Reflect.deleteProperty(window, "isSecureContext")
})

function credencial(registro: boolean) {
  return {
    id: "AQID",
    rawId: buffer(),
    type: "public-key",
    getClientExtensionResults: () => ({}),
    response: registro
      ? {
          clientDataJSON: buffer(),
          attestationObject: buffer(),
          getTransports: () => ["internal"],
        }
      : {
          clientDataJSON: buffer(),
          authenticatorData: buffer(),
          signature: buffer(),
          userHandle: buffer(),
        },
  }
}

it("convierte las opciones WebAuthn y conserva únicamente el token CSRF", async () => {
  const crear = vi.fn().mockResolvedValue(credencial(true))
  Object.defineProperty(navigator, "credentials", {
    value: { create: crear, get: vi.fn() },
    configurable: true,
  })
  vi.mocked(apiFetch)
    .mockResolvedValueOnce({
      id: "desafio",
      opciones: {
        publicKey: {
          challenge: "AQID",
          rp: { id: "localhost", name: "SGRC" },
          user: { id: "AQID", name: "Ada", displayName: "Ada" },
          pubKeyCredParams: [{ type: "public-key", alg: -7 }],
          userVerification: "required",
        },
      },
    })
    .mockResolvedValueOnce({
      token: "csrf.nuevo",
      codigosRecuperacion: ["rc1.no-persistir"],
    })
  expect(await registrarPasskey("Celular personal")).toEqual(["rc1.no-persistir"])
  expect(crear.mock.calls[0][0].publicKey.challenge).toEqual(buffer())
  expect(getToken()).toBe("csrf.nuevo")
  const guardado = Array.from({ length: localStorage.length }, (_, i) =>
    localStorage.getItem(localStorage.key(i)!)
  ).join(" ")
  expect(guardado).not.toContain("rc1.no-persistir")
  expect(apiFetch).toHaveBeenLastCalledWith(
    "/api/auth/mfa/registro/fin",
    expect.objectContaining({
      method: "POST",
      body: expect.objectContaining({ desafioId: "desafio", nombre: "Celular personal" }),
      cache: "no-store",
    })
  )
})

it("no persiste una credencial bearer si el servidor responde con transporte incorrecto", async () => {
  Object.defineProperty(navigator, "credentials", {
    value: { create: vi.fn(), get: vi.fn().mockResolvedValue(credencial(false)) },
    configurable: true,
  })
  vi.mocked(apiFetch)
    .mockResolvedValueOnce({
      id: "desafio",
      opciones: {
        publicKey: {
          challenge: "AQID",
          allowCredentials: [{ id: "AQID", type: "public-key" }],
        },
      },
    })
    .mockResolvedValueOnce({ token: "s1.credencial-que-no-debe-guardarse" })
  await expect(verificarPasskey()).rejects.toThrow("No se pudo actualizar la sesión")
  expect(getToken()).toBe("csrf.anterior")
})

it("cancelar el diálogo del dispositivo no modifica la sesión", async () => {
  Object.defineProperty(navigator, "credentials", {
    value: {
      create: vi.fn(),
      get: vi.fn().mockRejectedValue(new DOMException("cancelado", "NotAllowedError")),
    },
    configurable: true,
  })
  vi.mocked(apiFetch).mockResolvedValueOnce({
    id: "desafio",
    opciones: { publicKey: { challenge: "AQID" } },
  })
  await expect(verificarPasskey()).rejects.toThrow()
  expect(getToken()).toBe("csrf.anterior")
  expect(apiFetch).toHaveBeenCalledTimes(1)
})
