import { randomBytes } from "node:crypto"

// Mismos límites de privilegio que producción para guías/regresión. Los
// secretos se generan en memoria y sólo se escriben en el directorio temporal.
export function configurarBaseAislada(datos, imagen) {
  const owner = "sgrc_owner", migrator = "sgrc_migrator", app = "sgrc_runtime"
  const passwordMigrator = randomBytes(32).toString("hex")
  const passwordApp = randomBytes(32).toString("hex")
  const conexion = {
    POSTGRES_HOST: datos.POSTGRES_HOST,
    POSTGRES_PORT: datos.POSTGRES_PORT,
    POSTGRES_DB: datos.POSTGRES_DB,
    POSTGRES_SSLMODE: "disable",
  }
  const { SEED_ADMIN_EMAIL, SEED_ADMIN_PASSWORD, ...runtime } = datos
  Object.assign(runtime, conexion, { POSTGRES_USER: app, POSTGRES_PASSWORD: passwordApp, AUDIT_CORRELATION_SECRET: randomBytes(32).toString("hex") })
  return {
    runtime,
    pasos: {
      "db-admin": {
        image: imagen, command: ["db", "provision"], restart: "no",
        environment: {
          ...conexion, POSTGRES_USER: datos.POSTGRES_USER, POSTGRES_PASSWORD: datos.POSTGRES_PASSWORD,
          DB_OWNER_ROLE: owner, DB_MIGRATOR_USER: migrator, DB_MIGRATOR_PASSWORD: passwordMigrator,
          DB_APP_USER: app, DB_APP_PASSWORD: passwordApp,
        },
        depends_on: { postgres: { condition: "service_healthy" } },
      },
      migrate: {
        image: imagen, command: ["migrate", "up"], restart: "no",
        environment: {
          ...conexion, POSTGRES_USER: migrator, POSTGRES_PASSWORD: passwordMigrator,
          DB_OWNER_ROLE: owner, DB_APP_USER: app,
        },
        depends_on: { "db-admin": { condition: "service_completed_successfully" } },
      },
      "bootstrap-admin": {
        image: imagen, command: ["bootstrap-admin"], restart: "no",
        environment: { ...conexion, POSTGRES_USER: app, POSTGRES_PASSWORD: passwordApp, SEED_ADMIN_EMAIL, SEED_ADMIN_PASSWORD },
        depends_on: { migrate: { condition: "service_completed_successfully" } },
      },
    },
  }
}
