import { Navigate, Outlet } from "react-router"

import { useAuth } from "@/features/auth/AuthContext"
import { tienePermiso, type Permiso } from "@/features/auth/permisos"

// Se usa anidado dentro de <ProtectedRoute> — asume que ya hay un user.
export function AdminRoute({ permiso }: { permiso?: Permiso }) {
  const { user } = useAuth()

  if (permiso ? !tienePermiso(user, permiso) : user?.rol !== "ADMIN") {
    return <Navigate to="/" replace />
  }

  return <Outlet />
}
