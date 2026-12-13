import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { apiFetch, getErrorMessage } from "@/lib/api-client"

type Sesion = {
  id: string
  creadaEn: string
  ultimoUso: string
  venceEn: string
  actual: boolean
}

export function MisSesiones() {
  const consultas = useQueryClient()
  const sesiones = useQuery({
    queryKey: ["mis-sesiones"],
    queryFn: () => apiFetch<{ data: Sesion[] }>("/api/auth/sesiones"),
  })
  const cerrar = useMutation({
    mutationFn: (id: string) =>
      apiFetch<void>(`/api/auth/sesiones/${id}`, { method: "DELETE" }),
    onSuccess: () => consultas.invalidateQueries({ queryKey: ["mis-sesiones"] }),
  })
  const fecha = (valor: string) =>
    new Intl.DateTimeFormat("es-AR", {
      dateStyle: "short",
      timeStyle: "short",
    }).format(new Date(valor))

  return (
    <Card>
      <CardHeader>
        <CardTitle>Sesiones abiertas</CardTitle>
      </CardHeader>
      <CardContent className="grid gap-3">
        {sesiones.isPending && <p role="status">Consultando sesiones…</p>}
        {(sesiones.error || cerrar.error) && (
          <p role="alert">{getErrorMessage(sesiones.error || cerrar.error)}</p>
        )}
        {sesiones.data?.data.map((sesion) => (
          <div
            key={sesion.id}
            className="flex flex-wrap items-center justify-between gap-3 border-b pb-3"
          >
            <div className="text-sm">
              <p>{sesion.actual ? "Esta sesión" : "Otra sesión"}</p>
              <p>Iniciada: {fecha(sesion.creadaEn)}</p>
              <p>Último uso: {fecha(sesion.ultimoUso)}</p>
            </div>
            {!sesion.actual && (
              <Button
                variant="outline"
                disabled={cerrar.isPending}
                onClick={() => cerrar.mutate(sesion.id)}
              >
                Cerrar sesión
              </Button>
            )}
          </div>
        ))}
      </CardContent>
    </Card>
  )
}
