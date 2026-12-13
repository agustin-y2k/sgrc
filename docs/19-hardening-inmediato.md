# Hardening inmediato: instalación y transición

Esta versión introduce las migraciones **036 y 037** y cambia el contrato de autenticación del navegador. Una instalación anterior requiere el procedimiento de transición; reiniciar el contenedor no prepara los roles nuevos. No se modifican las migraciones históricas.

La etapa posterior agrega 038–040 y MFA obligatorio para perfiles privilegiados: aplicar también [acceso por tarea y passkeys](20-acceso-por-tarea-y-passkeys.md) antes de publicar la versión combinada.

## Cambios implementados

- PostgreSQL tiene identidades separadas de administración, propiedad del esquema, migración y ejecución. La API comprueba el esquema y los privilegios antes de atender; no ejecuta DDL ni crea el administrador inicial.
- Las migraciones se ejecutan en un proceso separado. Se serializan y aplican los permisos al esquema resultante. No se entregan sus credenciales a la API.
- Las sesiones son credenciales opacas, con sólo su hash en la base, revocación individual, inactividad y límite absoluto. Los JWT que aún utiliza internamente el servicio de autenticación no son credenciales aceptadas por el servidor HTTP de producción.
- El navegador recibe una cookie HttpOnly y un token CSRF legible. No guarda una credencial de autenticación en localStorage. El cliente elimina `sgrc_token` de versiones anteriores y usa `sgrc_csrf` únicamente para protección CSRF y coordinación entre pestañas.
- El logout espera confirmación del servidor. Si hay un fallo de red, informa que no pudo cerrar la sesión; no presenta un cierre local como revocación confirmada.
- Las cuentas administrativas de equipos pasan a `SOLO_ADMIN`. Dominio, servicio y CHECK de PostgreSQL impiden publicarlas de nuevo. No se borran contraseñas ni se cambian automáticamente en el sistema operativo.
- El cifrado incorpora versión y clave identificada; las nuevas credenciales se vinculan criptográficamente a cuenta/equipo y los eventos a tipo/clase. Se leen los formatos anteriores y se admiten claves anteriores de lectura.
- El administrador inicial se crea con una operación explícita. El bootstrap no reactiva cuentas ni sobrescribe usuarios de una base existente; rechaza contraseñas de ejemplo.

## Roles y configuración

| Variable | Uso |
|---|---|
| `POSTGRES_USER`, `POSTGRES_PASSWORD` | Administración del PostgreSQL local y operación explícita de aprovisionamiento. Se conservan los valores anteriores para no perder acceso al clúster existente. No llegan a la API. |
| `DB_OWNER_ROLE` | Propietario del esquema sin login, por ejemplo `sgrc_owner`. |
| `DB_MIGRATOR_USER`, `DB_MIGRATOR_PASSWORD` | Login que puede asumir el propietario durante migraciones. |
| `DB_APP_USER`, `DB_APP_PASSWORD` | Login sin membresías, ownership, DDL ni permisos de actualización/borrado de auditoría. |
| `APP_DATABASE_URL` | Opcional: conexión de ejecución a otro servidor/proveedor; Compose la entrega como `DATABASE_URL` sólo a la API y al bootstrap. |
| `MIGRATION_DATABASE_URL` | Opcional: conexión propia del migrador. Usar un endpoint directo o con sesión persistente para `SET ROLE` y el bloqueo de migraciones. |
| `ADMIN_DATABASE_URL` | Opcional: administración externa, sólo para el servicio `db-admin`. |
| `POSTGRES_SSLMODE`, `POSTGRES_SSLROOTCERT` | Transporte cuando se construye la conexión con variables individuales. El binario usa `verify-full` si no se indica otro modo. El Compose local declara explícitamente `disable` para su red del mismo host. |

Los nombres de los tres roles deben ser diferentes entre sí y del administrador. El aprovisionamiento pide secretos distintos de al menos 32 bytes para migrador y API. Generarlos con `openssl rand -base64 48` y guardarlos en la configuración privada, con permisos `0600`; no copiar valores reales a las plantillas públicas.

`db provision` crea roles, prepara las extensiones existentes del proyecto (`pgcrypto`, `btree_gist`) y restringe creación de objetos a través de PUBLIC. No baja silenciosamente privilegios de roles existentes: si un nombre ya corresponde a un rol elevado, usar un nombre nuevo. En un servicio administrado, quien prepara la base debe tener los permisos de roles, esquema y extensiones correspondientes, o el proveedor deberá prepararlos mediante su procedimiento. No se requieren APIs particulares de un proveedor.

`db adopt` transfiere únicamente objetos del esquema `public` de una base SGRC dedicada, dentro de una transacción. Comprueba los nombres de objetos contra las migraciones y rechaza tablas o funciones ajenas. No utiliza `REASSIGN OWNED`. Las secuencias ligadas a tablas cambian con su tabla. Si el esquema es compartido, separar primero la base o revisar una migración específica; no forzar la adopción.

La API rechaza un usuario con atributos elevados, membresías, ownership o permisos para crear objetos, modificar el historial de migraciones o actualizar/borrar/truncar auditoría. Aún puede insertar auditoría y operar las tablas de negocio: no equivale a protección contra una API completamente comprometida. La evidencia externa independiente pertenece a la siguiente etapa del diagnóstico.

## Transición de una instalación existente

Realizarla en una ventana de mantenimiento. Conservar una copia de datos, configuración y binarios/imágenes anteriores. Un rollback de código solo no es suficiente: el código anterior no lee el formato de cifrado nuevo ni implementa el contrato de sesiones nuevo.

1. Completar los `DB_*` nuevos en la configuración privada sin cambiar el usuario administrador del clúster ni las claves actuales de cifrado. No rotar `JWT_SECRET`, `OUTBOX_SECRET` o `CUENTAS_SECRET` en esta misma transición.
2. Sacar y verificar una copia recuperable con `make backup`. El archivo conserva datos personales: sus permisos privados no sustituyen cifrado ni almacenamiento protegido.
3. Detener escritores: `docker compose stop sgrc-app frontend`. Los procesos de fondo del SGRC viven en la API y quedan detenidos con ella.
4. Ejecutar `make db-provision` para crear los roles nuevos.
5. Ejecutar `make db-adopt` para transferir el esquema existente al propietario sin login.
6. Ejecutar `make migrate` para aplicar 036/037 y los permisos de ejecución. Cada comando debe terminar correctamente antes del siguiente.
7. Levantar con `docker compose up -d --build --force-recreate sgrc-app frontend` y verificar health, login, reserva, entrega, consulta de auditoría y logout. El servicio `migrate` puede volver a ejecutarse sin reaplicar migraciones ya registradas.
8. Todas las sesiones anteriores requieren un nuevo login. Comprobar en el despliegue real que la API usa el rol limitado y que no recibe credenciales de administración, migración o bootstrap.

No ejecutar `seed-admin` sobre una instalación que perdió todos sus administradores para intentar reactivarlos: se rechaza deliberadamente si ya existen usuarios. La recuperación de emergencia requiere identificar al responsable y usar un procedimiento separado, no una contraseña persistente de bootstrap.

Para una instalación **nueva**: completar configuración, `make db-provision`, `make migrate`, `make seed-admin` y luego `make run-prod` (o su variante con túnel). El bootstrap devuelve éxito sin modificar nada si ya hay un administrador activo; si no lo hay y existen usuarios, devuelve error sin reemplazarlos.

### Copia local

`make local-init` incorpora las variables nuevas faltantes en `.env.local` con secretos aleatorios y conserva las claves ya existentes. No modifica una base por sí mismo. Corregir permisos de otras copias privadas también cuando corresponda.

Sobre una copia local existente: hacer su backup usando el proyecto `sgrc-local`, detener sus escritores, y ejecutar, en orden:

```bash
make local-init
make local-db-provision
make local-db-adopt
make local-migrate
make local
```

Si la base local es nueva, omitir `local-db-adopt`, ejecutar `make local-seed-admin` después de migrar y luego `make local`. No usar `make backup` a secas para respaldar `sgrc-local`: ese target opera el proyecto Compose habitual; adaptar el comando con `-p sgrc-local --env-file .env.local` y sus overlays.

## Sesiones y clientes

| Cliente | Inicio y uso |
|---|---|
| Navegador | Envía `X-SGRC-Client: browser` y `credentials: include`. El JSON `token` contiene sólo el token CSRF, enviado como `X-CSRF-Token` en escrituras. La credencial permanece en la cookie HttpOnly. |
| Cliente API/CLI | Inicia sesión sin Origin, cookie ni marcador de navegador y usa el `token` opaco devuelto en `Authorization: Bearer ...`. También requiere registro de sesión vigente y admite logout/revocación. Nunca se acepta un JWT antiguo como sustituto. |

Una petición con Origin debe coincidir con `FRONTEND_ORIGIN`. Una escritura que utiliza la cookie o se identifica como navegador debe presentar ese origen. Las escrituras con cookie también necesitan CSRF, salvo los endpoints públicos de registro, login y recuperación, que igualmente comprueban origen y no conceden autorización mediante la cookie. Los clientes API sin cookies y con su credencial explícita no necesitan simular Origin.

Un login con Origin siempre recibe transporte de navegador, incluso si una interfaz anterior omite el marcador nuevo: no se publica una credencial bearer para que quede en su localStorage. Tras actualizar, las pestañas anteriores deben recargar la interfaz.

En HTTPS la cookie se llama `__Host-sgrc_session`, tiene `Secure`, `HttpOnly`, `SameSite=Strict`, `Path=/` y carece de Domain. HTTP sólo se admite para origen loopback local, con otra cookie: no habilita cookies inseguras en un servidor remoto. El frontend y API de producción deben seguir compartiendo origen. Para desarrollo con Vite, configurar `FRONTEND_ORIGIN` de acuerdo al origen del navegador; el proxy no elimina la validación CSRF.

La inactividad es de 30 minutos, 15 para administración. El límite absoluto máximo es de 12 horas para sesión normal, 7 días si se solicita recordar, y 8 horas para administradores aunque soliciten recordar. Un plazo menor de `JWT_ACCESS_TTL`/`JWT_REMEMBER_TTL` se respeta; los máximos no se amplían. Editar el perfil no renueva el plazo. Cambiar contraseña rota la credencial y conserva el límite original, además de invalidar todas las versiones anteriores.

`GET /api/auth/sesiones` lista únicamente sesiones propias; `DELETE /api/auth/sesiones/{id}` permite cerrarlas por ID público, nunca por el hash o secreto. La pantalla de perfil muestra las sesiones y permite cerrar otras. El cierre de la sesión actual sigue disponible en el menú. Los registros expirados/revocados se eliminan después de siete días, al iniciar nuevas sesiones.

## Claves y recifrado

Los nuevos valores cifrados tienen prefijo `gcm1` (versionado) o `gcm2` (además ligado al contexto), identificador de clave, nonce aleatorio y tag GCM. Los formatos previos se siguen leyendo. Esto no convierte la longitud de una contraseña humana en entropía: las claves deben generarse aleatoriamente.

Para rotar una clave sin perder datos:

1. Mantener backup y clave anterior en almacenamiento protegido. Preparar una nueva clave aleatoria.
2. Configurar la nueva `CUENTAS_SECRET` y/o `OUTBOX_SECRET`, y sus anteriores en `CUENTAS_SECRET_ANTERIORES_JSON` / `OUTBOX_SECRET_ANTERIORES_JSON`, como arrays JSON de secretos, máximo ocho. Estos arrays son secretos también.
3. Reiniciar/recrear los procesos con la configuración de lectura nueva y anterior. No mantener simultáneamente escritores que desconocen la nueva clave.
4. Ejecutar `docker compose run --rm --no-deps sgrc-app secretos recifrar` durante mantenimiento. El comando confirma todas las credenciales/eventos pendientes juntos, no imprime sus valores, valida la lectura y se puede repetir. Un dato ilegible revierte todo.
5. Verificar lectura, despacho de eventos y restauración con las claves correspondientes. Retirar las claves anteriores de la aplicación cuando ningún dato activo las necesite; conservarlas para los backups aún retenidos que las requieran.

La derivación histórica del outbox desde `JWT_SECRET` se mantiene únicamente para leer instalaciones existentes que aún no tienen una clave propia. Para desacoplarla, configurar una `OUTBOX_SECRET` independiente, incluir el antiguo secreto derivado en las claves anteriores y recifrar antes de cambiar JWT. No copiar ese secreto a logs ni al repositorio. La rotación de claves de sesión invalida los tokens CSRF existentes y requiere nuevo login del navegador.

Recifrar en SGRC **no rota contraseñas de Windows/Linux**. Las credenciales administrativas que antes fueron compartidas pueden ser conocidas por terceros: inventariarlas y rotarlas en los dispositivos mediante la administración real de esos equipos. El proyecto no tiene una integración para hacerlo automáticamente.

## Migrar a otro servidor o proveedor

Usar conexiones distintas de ejecución/migración y TLS `verify-full`. `docker-compose.external.example.yml` desactiva la dependencia del PostgreSQL local. Cuando se necesita una CA privada, montar el certificado de lectura y referenciar la ruta dentro del contenedor en la conexión; no desactivar la verificación para resolverlo.

El backup lógico usa `pg_dump --no-owner --no-acl --no-comments`, para no imponer roles del servidor origen ni intentar modificar comentarios de extensiones preaprovisionadas por otro propietario. Las definiciones y comentarios fuente permanecen en las migraciones versionadas. No exportar el conjunto global de roles/contraseñas del clúster para transportar una sola aplicación.

Preparar una base destino vacía, los roles y extensiones con el procedimiento de destino; detener escritores y restaurar con el migrador asumiendo el propietario. Para un SQL generado por el backup:

```bash
psql -X -v ON_ERROR_STOP=1 --single-transaction \
  -c 'SET ROLE sgrc_owner' -f backup.sql
```

Configurar la conexión y la contraseña mediante el mecanismo seguro del cliente/proveedor; no poner la contraseña en la línea de comandos. Si el propietario destino tiene otro nombre, usar ese nombre. La prueba de integración restaura realmente con nombres diferentes. Después ejecutar `migrate up` con las variables del destino para comprobar versión y aplicar sus permisos, antes de iniciar la API.

No restaurar sobre una base parcialmente usada ni mezclar tablas. Verificar conteos, relaciones, auditoría, credenciales cifradas, secuencias, versión y flujos funcionales. Conservar claves necesarias fuera del dump. Seleccionar herramientas `pg_dump`/restauración compatibles con las versiones origen/destino.

Cambiar de motor requiere un adaptador y un proceso ETL diferentes: este dump es PostgreSQL, no SQL universal. Ver [ADR 003](adr/003-portabilidad-y-privilegios-de-base.md).

## Verificación reproducible

Las pruebas `TestHardening_*` crean PostgreSQL temporales y verifican: actualización con datos, denegación de DDL y modificación de auditoría, rechazo de esquemas compartidos, restauración con roles distintos, cookie/CSRF, revocación, conservación del límite de sesión y recifrado atómico. No consultan ni modifican la instalación real.

```bash
go test ./...
go test -tags integration ./cmd -run '^(TestHardening_|TestCompose_|TestSeedAdmin_|TestOperacionBackend_)' -count=1 -timeout=8m
```

Ejecutar también tipos/build, pruebas de frontend y el bloque de navegador correspondiente. La verificación de código no acredita que una instalación activa ya recibió estos cambios ni sustituye el procedimiento de transición y su ensayo de restauración.
