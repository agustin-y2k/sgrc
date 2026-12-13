import { useEffect, useState } from "react"
import { Link, Navigate, useNavigate, useSearchParams } from "react-router"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { useAuth } from "@/features/auth/AuthContext"
import { CodigosRecuperacion } from "@/features/auth/CodigosRecuperacion"
import {
  mensajeErrorPasskey,
  recuperarMFA,
  registrarPasskey,
  verificarPasskey,
} from "@/features/auth/mfa-api"

export const RUTA_VERIFICAR_IDENTIDAD = "/verificar-identidad"

function rutaDeVuelta(valor: string | null): string {
  if (!valor) return "/"
  try {
    const url = new URL(valor, window.location.origin)
    return url.origin === window.location.origin &&
      url.pathname.toLowerCase() !== RUTA_VERIFICAR_IDENTIDAD
      ? `${url.pathname}${url.search}${url.hash}`
      : "/"
  } catch {
    return "/"
  }
}

export function VerificarIdentidadPage() {
  const { user, logout, refetchUser } = useAuth()
  const navegar = useNavigate()
  const [parametros] = useSearchParams()
  const agregar = parametros.get("registro") === "1"
  const vuelta = rutaDeVuelta(parametros.get("volver"))
  const [nombre, setNombre] = useState("Llave personal")
  const [codigo, setCodigo] = useState("")
  const [error, setError] = useState<string | null>(null)
  const [ocupado, setOcupado] = useState(false)
  const [codigos, setCodigos] = useState<string[]>([])
  const [registroSolicitado, setRegistroSolicitado] = useState(false)

  useEffect(() => {
    if (!codigos.length) return
    const confirmarSalida = (evento: BeforeUnloadEvent) => {
      evento.preventDefault()
      evento.returnValue = ""
    }
    window.addEventListener("beforeunload", confirmarSalida)
    return () => window.removeEventListener("beforeunload", confirmarSalida)
  }, [codigos.length])

  if (!user) return null
  if (user.mfa && !user.mfa.requerida) return <Navigate to="/perfil" replace />

  const registrar =
    !user.mfa?.configurada ||
    user.mfa.recuperacion ||
    registroSolicitado ||
    (agregar && user.mfa.reciente)
  async function ejecutar(accion: () => Promise<void>) {
    setError(null)
    setOcupado(true)
    try {
      await accion()
    } catch (err) {
      setError(mensajeErrorPasskey(err))
    } finally {
      setOcupado(false)
    }
  }
  async function continuar() {
    await refetchUser()
    navegar(vuelta, { replace: true })
  }
  async function verificar() {
    await verificarPasskey()
    await refetchUser()
    if (agregar) setRegistroSolicitado(true)
    else navegar(vuelta, { replace: true })
  }
  async function inscribir() {
    const nuevos = await registrarPasskey(nombre)
    if (nuevos.length) setCodigos(nuevos)
    else await continuar()
  }
  async function recuperar() {
    await recuperarMFA(codigo)
    setCodigo("")
    await refetchUser()
    setRegistroSolicitado(true)
  }

  return (
    <main className="mx-auto grid min-h-svh max-w-xl content-center gap-4 p-4">
      {error && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      {codigos.length > 0 ? (
        <CodigosRecuperacion
          codigos={codigos}
          ocupado={ocupado}
          onContinuar={() => void ejecutar(continuar)}
        />
      ) : (
        <Card>
          <CardHeader>
            <CardTitle>
              {registrar ? "Configurá tu llave de acceso" : "Verificá tu identidad"}
            </CardTitle>
          </CardHeader>
          <CardContent className="grid gap-4">
            <p className="text-sm">
              {registrar
                ? "Usá la biometría o el PIN de tu celular, computadora o llave de seguridad para proteger tu acceso."
                : "Confirmá tu identidad con el celular, computadora o llave de seguridad que registraste."}
            </p>
            {user.mfa?.recuperacion && (
              <p role="status" className="text-sm">
                El acceso está restringido hasta que registres una llave de reemplazo.
              </p>
            )}
            {registrar ? (
              <>
                <Label htmlFor="nombre-passkey">Nombre para reconocer tu llave</Label>
                <Input
                  id="nombre-passkey"
                  value={nombre}
                  maxLength={100}
                  onChange={(e) => setNombre(e.target.value)}
                  disabled={ocupado}
                />
                <Button
                  disabled={ocupado || !nombre.trim()}
                  onClick={() => void ejecutar(inscribir)}
                >
                  {ocupado ? "Registrando…" : "Registrar llave de acceso"}
                </Button>
                {user.mfa?.configurada && !user.mfa.recuperacion && (
                  <Button
                    variant="outline"
                    disabled={ocupado}
                    onClick={() => void ejecutar(verificar)}
                  >
                    Verificar primero con una llave existente
                  </Button>
                )}
              </>
            ) : (
              <>
                <Button disabled={ocupado} onClick={() => void ejecutar(verificar)}>
                  {ocupado ? "Verificando…" : "Verificar con mi llave de acceso"}
                </Button>
                <details>
                  <summary className="min-h-11 cursor-pointer py-3 text-sm">
                    Perdí mi llave de acceso
                  </summary>
                  <div className="grid gap-3 pt-2">
                    <Label htmlFor="codigo-recuperacion-mfa">
                      Código de recuperación
                    </Label>
                    <Input
                      id="codigo-recuperacion-mfa"
                      value={codigo}
                      onChange={(e) => setCodigo(e.target.value)}
                      autoComplete="off"
                      spellCheck={false}
                      disabled={ocupado}
                    />
                    <Button
                      variant="outline"
                      disabled={ocupado || !codigo.trim()}
                      onClick={() => void ejecutar(recuperar)}
                    >
                      Recuperar acceso y registrar otra llave
                    </Button>
                  </div>
                </details>
              </>
            )}
            <Button
              variant="ghost"
              disabled={ocupado}
              onClick={() =>
                void ejecutar(async () => {
                  await logout()
                  navegar("/login", { replace: true })
                })
              }
            >
              Cerrar sesión
            </Button>
            {user.mfa?.verificada && (
              <Link to="/perfil" className="text-sm underline">
                Volver a mi perfil
              </Link>
            )}
          </CardContent>
        </Card>
      )}
    </main>
  )
}
