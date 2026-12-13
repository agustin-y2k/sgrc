import { useEffect, useState } from "react"
import { Link } from "react-router"
import { Button } from "@/components/ui/button"
import { useAuth } from "@/features/auth/AuthContext"
import { mensajeErrorPasskey, verificarPasskey } from "@/features/auth/mfa-api"
import { registrarManejadorMFARequerida } from "@/lib/api-client"

/** Mantiene el formulario abierto: la persona confirma la acción nuevamente. */
export function VerificacionReciente() {
  const { user } = useAuth()
  return user?.mfa?.requerida ? <AvisoVerificacionReciente /> : null
}

function AvisoVerificacionReciente() {
  const { refetchUser } = useAuth()
  const [visible, setVisible] = useState(false)
  const [ocupado, setOcupado] = useState(false)
  const [verificada, setVerificada] = useState(false)
  const [error, setError] = useState<string | null>(null)
  useEffect(
    () =>
      registrarManejadorMFARequerida(() => {
        setVisible(true)
        setVerificada(false)
        setError(null)
      }),
    []
  )
  if (!visible) return null
  async function verificar() {
    setOcupado(true)
    setError(null)
    try {
      await verificarPasskey()
      await refetchUser()
      setVerificada(true)
    } catch (err) {
      setError(mensajeErrorPasskey(err))
    } finally {
      setOcupado(false)
    }
  }
  return (
    <aside
      role="alert"
      className="bg-background fixed inset-x-4 bottom-4 z-50 mx-auto grid max-w-xl gap-3 rounded-xl border p-4 shadow-lg"
    >
      <p className="text-sm">
        {verificada
          ? "Identidad verificada. Volvé a confirmar la acción que querías realizar."
          : "Verificá tu identidad para completar esta acción."}
      </p>
      {error && <p className="text-destructive text-sm">{error}</p>}
      <div className="flex flex-wrap gap-2">
        {!verificada && (
          <Button
            className="min-h-11"
            disabled={ocupado}
            onClick={() => void verificar()}
          >
            {ocupado ? "Verificando…" : "Verificar identidad"}
          </Button>
        )}
        <Button
          variant="outline"
          className="min-h-11"
          disabled={ocupado}
          onClick={() => setVisible(false)}
        >
          Cerrar
        </Button>
        {error && (
          <Link
            to="/verificar-identidad?volver=/perfil"
            className="py-3 text-sm underline"
          >
            Recuperar acceso
          </Link>
        )}
      </div>
    </aside>
  )
}
