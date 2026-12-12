import { useEffect, useState } from "react"
import { useMutation } from "@tanstack/react-query"
import { Button } from "@/components/ui/button"
import { Select } from "@/components/ui/select"
import { ETIQUETA_ROL, type Rol, type Usuario } from "@/features/auth/types"
import * as adminApi from "@/features/admin/api"
import { getErrorMessage } from "@/lib/api-client"

export function SelectorPerfil({
  usuario,
  disabled,
  onInicio,
  onFin,
  onGuardado,
}: {
  usuario: Usuario
  disabled: boolean
  onInicio: () => void
  onFin: () => void
  onGuardado: () => Promise<unknown> | void
}) {
  const [rol, setRol] = useState<Rol>(usuario.rol)
  const [confirmando, setConfirmando] = useState(false)
  useEffect(() => {
    setRol(usuario.rol)
    setConfirmando(false)
  }, [usuario.rol])
  const guardar = useMutation({
    mutationFn: () => adminApi.asignarPerfil(usuario.id, rol),
    onMutate: onInicio,
    onSuccess: async () => {
      setConfirmando(false)
      await onGuardado()
    },
    onSettled: onFin,
  })
  return (
    <div className="grid gap-2 rounded-lg border p-3">
      <label htmlFor={`perfil-${usuario.id}`} className="text-sm font-medium">
        Perfil de {usuario.nombre} {usuario.apellido}
      </label>
      <div className="flex flex-wrap gap-2">
        <Select
          id={`perfil-${usuario.id}`}
          value={rol}
          disabled={disabled || guardar.isPending}
          onChange={(e) => {
            setRol(e.target.value as Rol)
            setConfirmando(false)
            guardar.reset()
          }}
        >
          {(Object.keys(ETIQUETA_ROL) as Rol[]).map((r) => (
            <option key={r} value={r}>
              {ETIQUETA_ROL[r]}
            </option>
          ))}
        </Select>
        {!confirmando && (
          <Button
            variant="outline"
            disabled={disabled || rol === usuario.rol}
            onClick={() => setConfirmando(true)}
          >
            Cambiar perfil
          </Button>
        )}
      </div>
      {confirmando && (
        <>
          <p className="text-sm">
            Asignar el perfil {ETIQUETA_ROL[rol]} cierra las sesiones de esta persona. Se
            conservan sus datos e historial; tendrá que volver a ingresar.
          </p>
          <div className="flex gap-2">
            <Button
              disabled={disabled || guardar.isPending}
              onClick={() => guardar.mutate()}
            >
              Confirmar perfil
            </Button>
            <Button
              variant="outline"
              disabled={guardar.isPending}
              onClick={() => setConfirmando(false)}
            >
              Cancelar
            </Button>
          </div>
        </>
      )}
      {guardar.error && (
        <p role="alert" className="text-destructive text-sm">
          {getErrorMessage(guardar.error)}
        </p>
      )}
    </div>
  )
}
