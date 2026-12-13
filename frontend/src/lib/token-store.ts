// El token legible por JavaScript es sólo una protección CSRF. La credencial
// de autenticación vive en una cookie HttpOnly y nunca se guarda aquí.
export const TOKEN_KEY = "sgrc_csrf"

export function getToken(): string | null {
  localStorage.removeItem("sgrc_token") // Descarta JWT de versiones anteriores.
  return localStorage.getItem(TOKEN_KEY)
}

export function setToken(token: string): void {
  localStorage.setItem(TOKEN_KEY, token)
}

export function clearToken(): void {
  localStorage.removeItem(TOKEN_KEY)
}
