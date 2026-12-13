# Acceso por tarea y passkeys

Esta etapa aplica las migraciones **038 a 040**, después del [hardening inmediato](19-hardening-inmediato.md). Incorpora permisos explícitos y MFA obligatorio para `ADMIN`, `OPERADOR` y `AUDITOR`, tanto en navegador como en clientes API. La contraseña o Google son el primer paso; el acceso privilegiado exige además una passkey con verificación del usuario. La 040 indexa las referencias de desafíos y sesiones para los borrados en cascada y el retiro de llaves.

## Perfiles

Cada cuenta tiene un perfil operativo. Cambiarlo conserva sus asignaciones académicas y registros históricos, pero cierra sus sesiones anteriores. Sólo un administrador aprobado puede asignarlo a otra cuenta aprobada. Nadie modifica su propio perfil y no se elimina el último administrador activo.

| Tarea | ADMIN | DOCENTE | OPERADOR | AUDITOR |
|---|:---:|:---:|:---:|:---:|
| Inventario y calendario | Sí | Sí | Sí | Sí |
| Reservar o cancelar lo propio | Sí | Según materia y pertenencia | No | No |
| Consultar todas las reservas y préstamos | Sí | Sólo reservas propias y calendario compartido | Sí | Sí |
| Entregar y recibir equipos | Sí | No | Sí | No |
| Registrar incidencia | Sí | Sí | Sí | No |
| Administrar inventario, academia y configuración | Sí | No | No | No |
| Aprobar, deshabilitar, eliminar o cambiar perfil de cuentas | Sí | No | No | No |
| Consultar auditoría y reportes | Sí | No | No | Sí |
| Exportaciones ofrecidas por el sistema | Sí | No | No | No |
| Consultar cuentas/contraseñas de equipos | Según visibilidad y MFA reciente | Sólo públicas | No | No |
| Publicar horario propio de atención | Sí | No | Sí | No |
| Editar datos y administrar sesiones propias | Sí | Sí | Sí | Sí |

`AUDITOR` es de sólo lectura para los datos operativos; conserva gestión de su propia identidad. La lectura autorizada permite conocer los datos: ocultar exportaciones no impide copiarlos. El mostrador recibe sólo ID, nombre y apellido de destinatarios aprobados, sin habilitar la lista administrativa de usuarios. La consulta de materias del destinatario se permite por la capacidad específica de entregas.

El catálogo cerrado de `internal/shared/autorizacion` decide cada permiso en servidor. Rol o permiso desconocido se rechaza. `GET /api/mi-perfil` informa `permisos` y el estado propio `mfa`; ocultar un menú no sustituye las comprobaciones de la API. Los perfiles nuevos no reciben acceso por ausencia de metadatos. Las políticas de pertenencia y reglas académicas siguen aplicándose.

## Activación en una instalación

1. Completar primero el procedimiento de roles y sesiones de la etapa anterior. Preparar backup recuperable, imágenes anteriores y una ventana de mantenimiento.
2. Verificar `FRONTEND_ORIGIN`: un único origen HTTPS con el dominio definitivo, sin rutas, usuario, parámetros ni fragmentos. En desarrollo se permite `http://localhost:puerto`. WebAuthn no admite una IP como RP ID; el servidor rechaza esa configuración al iniciar.
3. Identificar a los administradores vigentes y coordinar su primer enrolamiento. **El primer registro confía en una autenticación primaria de menos de cinco minutos**; realizar esa transición con cuentas revisadas y contraseñas seguras. Las sesiones antiguas sin MFA no pueden ejecutar operaciones privilegiadas después de actualizar.
4. Detener API y frontend, ejecutar `make migrate` y verificar que 038–040 finalizaron. La API comprueba la versión y no migra al iniciar. Recrear API y frontend con la nueva versión.
5. Ingresar con la contraseña o Google; cambiar primero cualquier contraseña temporal. Registrar una llave usando el dispositivo o gestor compatible, guardar los diez códigos mostrados una sola vez y confirmar su custodia fuera del navegador.
6. Desde **Mi cuenta**, agregar una segunda llave independiente y comprobar el ingreso con ella. El máximo es diez por cuenta; no se permite borrar la última.
7. Asignar OPERADOR/AUDITOR según responsabilidades. Cada cuenta privilegiada debe completar su propio enrolamiento. Verificar entregas, lectura de auditoría, denegación de acceso a secretos y cierre de sesión con cuentas de prueba.

No hay variable de entorno para desactivar MFA. La API, las URLs directas y los clientes que usan bearer también lo exigen. Un CLI administrativo que antes sólo enviaba contraseña debe implementar la ceremonia WebAuthn y actualizar su credencial con el resultado; el flujo del navegador ya lo hace. No se agrega una cuenta de servicio con excepciones.

Los scripts de siembra local no inscriben llaves virtuales en cuentas existentes. Para usarlos, un cliente API debe completar MFA y guardar la credencial opaca rotada en un archivo privado (0600 o 0400); indicar ese archivo mediante `SGRC_ADMIN_SESSION_FILE`. Se verifica ADMIN y prueba de menos de cinco minutos antes de sembrar. Sin una sesión verificada, el sembrado automático de desarrollo informa que se omitió y cierra su sesión primaria; el script de usuarios locales devuelve un error claro. Las guías y la regresión usan únicamente sus bases efímeras y autenticadores de prueba.

## Sesiones y operaciones sensibles

La verificación exige presencia y verificación local del usuario, origen/RP correctos, desafío vigente y firma válida. Cada desafío dura tres minutos, pertenece a usuario, sesión y propósito, y admite un solo intento de finalización. No se acepta como prueba una bandera recibida en JWT o JSON.

Al completar registro, verificación o recuperación se reemplaza el secreto opaco y su hash. La credencial previa deja de autenticar; el ID público de sesión permanece estable para que un logout concurrente también cierre la credencial nueva. Se conservan fecha de creación y vencimiento originales. Los perfiles privilegiados tienen como máximo ocho horas de sesión y quince minutos de inactividad, aunque marquen recordar.

Cambios de perfil, reset de contraseña, eliminación de usuarios, alta de administradores, gestión y revelación privilegiada de cuentas de equipos y exportación de estructura académica requieren prueba MFA de menos de cinco minutos. Si hace falta renovarla, la interfaz permite verificar sin desmontar el formulario; la persona vuelve a ejecutar la acción. No se reenvían escrituras automáticamente. La API responde 403 y `X-MFA-Requerida: reciente` o `verificacion`, según el caso.

## Recuperación

Una passkey puede usar biometría o PIN; SGRC no recibe esos datos ni la clave privada. Guarda ID de credencial, clave pública, contador y propiedades de WebAuthn, RP ID, identificador estable del usuario y metadatos de uso. Solicita atestación `none` para reducir identificación del dispositivo.

Los códigos tienen aleatoriedad criptográfica y sólo se persiste su hash. No se mandan por correo, no se guardan en localStorage ni se incluyen en auditoría. Para recuperar acceso se requiere una nueva autenticación primaria reciente y un código todavía válido. Se consume el código atómicamente, se revocan las demás sesiones y se eliminan las llaves anteriores. La sesión resultante **sólo permite registrar una llave de reemplazo**. Al terminar se generan códigos nuevos y los anteriores dejan de servir. Es posible renovar códigos desde el perfil con MFA reciente; hacerlo revoca otras sesiones y no renueva la prueba ni su vencimiento.

Un reset de contraseña, una cuenta temporalmente sin llaves o un cambio de perfil no restablecen la inscripción MFA. Si se pierden todas las llaves y códigos, el sistema no ofrece un bypass: mantener la cuenta bloqueada para operaciones privilegiadas y tramitar un incidente con responsables identificados. Una intervención administrativa de emergencia requiere un procedimiento institucional separado con verificación de identidad y evidencia; no se publica una contraseña maestra ni una API que borre MFA. Conservar al menos dos administradores con métodos de recuperación custodiados de forma independiente.

## Traslado de base o cambio de motor

Mover PostgreSQL a otro servidor/proveedor **conservando el dominio público y UUID de cada usuario** mantiene la identidad WebAuthn. Preservar el ID binario de credencial, su registro público completo, RP ID, handle UUID y `mfa_iniciada_en`. No reconstruir personas por correo ni reiniciar contadores. Las claves privadas siguen en los dispositivos o gestores de passkeys.

Cambiar de dominio cambia el RP ID y requiere una transición explícita de autenticadores; no basta con copiar tablas o editar el RP almacenado. Las sesiones verificadas para otro RP dejan de aportar prueba válida. Planificar el traslado mientras todavía se controla el dominio anterior y hay métodos de recuperación disponibles.

El puerto `application.GestorMFA` no expone pgx, SQL, Fiber ni tipos de la biblioteca WebAuthn. El adaptador PostgreSQL concentra dialecto, bloqueos y atomicidad. Para sustituir el motor se requiere un adaptador y migraciones/ETL nuevos, con pruebas de consumo único, concurrencia, auditoría y revocación equivalentes; ver [ADR 004](adr/004-permisos-y-mfa-portables.md) y [ADR 003](adr/003-portabilidad-y-privilegios-de-base.md).

Un backup anterior puede volver a introducir llaves o códigos ya revocados. Al restaurar: detener escritores, invalidar sesiones y desafíos, reconciliar revocaciones desde el respaldo con el historial de seguridad posterior y resolver factores comprometidos antes de abrir acceso. Si no puede garantizarse la vigencia de factores y códigos, mantener acceso restringido hasta completar una recuperación controlada. Rotar sólo el secreto de sesión no elimina códigos restaurados. La política institucional de custodia y retención del backup debe cubrir estos datos.

## Validación reproducible y alcance

La suite prueba permisos por ruta, estado y versión vigentes, firma real P-256, origen/RP/handle incorrectos, falta de verificación local, desafío vencido/repetido/de otra sesión o usuario, rollback si falla auditoría, recuperación restringida y no reutilizable, y rotación sin ampliar la sesión. Las pruebas de Chromium usan la API WebAuthn del navegador y un autenticador virtual.

```bash
go test ./...
go test -tags integration -p 2 ./cmd ./internal/auth/infrastructure -run '^(TestHardening_|TestMFA_|TestOperacionBackend_)'
cd frontend
npm ci
npm run build
npm run lint
npx vitest run
cd ..
node scripts/regresion-navegador.mjs --solo acceso-seguro,basicos
```

El script de regresión crea su propio proyecto Docker, base efímera, claves y credenciales ficticias. Antes de sembrar datos completa el MFA real en navegador; los fixtures de negocio reutilizan esa sesión verificada. La automatización virtual se habilita sólo con bandera explícita, origen loopback y directorio temporal privado. No ejecutar enrolamiento virtual contra cuentas de una instalación real. Los archivos privados del autenticador virtual se guardan con modo 0600 dentro del temporal 0700 y se eliminan al terminar cada bloque, también si falla. Tras una terminación forzada del proceso, eliminar el directorio temporal indicado. No se versionan ni se imprimen.

Estas medidas aportan controles técnicos de autenticación, mínimo privilegio y trazabilidad. La evaluación SOC 2/ISO 27001/ISO 27701 también requiere alcance, procesos, responsables y evidencia operativa; esta implementación no constituye certificación.

Referencias de diseño: [W3C WebAuthn](https://www.w3.org/TR/webauthn-3/), [OWASP MFA](https://cheatsheetseries.owasp.org/cheatsheets/Multifactor_Authentication_Cheat_Sheet.html) y [OWASP autorización](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html).
