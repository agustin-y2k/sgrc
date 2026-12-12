import { useState } from "react"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"

export function CodigosRecuperacion({
  codigos,
  onContinuar,
  ocupado = false,
}: {
  codigos: string[]
  onContinuar: () => void
  ocupado?: boolean
}) {
  const [guardados, setGuardados] = useState(false)
  return (
    <Card>
      <CardHeader>
        <CardTitle>Guardá tus códigos de recuperación</CardTitle>
      </CardHeader>
      <CardContent className="grid gap-4">
        <p className="text-sm">
          Cada código se puede usar una sola vez si perdés tu llave. Guardalos en un lugar
          seguro fuera de este equipo.
        </p>
        <ul
          className="grid gap-2 rounded-lg border p-3"
          aria-label="Códigos de recuperación"
        >
          {codigos.map((codigo) => (
            <li key={codigo}>
              <code className="break-all select-all">{codigo}</code>
            </li>
          ))}
        </ul>
        <label className="flex min-h-11 items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={guardados}
            onChange={(e) => setGuardados(e.target.checked)}
          />
          Guardé mis códigos en un lugar seguro
        </label>
        <Button disabled={!guardados || ocupado} onClick={onContinuar}>
          Continuar
        </Button>
      </CardContent>
    </Card>
  )
}
