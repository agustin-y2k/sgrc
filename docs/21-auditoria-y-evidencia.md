# Auditoría, avisos de seguridad y evidencia portable

SGRC registra acciones sensibles y rechazos sin exigir servicios de terceros.
La institución elige si conserva únicamente el registro local o conecta salidas
externas de evidencia y notificaciones. Ningún proveedor ni plan comercial es
necesario para el modo local. Los destinos externos están vacíos por defecto.

## Qué se protege

La migración 041 agrega contexto de solicitud, sesión pública, categoría y
resultado, más una entrega durable por cada nuevo registro de `audit_log`.
Los cambios autenticados y su auditoría semántica se confirman en la misma
transacción. Si falla el registro, no se publica el resultado exitoso, una
contraseña revelada ni una cookie nueva. El handler HTTP se ejecuta una vez:
no se repite automáticamente una escritura. Las ceremonias MFA conservan su
transacción propia y el consumo irreversible del desafío de un intento.

El registro incluye ingresos aceptados y rechazados, cierres y revocaciones de
sesión, cambios de contraseña/perfil, MFA, accesos denegados, limitación de
intentos y exportación de estructura. Los rechazos se persisten fuera de la
transacción revertida; nunca convierten una denegación en acceso concedido.

La API puede agregar registros, pero no actualizarlos, borrarlos ni cambiar
las entregas. El analizador usa otro rol, sin permisos de negocio, DDL, lectura
del detalle libre/IP del registro original o modificación de payloads. Sólo
puede crear avisos y actualizar columnas de evaluación, reintento y recepción.
Los roles se verifican al arrancar. Propietario, administrador de PostgreSQL y
administrador del host siguen siendo identidades privilegiadas: el registro
local no es un almacén inmutable frente a esas identidades.

Las funciones de trigger usan destinos calificados y un `search_path` fijo;
la función de encolado no es ejecutable por `PUBLIC`. Véase la documentación
[PostgreSQL sobre funciones con privilegios del propietario](https://www.postgresql.org/docs/16/sql-createfunction.html).

## Privacidad y contenido de la salida

Generar `AUDIT_CORRELATION_SECRET` con al menos 32 bytes aleatorios, diferente
de JWT y de las claves de cifrado. Es obligatorio también sin exportación.
`make local-init` agrega esta variable a instalaciones locales anteriores sin
reemplazar claves existentes; en producción se configura en el entorno privado.

Los eventos de seguridad correlacionan IP y email mediante HMAC-SHA256 con
prefijos por propósito. No conservan esos valores en claro. Esto es
seudonimización: la institución debe proteger la clave y controlar el acceso,
no tratar las referencias como datos anónimos. La solicitud recibe un UUID del
servidor (`X-Request-ID`); no se confía en un identificador suministrado por el
cliente. El ID público de sesión permite correlación sin exportar su token.

La copia externa contiene versión, UUID del evento, fecha, identificadores,
acción, categoría, resultado y referencias seudónimas. Excluye el detalle libre,
IP, nombres, emails, contraseñas, códigos de recuperación, credenciales WebAuthn,
cookies, cuerpos HTTP y errores arbitrarios. Los registros históricos y el
registro local de negocio pueden conservar información anterior: requieren su
propia política de acceso y retención. No se reescribe el histórico al migrar.

El diseño sigue las pautas de selección, protección, exclusión de secretos y
verificación de [OWASP Logging](https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html).
Aporta evidencia técnica para controles de SOC 2, ISO 27001 e ISO 27701;
no equivale a una certificación ni reemplaza políticas, revisión de accesos,
respuesta a incidentes y evaluación de privacidad de cada institución.

## Activar el análisis local, sin proveedores

1. Aplicar la transición de roles de `19-hardening-inmediato.md` y el acceso
   de `20-acceso-por-tarea-y-passkeys.md`. Respaldar y verificar restauración
   antes de actualizar el esquema.
2. Configurar en el entorno privado un `DB_AUDIT_USER` nuevo, distinto de las
   otras identidades, y `DB_AUDIT_PASSWORD` aleatorio de al menos 32 bytes.
   No usar marcadores de las plantillas. Opcionalmente usar
   `AUDIT_DATABASE_URL` con esa misma identidad y TLS para una base remota.
3. Ejecutar `docker compose --profile operacion run --rm --build db-admin provision`
   y `docker compose run --rm --build migrate migrate up`. El migrador recibe
   sólo el nombre del analizador, no su contraseña.
4. Actualizar la API y ejecutar
   `docker compose --profile auditoria up -d --build audit-worker`.
   Para una copia local, agregar las mismas opciones `-p`, `--env-file` y `-f`
   que utiliza el Makefile local. No ejecutar estos pasos sobre otra instalación.
5. Consultar **Registro de auditoría → Avisos de seguridad** como ADMIN o
   AUDITOR, con MFA. `GET /api/auditoria/salida` ofrece el mismo estado y los
   últimos 50 avisos; no expone tokens, URLs ni credenciales del analizador.

Sin destinos, el analizador no hace tráfico HTTP externo. Los avisos quedan en
la base y las entregas conservan `confirmado_en = NULL`: analizar localmente no
se presenta como una copia externa recibida. La evaluación tiene su propia
marca y puede retomarse después de reiniciar. Los avisos persisten aunque no
haya un canal de notificación. Su entrega no significa resolución del incidente.

## Reglas iniciales

| Regla | Disparador |
|---|---|
| FALLOS_POR_ORIGEN | 10 rechazos correlacionados por origen en 5 minutos |
| FALLOS_POR_SUJETO | 5 rechazos correlacionados por cuenta en 5 minutos |
| REVELACIONES_MASIVAS | 10 cuentas de equipos distintas reveladas por un actor en 5 minutos |
| CAMBIO_DE_ACCESO | Asignación de perfil, creación de admin, reset administrativo o inicio de recuperación MFA |
| REGISTRO_SATURADO | El control informa rechazos omitidos o imposibles de persistir |
| FUENTE_SIN_CONTROL | Falta el control periódico de la API durante más de 3 minutos |
| EXPORTACION_DETENIDA | Una entrega lleva más de 5 minutos pendiente, sólo si existe destino de evidencia |

`AUDIT_FAILURES_PER_ORIGIN`, `AUDIT_FAILURES_PER_SUBJECT` y
`AUDIT_SECRET_REVEALS` ajustan los tres umbrales; se aceptan enteros entre 2 y
100000. Las decisiones se implementan en Go, detrás de puertos de aplicación.
Los avisos repetidos se deduplican por regla, agrupación y ventana de cinco
minutos; cada cambio de acceso usa su propio UUID como agrupación.

Para acotar un ataque que intente llenar el registro, se admiten hasta 50
eventos de rechazo por segundo y proceso API. Las omisiones se cuentan y se
incluyen en el siguiente control durable; las operaciones exitosas sensibles
no se muestrean. La API emite un control al iniciar y luego cada minuto. Si no
puede persistir el primero, no comienza a servir solicitudes.

Una instalación debe asignar responsables para revisar avisos. Un proceso en
el mismo host no puede notificar su propia desaparición total: para detectar
eso hace falta supervisar desde fuera la ausencia del control recibido.

## Salidas externas opcionales e independientes

Cada instalación puede configurar evidencia, avisos, ambas salidas o ninguna.
Usar infraestructura propia ya disponible permite operar sin contratar
servicios. Un SIEM, almacenamiento o servicio comercial elegido por un tercero
es una decisión de esa instalación, no un requisito de SGRC. El proyecto no
crea recursos, no activa facturación ni incluye credenciales de proveedor.

| Variable | Uso |
|---|---|
| AUDIT_INSTANCE_ID | UUID permanente de instalación; necesario al activar una salida |
| AUDIT_EXPORT_URL / AUDIT_EXPORT_TOKEN | Receptor de evidencia |
| AUDIT_ALERT_URL / AUDIT_ALERT_TOKEN | Receptor durable de avisos y su notificación |
| AUDIT_EXPORT_TOKEN_FILE / AUDIT_ALERT_TOKEN_FILE | Alternativa al token en entorno, sólo para el proceso analizador |

Las variables `*_FILE` se montan mediante un overlay privado: archivo regular,
permisos 0400/0600 y lectura para UID 65532, máximo 4096 bytes. Nunca montar las
claves en la API ni incluirlas en Git. Las salidas usan HTTPS, sin credenciales
en URL, parámetros ni fragmentos; HTTP sólo se acepta sobre loopback para
pruebas. No se siguen redirecciones. El timeout HTTP máximo es cinco segundos.

El adaptador incluido utiliza este contrato; no es directamente un webhook
Slack, Wazuh o un objeto S3. Un receptor/adaptador de la instalación debe
persistir el evento y traducirlo a su servicio elegido antes de confirmar.
El puerto `Receptor` permite incorporar otros protocolos sin cambiar reglas
ni servicios de negocio. Un túnel HTTP por sí solo no proporciona archivo de
auditoría, retención o notificación de eventos de SGRC.

### Contrato del receptor HTTPS

`POST` con `Authorization: Bearer …`, `Idempotency-Key: instanciaUUID:eventoUUID`
y `X-Evidence-SHA256` hexadecimal de los bytes exactos del cuerpo:

```json
{"instanciaId":"UUID","tipo":"evidencia","secuencia":42,"evento":{"version":1,"eventoId":"UUID","fecha":"…","accion":"LOGIN_ACEPTADO","categoria":"seguridad","resultado":"exito"}}
```

El receptor autentica, limita tamaño, valida y guarda de forma durable antes
de responder `2xx` con `{"eventoId":"UUID","sha256":"huella de los bytes recibidos"}`.
En avisos, `tipo` es `alerta`, se omite secuencia y `evento` contiene regla,
agrupación, ventana y cantidad mínima observada. Una respuesta vacía, otro ID,
otra huella, un redirect o un error no confirman la entrega.

El receptor debe resolver reenvíos por instalación y UUID: misma identidad y
misma huella confirma el objeto ya guardado; otra huella rechaza el conflicto.
La huella comprueba coincidencia con el recibo; no es firma digital ni prueba
frente a un receptor malicioso. La autenticidad depende de TLS, credenciales,
permisos y controles del destino. Configurar retención y separar credenciales
de escritura y administración según las capacidades del destino elegido.

Las salidas de evidencia y avisos tienen tareas y plazos independientes. Un
fallo de una no bloquea la otra. Las entregas se reclaman con una lease, sin
mantener una transacción de base durante HTTP; se reintentan con espera
exponencial de 1 a 1024 segundos. Una lease ajena o vencida no puede confirmar
la fila. La semántica es al menos una vez: una caída entre recepción externa y
confirmación local puede repetir el envío.

## Traslado, restauración y retención

Conservar UUID de instalación/eventos, claves de correlación, colas, avisos y
recibos al mover PostgreSQL a otro servidor o proveedor. Aplicar nuevamente
los permisos del analizador con sus nuevos roles y usar TLS al conectar una
base externa. No depender de extensiones de un proveedor de nube. Un cambio
de motor requiere reimplementar adaptadores SQL, triggers y aprovisionamiento;
los puertos, reglas y contrato JSON permanecen separados de PostgreSQL.

Hay una entrega por registro, no un cursor basado en la secuencia máxima:
transacciones que confirman fuera de orden también se exportan. La secuencia
sirve para diagnóstico, puede tener huecos y no prueba ausencia de eventos.
La marca de evaluación local nunca elimina el pendiente externo.

La migración comienza con registros nuevos; no encola automáticamente todo el
histórico. Para incorporar registros anteriores se requiere un procedimiento
controlado de minimización, conciliación y volumen. Una restauración puede
repetir envíos: conservar el archivo externo e idempotencia del receptor y
conciliar los eventos recibidos antes de reabrir operaciones.

No existe purga automática ni borrado desde HTTP. Definir retención, revisión
del volumen y alertas de disco según la institución antes de una operación
prolongada. Toda depuración privilegiada requiere política, copia verificada y
conciliación; nunca borrar pendientes como solución a una caída del receptor.
Revertir la migración 041 elimina sus colas y metadatos: respaldar y conciliar
antes de un rollback; preferir corregir hacia adelante.
