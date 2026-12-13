import { useState } from "react"
import { Link } from "react-router"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { useAuth } from "@/features/auth/AuthContext"
import { CodigosRecuperacion } from "@/features/auth/CodigosRecuperacion"
import {
  eliminarPasskey,
  mensajeErrorPasskey,
  renovarCodigosMFA,
} from "@/features/auth/mfa-api"

export function MisLlavesDeAcceso() {
  const { user, refetchUser } = useAuth()
  const [error, setError] = useState<string | null>(null)
  const [ocupado, setOcupado] = useState(false)
  const [codigos, setCodigos] = useState<string[]>([])
  if (!user?.mfa?.requerida) return null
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
  return (
    <>
      {codigos.length > 0 && (
        <CodigosRecuperacion codigos={codigos} onContinuar={() => setCodigos([])} />
      )}
      <Card>
        <CardHeader>
          <CardTitle>Llaves de acceso</CardTitle>
        </CardHeader>
        <CardContent className="grid gap-4">
          {error && (
            <p role="alert" className="text-destructive text-sm">
              {error}
            </p>
          )}
          <p className="text-sm">
            Podés registrar más de una llave para conservar acceso si perdés un
            dispositivo.
          </p>
          {user.mfa.credenciales.map((llave) => (
            <div
              key={llave.id}
              className="flex flex-wrap items-center justify-between gap-3 border-b pb-3"
            >
              <div className="text-sm">
                <p className="font-medium">{llave.nombre}</p>
                <p>Registrada: {new Date(llave.creadaEn).toLocaleDateString("es-AR")}</p>
              </div>
              <Button
                variant="outline"
                disabled={ocupado || user.mfa!.credenciales.length <= 1}
                onClick={() =>
                  void ejecutar(async () => {
                    await eliminarPasskey(llave.id)
                    await refetchUser()
                  })
                }
              >
                Eliminar {llave.nombre}
              </Button>
            </div>
          ))}
          <Link
            to="/verificar-identidad?registro=1&volver=/perfil"
            className="text-sm underline"
          >
            Agregar una llave de acceso
          </Link>
          <p className="text-muted-foreground text-sm">
            Al eliminar una llave o renovar tus códigos se cierran tus otras sesiones.
            Renovar códigos invalida los anteriores.
          </p>
          <Button
            variant="outline"
            disabled={ocupado}
            onClick={() =>
              void ejecutar(async () => {
                const respuesta = await renovarCodigosMFA()
                setCodigos(respuesta.codigosRecuperacion)
              })
            }
          >
            Renovar códigos de recuperación
          </Button>
        </CardContent>
      </Card>
    </>
  )
}
