# Modelo de Datos — SGRC

El esquema completo, ejecutable, es `migrations/001_esquema_inicial.sql`, más
los archivos numerados que vengan después: la 001 es el punto de partida
—congelado— y cada migración posterior lo modifica sobre bases que ya tienen
datos (ver `docs/11-operacion.md` §5). Este documento explica **por qué** el
esquema es así: qué invariante protege cada constraint y qué pasaría sin ella.

## 1. Diagrama ER

```mermaid
erDiagram
    USUARIO ||--o{ DOCENTE_MATERIA : asignado
    USUARIO ||--o{ RESERVA_GRUPO : crea
    USUARIO ||--o{ NOTIFICACION : recibe
    USUARIO ||--o{ CODIGO_RECUPERACION : pide
    USUARIO ||--o{ HORARIO_ADMIN : declara
    USUARIO ||--o{ HORARIO_ADMIN_EXCEPCION : declara
    USUARIO ||--o{ HISTORICO_USO_DOCENTE : resume
    CARRO ||--o{ EQUIPO : contiene
    EQUIPO ||--o{ INCIDENCIA : registra
    EQUIPO ||--o{ LICENCIA_SOFTWARE : tiene
    EQUIPO ||--o{ EQUIPO_CUENTA : se_abre_con
    EQUIPO ||--o{ EQUIPO_PREFERENCIA : prefiere
    EQUIPO ||--o{ PRESTAMO : sale_en
    EQUIPO ||--o{ RESERVA : ocupa
    EQUIPO ||--o{ HISTORICO_USO_EQUIPO : resume
    RESERVA ||--o{ PRESTAMO : origina
    PRESTAMO ||--o| PRESTAMO_CONTEXTO_ACADEMICO : conserva
    CICLO_LECTIVO ||--o{ CURSO : contiene
    CICLO_LECTIVO ||--o{ ESPACIO : contiene
    ESPACIO ||--o{ MATERIA : contiene
    CURSO ||--o{ MATERIA : contiene
    MATERIA ||--o{ DOCENTE_MATERIA : asigna
    MATERIA ||--o{ RESERVA_GRUPO : recibe
    MATERIA ||--o{ REGLA_RECURRENCIA : tiene
    REGLA_RECURRENCIA ||--o{ RESERVA_GRUPO : materializa
    RESERVA_GRUPO ||--o{ RESERVA : contiene

    USUARIO {
        uuid id
        string nombre
        string apellido
        string email
        string password_hash
        string google_sub
        bool debe_cambiar_password
        string rol
        string estado
        timestamptz fecha_registro
        timestamptz fecha_aprobacion
        uuid aprobado_por
        string curso_solicitado
        string materia_solicitada
        string rol_solicitado
        string cargo_solicitado
        int version_sesion
    }
    CODIGO_RECUPERACION {
        uuid id
        uuid usuario_id
        string codigo_hash
        timestamptz creado_en
        timestamptz expira_en
        timestamptz usado_en
        int intentos
    }
    CARRO {
        uuid id
        string nombre
        string descripcion
        bool dado_de_baja
        timestamptz fecha_baja
    }
    EQUIPO {
        uuid id
        uuid carro_id
        int identificador
        string nombre
        string tipo
        string numero_serie
        bool freezado
        string cpu
        string ram
        string sistema_operativo
        string software_instalado
        string estado
        bool reservable
        bool dado_de_baja
        timestamptz fecha_baja
        timestamptz fecha_alta
        bool es_computadora
    }
    INCIDENCIA {
        uuid id
        uuid equipo_id
        uuid reportado_por
        string descripcion
        string categoria
        string gravedad
        timestamptz fecha
        bool enviado_a_soporte
        timestamptz fecha_envio_a_soporte
        string estado
    }
    LICENCIA_SOFTWARE {
        uuid id
        uuid equipo_id
        string nombre
        int dias_duracion
        int dias_aviso
        date fecha_vencimiento
        date ultima_renovacion
        uuid vencimiento_fijado_por
        timestamptz vencimiento_fijado_en
        date avisado_previo_para
        date avisado_vencimiento_para
        timestamptz creada_en
    }
    EQUIPO_CUENTA {
        uuid id
        uuid equipo_id
        string usuario
        string usuario_normalizado
        string clase
        string privilegio
        bool tiene_password
        string password_cifrada
        string visibilidad
        string notas
        timestamptz creada_en
        timestamptz actualizada_en
    }
    EQUIPO_PREFERENCIA {
        uuid id
        uuid equipo_id
        string materia_nombre
        string materia_norm
        smallint anio
        string division
        smallint prioridad
        timestamptz creada_en
        string modalidad
        string modalidad_norm
        string division_norm
        bool curso_exacto
    }
    CICLO_LECTIVO {
        uuid id
        int anio
        bool activo
        bool archivado
    }
    CURSO {
        uuid id
        uuid ciclo_lectivo_id
        bool archivado
        smallint anio
        string division
        string modalidad
        string nombre
        string division_norm
        string modalidad_norm
    }
    ESPACIO {
        uuid id
        uuid ciclo_lectivo_id
        string nombre
        bool archivado
    }
    MATERIA {
        uuid id
        uuid curso_id
        string nombre
        string nombre_norm
        bool archivado
        uuid espacio_id
        bool interna_de_espacio
    }
    DOCENTE_MATERIA {
        uuid id
        uuid usuario_id
        uuid materia_id
        string rol
    }
    REGLA_RECURRENCIA {
        uuid id
        uuid materia_id
        uuid creado_por
        string dia_semana
        time hora_inicio
        time hora_fin
        date fecha_inicio
        date fecha_fin
    }
    RESERVA_GRUPO {
        uuid id
        uuid materia_id
        uuid creado_por
        string nombre_docente_snapshot
        date fecha
        time hora_inicio
        time hora_fin
        string estado
        uuid regla_recurrencia_id
        timestamptz creada_en
        timestamptz recordatorio_enviado_en
        bigint version
    }
    RESERVA {
        uuid id
        uuid reserva_grupo_id
        uuid equipo_id
        uuid materia_id
        string nombre_docente_snapshot
        date fecha
        time hora_inicio
        time hora_fin
        string estado
        string tipo
        string motivo_bloqueo
        uuid creado_por
        timestamptz creada_en
        uuid cancelado_por
        string motivo_cancelacion
        timestamptz cancelada_en
        uuid docente_id_historico
        bigint version
        uuid bloqueo_operacion_id
    }
    PRESTAMO_CONTEXTO_ACADEMICO {
        uuid prestamo_id
        uuid reserva_id_original
        uuid materia_id
        string materia_nombre
        uuid contenedor_id
        string contenedor_tipo
        string contenedor_nombre
        smallint curso_anio
        string curso_division
        string modalidad
        uuid ciclo_id
        smallint ciclo_anio
        bool reconstruido
    }
    PRESTAMO {
        uuid id
        uuid equipo_id
        uuid reserva_id
        uuid entregado_a_usuario_id
        string entregado_a_nombre
        string retirado_por
        string destino
        timestamptz devolucion_estimada
        uuid entregado_por
        timestamptz entregado_en
        timestamptz devuelto_en
        uuid recibido_por
        string observaciones
        date avisado_cierre_para
    }
    NOTIFICACION {
        uuid id
        uuid usuario_id
        uuid reserva_id
        uuid sobre_usuario_id
        string mensaje
        string estado
        timestamptz creada_en
        timestamptz leida_en
        string tipo
        uuid pedido_id
        uuid hilo_id
    }
    HORARIO_ADMIN {
        uuid id
        uuid usuario_id
        string dia_semana
        time hora_inicio
        time hora_fin
    }
    HORARIO_ADMIN_EXCEPCION {
        uuid id
        uuid usuario_id
        date fecha
        string tipo
        time hora_inicio
        time hora_fin
        string motivo
    }
    HISTORICO_USO_EQUIPO {
        uuid id
        int anio
        uuid equipo_id
        string etiqueta_snapshot
        int identificador_snapshot
        string carro_nombre_snapshot
        int minutos_reservados
        int cantidad_reservas
    }
    HISTORICO_USO_DOCENTE {
        uuid id
        int anio
        uuid usuario_id
        string nombre_docente_snapshot
        int cantidad_reservas
        int minutos_totales
        uuid docente_id_historico
    }
    AUDIT_LOG {
        uuid id
        uuid usuario_id
        string accion
        string entidad
        uuid entidad_id
        jsonb detalle
        inet ip_origen
        timestamptz creado_en
    }
```

> **Una reserva, varios equipos.** Un docente no reserva un equipo por vez como
> operaciones independientes: tilda los que necesita de una lista, en una sola
> operación. Eso exige separar "la reserva que hace el docente"
> (`reserva_grupo`: una materia, una fecha, un horario) de "cada equipo dentro
> de esa reserva" (`reserva`: una fila por equipo). Las cancelaciones en
> cascada actúan sobre filas `reserva` individuales — nunca sobre todo el
> grupo, salvo que terminen afectando a todos sus equipos.

Una materia pertenece a un curso o a un espacio, nunca a ambos: el CHECK de
`materia` impone esa exclusión. Los identificadores académicos de la constancia de
préstamo son datos históricos sin FK; sólo `prestamo_id` referencia una entidad.

## 2. Una sola base de datos: `sgrc_db`

Todo vive en la misma base y las referencias cruzadas son **foreign keys
reales**, con integridad referencial completa. `audit_log` es la única
excepción deliberada: no tiene FK a `usuario`, para que lo que hizo una cuenta
siga registrado después de eliminarla.

### Dos clases de tiempo, dos tipos distintos

El esquema distingue a propósito entre **instantes** y **hora de pared**:

- **Instantes** — el momento en que algo pasó: `creada_en`, `cancelada_en`,
  `leida_en`, `fecha_registro`, `fecha_alta`… Van en **`TIMESTAMPTZ`**.
  Postgres normaliza a UTC al escribir y devuelve el valor con zona al leer,
  así que el instante sobrevive el ida y vuelta sin depender de la
  configuración de nadie.

- **Hora de pared de la institución** — `reserva.fecha` (`DATE`) y
  `hora_inicio`/`hora_fin` (`TIME`). "De 8 a 9 del 2 de septiembre" significa
  lo mismo en enero que en julio; no es un instante hasta que se lo combina con
  la zona de la institución. Por eso **no** llevan zona, y por eso el proceso
  lee "ahora" en `APP_TIMEZONE` para compararlos (ver `cmd/main.go`).

> Guardar un instante en un `TIMESTAMP` sin zona rompe de una forma que no da
> la cara: el proceso escribe la hora de pared local, el driver la lee como si
> fuera UTC y la API la serializa con sufijo `Z`. El navegador muestra
> entonces un valor corrido tantas horas como el desfasaje de la zona, sin
> ningún error en el medio.

### `usuario`
| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK, DEFAULT gen_random_uuid() |
| nombre | VARCHAR(100) | NOT NULL |
| apellido | VARCHAR(100) | NOT NULL |
| email | VARCHAR(150) | NOT NULL, UNIQUE + índice único sobre `lower(email)` |
| password_hash | VARCHAR(255) | NULL |
| google_sub | VARCHAR(255) | NULL, índice único parcial |
| debe_cambiar_password | BOOLEAN | NOT NULL DEFAULT false |
| rol | VARCHAR(10) | NOT NULL, CHECK IN ('ADMIN','DOCENTE') |
| estado | VARCHAR(20) | NOT NULL DEFAULT 'PENDIENTE', CHECK IN ('PENDIENTE','APROBADA','RECHAZADA','BAJA') |
| fecha_registro | TIMESTAMPTZ | NOT NULL DEFAULT now() |
| fecha_aprobacion | TIMESTAMPTZ | NULL |
| aprobado_por | UUID | FK → usuario.id **ON DELETE SET NULL**, NULL |
| curso_solicitado | VARCHAR(100) | NULL |
| materia_solicitada | VARCHAR(100) | NULL |
| rol_solicitado | VARCHAR(10) | NULL, CHECK IN (TITULAR, SUPLENTE) |
| cargo_solicitado | VARCHAR(20) | NULL, CHECK IN (DOCENTE, ADMIN_SISTEMA) |
| version_sesion | INTEGER | NOT NULL DEFAULT 0 |
| | | CHECK `password_hash IS NOT NULL OR google_sub IS NOT NULL` |

```sql
CREATE UNIQUE INDEX idx_usuario_email_lower  ON usuario (lower(email));
CREATE UNIQUE INDEX idx_usuario_google_sub   ON usuario (google_sub) WHERE google_sub IS NOT NULL;
CREATE INDEX        idx_usuario_estado       ON usuario (estado);
```

> **El email identifica sin distinguir mayúsculas.** El `UNIQUE` de la columna
> trata `Ana@x.edu` y `ana@x.edu` como direcciones distintas, y eso alcanza
> para que la misma persona termine con dos cuentas y una de ellas sin
> aprobar. El índice funcional sobre `lower(email)` lo impide en la base; el
> login busca por esa misma expresión.

> `debe_cambiar_password` se pone en `true` cuando un Admin resetea la
> contraseña de alguien (RF-01.6). El login sigue funcionando con la
> contraseña temporal, pero la respuesta incluye la bandera para que el
> frontend fuerce la pantalla de cambio antes de dejar entrar al resto del
> sistema; al cambiarla vuelve a `false`. Sin esta columna, "exigir el cambio
> en el próximo ingreso" no tendría ningún mecanismo que lo hiciera cumplir.

> `version_sesion` es lo que permite **cerrar las sesiones abiertas** al
> cambiar una contraseña (RF-01.11). El número viaja dentro del JWT y el
> middleware lo compara contra el de la fila en cada request — en la misma
> consulta que ya hacía para verificar el estado, así que no agrega ninguna.
>
> Es un entero y no un instante ("invalidar lo emitido antes de X") porque
> `iat` en un JWT tiene resolución de segundos: comparado contra un `now()`
> con microsegundos, el token que el propio cambio acaba de emitir se
> rechazaría a sí mismo, y redondear al segundo deja una ventana en la que las
> sesiones abiertas en ese mismo segundo sobreviven. El `DEFAULT 0` coincide
> con el claim ausente, así que una instalación existente no desloguea a
> nadie al incorporar la columna.

> `curso_solicitado` y `materia_solicitada` son **texto libre, no FKs**: al
> registrarse la persona todavía no está autenticada, así que no puede elegir
> de una lista, y lo que declara puede no existir todavía en el sistema — de
> hecho el Admin quizás lo tenga que crear al aprobarla (RF-02.6). Es una
> declaración de intención, no un vínculo.
>
> `rol_solicitado` y `cargo_solicitado` acompañan a esos dos y son la
> excepción que confirma la regla: **sí llevan CHECK**, porque son listas
> cerradas que existen siempre —"titular o suplente" es la misma de
> `docente_materia.rol`— y no nombran nada que pueda faltar. Siguen siendo
> declaraciones: el rol que rige es el que el Admin carga en `docente_materia`
> al asignar.
>
> **`cargo_solicitado` no es `rol`.** `rol` es lo que la cuenta puede hacer;
> `cargo_solicitado` es lo que la persona dijo ser al registrarse, y no otorga
> ningún permiso: quien declara `ADMIN_SISTEMA` nace igual con
> `rol = 'DOCENTE'` y `estado = 'PENDIENTE'`, y para que administre el sistema
> un Admin tiene que promoverlo aparte (RF-01.3 / RF-01.4).
>
> Es **NULL-able** aunque el registro lo exija: las cuentas anteriores a la
> columna quedaron sin cargo declarado, y un Admin creado por otro Admin
> (RF-01.4) tampoco declara ninguno — nadie se autorregistró ahí. La
> obligatoriedad es del caso de uso "registro", no del dato.

> **`BAJA` es distinto de `RECHAZADA`.** `RECHAZADA` es una solicitud de
> registro que nunca se aprobó; `BAJA` es una cuenta que **estuvo** `APROBADA`
> y se dio de baja — la distinción evita mezclar "nunca llegó a entrar" con
> "entró y se fue" en reportes y auditoría. **`BAJA` es terminal**: la API
> rechaza con 409 cualquier intento de reactivarla. Repetir `BAJA` completa
> las tareas pendientes y conserva el estado terminal. Si la persona
> vuelve, se registra de nuevo; y como el email es único, para reusar el suyo
> un Admin debe eliminar (hard delete) la fila vieja. `aprobado_por` usa
> `SET NULL`: si quien aprobó a otro se elimina, se pierde ese dato, no la
> cuenta aprobada.

> `google_sub` y `password_hash` son **independientes entre sí, pero no las dos
> vacías**. Una cuenta creada con Google no tiene contraseña —a quien la
> verifica es Google— y una cuenta con contraseña no tiene `google_sub`; pero
> un docente que se registró con contraseña y después entra con Google queda
> con las dos y no pierde la que tenía. De ahí dos columnas nullable con un
> `CHECK` que exige al menos una, y no un enum `proveedor`: ese enum obligaría
> a elegir una sola forma de ingreso e inventar un tercer valor `AMBAS` que no
> significa nada distinto de "las dos columnas están llenas". El `CHECK` es la
> red que impide una fila por la que no se pueda entrar de ninguna manera.
>
> Se guarda el claim `sub` del ID token y no el email porque el email de una
> cuenta de Google **puede cambiar y el `sub` no**: quien ya entró alguna vez
> sigue entrando a su misma cuenta aunque Google le haya cambiado la
> dirección. El email sigue siendo la identidad dentro del sistema; el vínculo
> con Google cuelga del `sub`.

### `baja_usuario` y `baja_usuario_materia`

La migración 020 conserva el progreso de una baja (RF-02.8/02.9).

| Tabla | Campo | Tipo | Restricciones |
|---|---|---|---|
| baja_usuario | usuario_id | UUID | PK, FK → usuario.id ON DELETE CASCADE |
| baja_usuario | preparada_en | TIMESTAMPTZ | NOT NULL |
| baja_usuario | completada_en | TIMESTAMPTZ | NULL mientras falte terminar la limpieza |
| baja_usuario_materia | usuario_id | UUID | FK → baja_usuario.usuario_id ON DELETE CASCADE |
| baja_usuario_materia | materia_id | UUID | FK → materia.id ON DELETE CASCADE |
| baja_usuario_materia | completada_en | TIMESTAMPTZ | NULL mientras falte procesar la materia |

La clave primaria de los pasos es `(usuario_id, materia_id)`. Un índice adicional
sobre `materia_id` cubre la FK; la clave primaria cubre `usuario_id`.

El registro inicial y el cambio a BAJA se confirman juntos. Cada materia confirma
la cancelación y su avance en una transacción compartida. Finalmente, remover
las asignaciones y completar el proceso es otra transacción. Un bloqueo
transaccional por usuario serializa solicitudes simultáneas. Los reintentos
procesan solamente lo pendiente, incluso después de reiniciar el servicio.
La API deriva `bajaPendiente` de este registro; no agrega una columna a `usuario`.
El borrado definitivo queda bloqueado mientras el proceso esté pendiente.

La migración prepara las bajas legadas que conservan asignaciones, sin cambiar
cuentas ni vínculos; su fecha de preparación corresponde al registro de la
recuperación. No reconstruye asignaciones perdidas ni da por terminadas las bajas
anteriores. La bajada de 020 se rechaza si hay procesos pendientes.

### `codigo_recuperacion`
Códigos de un solo uso para recuperar una contraseña olvidada (RF-01.10).

| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| usuario_id | UUID | FK → usuario.id **ON DELETE CASCADE**, NOT NULL |
| codigo_hash | VARCHAR(255) | NOT NULL |
| creado_en | TIMESTAMPTZ | NOT NULL DEFAULT now() |
| expira_en | TIMESTAMPTZ | NOT NULL |
| usado_en | TIMESTAMPTZ | NULL |
| intentos | INTEGER | NOT NULL DEFAULT 0 |

```sql
CREATE INDEX idx_codigo_recuperacion_vigente
    ON codigo_recuperacion (usuario_id, creado_en DESC)
    WHERE usado_en IS NULL;
```

> **Es una tabla aparte y no dos columnas en `usuario`** por dos razones. El
> ciclo de vida no tiene nada que ver: una fila acá vive quince minutos, la de
> `usuario` vive años. Y los intentos fallidos se escriben en cada prueba de
> código — meter ese `UPDATE` sobre la fila de usuario haría que cada intento
> de recuperación tocara la fila que usa todo el resto del sistema.
>
> **`codigo_hash` guarda el hash, nunca el código.** Son seis dígitos: si la
> base se filtrara (un backup, un dump de soporte), un código en claro sería
> una cuenta abierta hasta que expire. Se usa el mismo argon2 que las
> contraseñas.
>
> **`usado_en` cubre los dos finales posibles**: el código se consumió bien, o
> se quemó al agotar los intentos. En los dos casos dejó de existir para el
> sistema, y una sola columna evita tener que preguntar por dos.
>
> Las filas viejas **no se borran**: quedan como registro de que esa persona
> pidió un código, que es justo lo que hay que poder mirar si alguien reporta
> algo raro. El índice es parcial (`WHERE usado_en IS NULL`) porque la única
> consulta en caliente es "¿tiene un código sin usar?".

### `ciclo_lectivo`

El campo `anio` delimita el año calendario de las nuevas reservas de sus materias y espacios. La migración 034 valida fecha e intervalo completo; no agrega fechas de período ni archiva al llegar a diciembre.
| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| anio | INTEGER | NOT NULL, UNIQUE |
| activo | BOOLEAN | NOT NULL DEFAULT true |
| archivado | BOOLEAN | NOT NULL DEFAULT false |

```sql
-- Solo puede haber un ciclo activo a la vez (RF-02.1)
CREATE UNIQUE INDEX idx_ciclo_lectivo_activo_unico ON ciclo_lectivo (activo) WHERE activo = true;
```

### `curso`
| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| ciclo_lectivo_id | UUID | FK → ciclo_lectivo.id, NOT NULL |
| anio | SMALLINT | **NOT NULL**, CHECK entre 1 y 15 |
| division | VARCHAR(12) | NULL, CHECK no vacía y sin espacios al borde |
| modalidad | VARCHAR(80) | NULL, CHECK no vacía y sin espacios al borde |
| nombre | VARCHAR(20) | **GENERATED** — `anio::text \|\| '°' \|\| coalesce(division, '')` |
| division_norm | VARCHAR(12) | GENERATED — `translate(lower(coalesce(division,'')), 'áéíóúüñ', 'aeiouun')` |
| modalidad_norm | VARCHAR(80) | GENERATED — igual, sobre `modalidad` |
| archivado | BOOLEAN | NOT NULL DEFAULT false |
| | | UNIQUE (ciclo_lectivo_id, modalidad_norm, anio, division_norm) — índice `ux_curso_ciclo_nombre` |

> Un curso es **un año más dos datos opcionales** (migración 009).
>
> **El año es obligatorio** porque lo tienen todos los ámbitos: primaria,
> secundaria, terciario y universidad organizan sus cursos por año. Lo que
> varía es si además hay división —una universidad muchas veces no divide— y si
> además hay modalidad o carrera.
>
> **El nombre no se escribe: lo calcula la base.** Con el año obligatorio deja
> de ser un dato y pasa a ser la consecuencia de los otros dos. Calcularlo acá
> tiene dos ventajas sobre hacerlo en la aplicación: no puede desincronizarse,
> y los cincuenta y pico de lugares que muestran `curso.nombre` siguen leyendo
> lo mismo.
>
> **La modalidad no es una tabla padre**, y es deliberado: en una técnica el
> ciclo básico (1° a 3°) no pertenece a ninguna, así que un padre obligaría a
> inventarle una o a soportar igual el curso sin padre. Ver RF-02.2.
>
> **El UNIQUE va sobre las partes y no sobre el nombre** —es lo mismo, porque
> el nombre se deriva de ellas— y así el índice no depende de una columna
> generada, que Postgres no permite encadenar. Incluye la modalidad, así que
> dos carreras pueden tener cada una su `1°A`.

### `carro`
| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| nombre | VARCHAR(100) | NOT NULL, CHECK `btrim(nombre) <> ''` |
| descripcion | TEXT | |
| dado_de_baja | BOOLEAN | NOT NULL DEFAULT false |
| fecha_baja | TIMESTAMPTZ | |
| | | UNIQUE (`clave_texto(nombre)`) WHERE `dado_de_baja = false` |
| | | CHECK: las dos columnas de la baja van juntas o no van |

> **La baja es lógica, no un DELETE** (migración 014). El nombre del carro vive
> congelado en `historico_uso_equipo.carro_nombre_snapshot` de cada máquina que
> tuvo adentro, y borrarlo dejaría ese histórico hablando de algo que el sistema
> ya no puede explicar. Además `equipo.carro_id` no tiene `ON DELETE`: borrar el
> padre sería un error de clave foránea contra un equipo vivo.
>
> **El índice único es parcial sobre los vivos**, con el mismo criterio que la
> 005 usó para el número de serie y el zócalo: retirar un carro libera su
> nombre, porque para el usuario dar de baja es sacar del medio, y que el nombre
> del retirado siga bloqueando el del reemplazo convierte una baja en un
> problema a resolver con un nombre inventado.
>
> Sólo se permite con el carro **vacío**: ver RF-03.1.

> **Qué es un carro, literalmente**: un mueble metálico con ruedas y zócalos
> numerados donde las notebooks se guardan y se cargan cuando no se usan. Está
> siempre en el laboratorio de informática.
>
> **La cantidad de zócalos varía de un carro a otro** y el modelo no la
> presupone en ningún lado: no hay columna de capacidad, ni tope en el
> `identificador` —solo que sea un entero—, ni constraint que cuente equipos
> por carro.
>
> Eso explica el modelo mejor que cualquier otra cosa: `equipo.identificador`
> **es el número del zócalo**. Por eso `UNIQUE (carro_id, identificador)` y no
> un único global —el zócalo 7 existe en cada carro— y por eso la etiqueta
> "PC 7" le sirve a alguien parado frente al mueble buscando cuál sacar.
>
> El `ADMIN` edita `nombre`/`descripcion` en cualquier momento.

### `espacio`

| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| ciclo_lectivo_id | UUID | FK a ciclo_lectivo.id, NOT NULL |
| nombre | VARCHAR(80) | NOT NULL, no vacío; único por ciclo según `clave_texto` |
| archivado | BOOLEAN | NOT NULL DEFAULT false |

Un espacio no tiene año de curso, división ni modalidad. `contenedor_de_materia`
expone un curso o un espacio con una forma común para reservas y reportes. Su
materia interna se crea en la misma transacción y se mantiene desde el espacio.

### `materia`

Desde la migración 032, `interna_de_espacio BOOLEAN NOT NULL DEFAULT false`
identifica la materia creada por el propio espacio. Un CHECK exige `espacio_id`
cuando es interna y un índice único parcial permite como máximo una por espacio.
La migración reconoce las coincidencias de nombre normalizado y crea la interna
si falta; no elimina materias adicionales ni reconstruye reservas borradas.
El trigger impide borrarla directamente, cambiarle el espacio o quitarle la marca.
Su nombre debe coincidir con el del espacio. El borrado legítimo del espacio puede
propagarse por FK; renombrarlo conserva el ID de su interna. Las rutas genéricas
rechazan editar o eliminar una interna con 409. El clonado anual copia la marca.

| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| curso_id | UUID | FK → curso.id **ON DELETE CASCADE**, NULL si corresponde a un espacio |
| espacio_id | UUID | FK → espacio.id **ON DELETE CASCADE**, NULL si corresponde a un curso |
| interna_de_espacio | BOOLEAN | NOT NULL DEFAULT false; sólo con espacio y única por espacio |
| nombre | VARCHAR(100) | NOT NULL |
| nombre_norm | VARCHAR(100) | GENERATED ALWAYS AS `translate(lower(nombre), 'áéíóúüñ', 'aeiouun')` STORED |
| archivado | BOOLEAN | NOT NULL DEFAULT false |
| | | UNIQUE (curso_id, `clave_texto(nombre)`) — índice `ux_materia_curso_nombre` |

> `nombre_norm` es la forma canónica del nombre —sin mayúsculas ni acentos—
> contra la que se cruzan las marcas de preferencia de `equipo_preferencia`
> (RF-03.21). Se resuelve con `translate()` y **no con `unaccent()`**: esa
> función vive en una extensión, depende de un diccionario y por eso no es
> IMMUTABLE, así que no se puede usar ni en una columna generada ni en un
> índice.

> **La unicidad va sobre `clave_texto(nombre)`, no sobre `nombre`**
> (migraciones 010 y 011). Ver §Unicidad de texto más abajo: es la misma regla
> que rige para carros, equipos sueltos, licencias y números de serie. No es
> un problema estético: la materia es la unidad sobre la que se reserva
> (RF-04.1) y a la que se asigna un docente (RF-02.6), así que dos filas para la
> misma materia parten sus reservas y sus docentes en dos mitades que nadie ve
> juntas — el docente elige una de dos opciones idénticas en pantalla y el
> reporte de uso cuenta cada mitad por separado. Mismo criterio que
> `ux_curso_ciclo_nombre` para `curso`.
>
> `idx_materia_nombre_norm` **no** es redundante con el índice único: éste es
> compuesto, arranca por `curso_id` y va sobre otra expresión, así que no sirve
> para la búsqueda por nombre suelto de RF-03.21. `nombre_norm` se conserva
> justamente para eso — es lo que cruza las marcas de preferencia de equipo.
>
> **Antes de desambiguar, la 010 limpia los espacios de más** de todos los
> nombres («Educación  Física» → «Educación Física»). Un espacio doble no es un
> dato sino un accidente de una planilla o un copiado, y sin limpiarlo primero
> el desempate lo trata como un nombre más: puede dejarle el nombre limpio a la
> fila malformada y ponerle el sufijo a la correcta.
>
> **La 010 no borra los duplicados que ya estaban: los renombra** («Matemática
> (2)»). Una materia duplicada puede tener reservas, docentes y pedidos
> colgando, y una migración que corre sola al arrancar el contenedor no puede
> llevárselos puestos. El nombre limpio se lo queda **la más usada** —se cuentan
> `docente_materia`, `reserva_grupo` y `regla_recurrencia`—, porque renombrar la
> fila que está en uso para dejarle el nombre bueno a una copia huérfana le
> cambia el nombre a la materia que aparece en las reservas ya hechas.

> **Edición y eliminación mientras el ciclo está activo (RF-02.11):** `nombre`
> se puede editar en cualquier momento, revalidando el patrón y la unicidad. La
> eliminación (hard delete) solo se permite si no hay ninguna `reserva_grupo`
> con esa `materia_id` — para un curso, si ninguna de sus materias tiene
> reservas. Se comprueba con una consulta de existencia antes del `DELETE`, no
> con una constraint. Al eliminar un curso, sus materias se van en cascada (y
> con ellas sus `docente_materia`).

### `docente_materia`
| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| usuario_id | UUID | FK → usuario.id **ON DELETE CASCADE**, NOT NULL |
| materia_id | UUID | FK → materia.id **ON DELETE CASCADE**, NOT NULL |
| rol | VARCHAR(10) | NOT NULL, CHECK IN ('TITULAR','SUPLENTE') |
| | | UNIQUE (usuario_id, materia_id) |

```sql
CREATE INDEX idx_docente_materia_usuario ON docente_materia (usuario_id);
CREATE INDEX idx_docente_materia_materia ON docente_materia (materia_id);
CREATE INDEX idx_curso_ciclo             ON curso (ciclo_lectivo_id);
CREATE INDEX idx_materia_curso           ON materia (curso_id);
```

> `usuario_id` en `CASCADE`: si el usuario se elimina definitivamente, el
> vínculo pierde todo sentido — no hay nada que preservar acá, a diferencia de
> las reservas, que tienen `nombre_docente_snapshot`. En la práctica casi nunca
> dispara solo, porque dar de baja a un docente (RF-02.8) ya elimina sus filas
> como parte del mismo flujo.
>
> **Solo pueden asignarse docentes con `estado = APROBADA`.** Lo valida la capa
> de aplicación: Postgres no tiene un CHECK que mire otra tabla.

### `equipo`
Todo lo que la institución presta, en una sola tabla: las computadoras de un
carro y también proyectores, cargadores o notebooks sueltas (RF-03.15).

| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| carro_id | UUID | FK → carro.id, NULL en los equipos sueltos |
| identificador | INTEGER | NULL en los equipos sueltos |
| nombre | VARCHAR(100) | NULL en los equipos de carro, CHECK no vacío ni con espacios al borde |
| tipo | VARCHAR(50) | NOT NULL DEFAULT 'PC', CHECK no vacío ni con espacios al borde |
| numero_serie | VARCHAR(50) | NULL, único entre los equipos vivos, CHECK no vacío y en forma canónica |
| freezado | BOOLEAN | NOT NULL DEFAULT false |
| cpu | VARCHAR(100) | NULL |
| ram | VARCHAR(20) | NULL |
| sistema_operativo | VARCHAR(50) | NULL |
| software_instalado | TEXT | NULL |
| estado | VARCHAR(25) | NOT NULL DEFAULT 'DISPONIBLE', CHECK IN ('DISPONIBLE','EN_MANTENIMIENTO','FUERA_DE_SERVICIO') |
| reservable | BOOLEAN | NOT NULL DEFAULT true |
| es_computadora | BOOLEAN | NOT NULL DEFAULT false |
| dado_de_baja | BOOLEAN | NOT NULL DEFAULT false |
| fecha_baja | TIMESTAMPTZ | NULL |
| fecha_alta | TIMESTAMPTZ | NOT NULL DEFAULT now() |
| | | Único (carro_id, identificador) entre los equipos vivos |
| | | CHECK `chk_equipo_identificable` |

```sql
-- Las dos formas de existir: en un carro con número, o suelto con nombre.
CONSTRAINT chk_equipo_identificable CHECK (
    (carro_id IS NOT NULL AND identificador IS NOT NULL)
    OR
    (carro_id IS NULL AND nombre IS NOT NULL)
)

CREATE INDEX idx_equipo_carro_estado ON equipo (carro_id, estado);
CREATE INDEX idx_equipo_sueltos      ON equipo (tipo, nombre) WHERE carro_id IS NULL;

-- Las tres unicidades del equipo son índices PARCIALES: valen entre los
-- equipos que siguen en el inventario y no cuentan a los dados de baja.
-- Un equipo que sale del inventario devuelve su nombre, su serie y su
-- zócalo, y la misma máquina se puede volver a cargar (migración 005).
CREATE UNIQUE INDEX ux_equipo_suelto_nombre
    ON equipo (lower(nombre)) WHERE carro_id IS NULL AND dado_de_baja = false;
CREATE UNIQUE INDEX ux_equipo_numero_serie
    ON equipo (numero_serie) WHERE dado_de_baja = false;
CREATE UNIQUE INDEX ux_equipo_carro_identificador
    ON equipo (carro_id, identificador) WHERE dado_de_baja = false;
```

> **Una sola tabla para todo lo prestable, y no es un detalle de
> implementación.** "Qué hay afuera del laboratorio" (RF-08) tiene que ser una
> sola lista: con dos clases de cosa, el préstamo necesitaría dos referencias,
> el mostrador dos consultas y el barrido dos recorridos. Compartiendo entidad,
> un proyector queda prestable, reclamable, liberable y —si es reservable—
> reservable, sin una línea nueva en ninguno de esos flujos.
>
> El `CHECK` de identificabilidad es lo que impide la fila sin sentido: un
> equipo sin carro y sin nombre no se puede nombrar en ninguna pantalla.

> `identificador` es el número del zócalo, único **dentro de su carro** — dos
> carros pueden tener cada uno una "PC 27". `numero_serie` es distinto: es el
> de fábrica, **único en toda la institución**. Y a pesar del nombre **es texto**,
> porque los códigos de fábrica llevan letras (`5CD1234ABC`); un tipo numérico
> haría imposible cargar el número que dice la etiqueta. Se guarda normalizado
> (mayúsculas, sin espacios al borde) y la base lo exige con un CHECK: sin
> forma canónica, la misma máquina cargada dos veces con distinta caja son dos
> filas distintas para el `UNIQUE`.

> `es_computadora` es la pregunta que decide **qué se le pide a este equipo**:
> los cinco campos de la ficha técnica —`freezado`, `cpu`, `ram`,
> `sistema_operativo`, `software_instalado`— y las cuentas de acceso
> (`equipo_cuenta`, RF-03.22). Un cargador no tiene nada de eso; una notebook
> suelta lo tiene todo y hasta la 006 no había dónde anotarlo.
>
> **No reemplaza a `tipo` ni lo duplica.** `tipo` dice *qué es* y sigue siendo
> libre; esto dice *qué se le pregunta*. Y no se llama `es_notebook` porque lo
> que agrupa a una notebook, una tablet y una PC de escritorio que no vuelve al
> carro es tener ficha técnica y una cuenta con la que se entra, no el formato.
>
> Es una columna y no una deducción de `tipo` por la misma razón por la que
> `tipo` es libre: sobre texto que escribe una persona, "Note book", "Notebook
> HP" y "Ultrabook" son la misma cosa para quien las escribió y tres cadenas
> distintas para cualquier `LIKE`. Lo de un carro nace en `true`; lo suelto, en
> `false` hasta que alguien lo marque.

> `tipo` es **texto libre y no un enum**: la lista de cosas que presta una
> institución no es la de otra, y agregar una categoría nueva no puede exigir
> tocar el sistema. El formulario sugiere los tipos ya cargados para que no
> convivan "PROYECTOR" y "Proyector".

> `freezado` indica si el equipo tiene Deep Freeze (u otro software
> equivalente) instalado. Es **metadata informativa**: no restringe reservas ni
> ningún otro flujo. Se muestra a todos los usuarios autenticados, junto con
> `software_instalado` y `estado`, porque un docente los necesita para elegir
> qué reservar (RF-03.7).

> `dado_de_baja` / `fecha_baja`: el "eliminar" de la interfaz es un **soft
> delete**. La fila permanece porque `incidencia`, `reserva` y `prestamo` la
> referencian por FK, y esa historia no se pierde. Un hard delete exigiría
> borrar en cascada todo ese historial.
>
> Lo que la fila **no** retiene son los identificadores: nombre, número de
> serie y zócalo quedan libres al darla de baja, porque las tres unicidades
> son índices parciales con `WHERE dado_de_baja = false`. Sin eso el soft
> delete se filtraría a la cara del usuario —"ya existe un equipo con ese
> número de serie", y el equipo que lo tiene no aparece en ninguna pantalla—,
> y no habría forma de volver a cargar una máquina que se dio de baja, por
> ejemplo la notebook de un carro que pasa a ser un equipo suelto porque tiene
> otro hardware.

### `equipo_cuenta`
Con qué cuenta de usuario se entra a cada equipo (RF-03.22). Una notebook no se
abre sola, y sin esto ese dato vive en la memoria de una persona y en un papel.

Cargar cuentas es **opcional**: un equipo sin ninguna es un equipo del que no
anotamos nada, no un equipo mal cargado.

| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| equipo_id | UUID | FK → equipo.id ON DELETE CASCADE, NOT NULL |
| usuario | VARCHAR(100) | NOT NULL, CHECK no vacío ni con espacios al borde |
| usuario_normalizado | VARCHAR(100) | GENERATED ALWAYS AS `lower(btrim(usuario))` STORED |
| clase | VARCHAR(30) | NOT NULL, CHECK no vacía ni con espacios al borde |
| privilegio | VARCHAR(20) | NOT NULL, CHECK IN ('COMUN','ADMINISTRADOR') |
| tiene_password | BOOLEAN | NOT NULL |
| password_cifrada | TEXT | NULL |
| visibilidad | VARCHAR(20) | NOT NULL DEFAULT 'SOLO_ADMIN', CHECK IN ('PUBLICA','SOLO_ADMIN') |
| notas | TEXT | NULL |
| creada_en | TIMESTAMPTZ | NOT NULL DEFAULT now() |
| actualizada_en | TIMESTAMPTZ | NOT NULL DEFAULT now() |
| | | UNIQUE (equipo_id, usuario_normalizado) |
| | | CHECK `chk_equipo_cuenta_password_coherente` |

```sql
-- Una cuenta que no pide contraseña no puede traer una guardada: sería un
-- dato que contradice al otro, y la pantalla tendría que elegir a cuál creerle.
CONSTRAINT chk_equipo_cuenta_password_coherente
    CHECK (tiene_password OR password_cifrada IS NULL)

-- Dos cuentas con el mismo nombre en la misma máquina no existen. Se compara
-- por la columna generada para que "Alumno" y "alumno" no entren las dos; se
-- guarda `usuario` con su caja original porque es lo que hay que tipear.
CONSTRAINT ux_equipo_cuenta_usuario UNIQUE (equipo_id, usuario_normalizado)
```

> **Tabla aparte y no columnas en `equipo`**, porque una misma máquina tiene
> varias: la cuenta del alumno y la de administración conviven en la misma
> notebook. No hace falta un índice por `equipo_id`: el UNIQUE ya crea uno
> compuesto que empieza por esa columna, y listar las cuentas de un equipo es
> exactamente esa búsqueda.

> **`tiene_password` y `password_cifrada` son dos cosas distintas, porque hay
> TRES estados y no dos**: la cuenta libre que no pide nada, la que pide una
> contraseña que tenemos anotada, y la que pide una que no sabemos
> (`tiene_password = true` con `password_cifrada` en NULL). Sin el tercero, "no
> tiene contraseña" y "no sabemos la contraseña" se muestran igual — y esa
> confusión termina con alguien parado frente a una máquina que no abre.

> **La contraseña se guarda cifrada, no hasheada** (AES-256-GCM, clave en
> `CUENTAS_SECRET`). A un hash no se le puede preguntar cuál era la contraseña,
> y acá el punto entero es poder leerla. Lo que el cifrado protege es la
> **copia del archivo** —el volcado de `make backup` no es la lista de
> contraseñas de toda la institución—, no al servidor, donde la clave vive en
> el mismo `.env`. Quién puede ver cada contraseña es control de acceso y vive
> en la aplicación, no acá.

> **Las cuentas administrativas deben ser `SOLO_ADMIN`.** La migración 036
> restringe las filas anteriores y agrega un CHECK que impide publicarlas. Las
> cuentas comunes pueden reservarse también. La contraseña se revela por separado
> y se audita; la existencia de la cuenta y su privilegio siguen siendo visibles.

> **`clase` es texto libre**, por el mismo criterio que `equipo.tipo`: "local" y
> "Microsoft" no agotan nada. Una escuela que corre RedHat tiene cuentas de
> Linux y otra usa Google Workspace, y con un enum cada una de esas realidades
> pediría una migración y un despliegue para poder anotarse. El formulario
> sugiere las clases ya cargadas.

> **No hay columna que diga si un equipo tiene cuentas.** Los listados la
> calculan con un `EXISTS` dentro de la misma consulta —una, no una por
> equipo— y la publican como `tieneCuentas`: es lo que decide si la pantalla
> ofrece "Cómo entrar", para no mandar a nadie al panel vacío de un cargador.

### `incidencia`
| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| equipo_id | UUID | FK → equipo.id, NOT NULL |
| reportado_por | UUID | FK → usuario.id **ON DELETE SET NULL**, NULL |
| descripcion | TEXT | NOT NULL |
| categoria | VARCHAR(50) | NULL, CHECK (NULL, o no vacía y sin espacios al borde) |
| gravedad | VARCHAR(10) | NOT NULL, CHECK IN ('LEVE','MODERADA','GRAVE') |
| fecha | TIMESTAMPTZ | NOT NULL DEFAULT now() |
| enviado_a_soporte | BOOLEAN | NOT NULL DEFAULT false |
| fecha_envio_a_soporte | TIMESTAMPTZ | NULL |
| estado | VARCHAR(20) | NOT NULL DEFAULT 'ABIERTA', CHECK IN ('ABIERTA','EN_REPARACION','ENVIADA_A_SOPORTE','RESUELTA') |

```sql
CREATE INDEX idx_incidencia_equipo ON incidencia (equipo_id);

-- Agrupar por tipo de falla sin distinguir mayúsculas (RF-06.7). Parcial
-- porque las no clasificadas se cuentan por separado.
CREATE INDEX idx_incidencia_categoria ON incidencia (lower(categoria)) WHERE categoria IS NOT NULL;

-- "La última incidencia de este equipo", que es lo que pide el listado de
-- equipos fuera de circulación (RF-06.6) por cada fila que muestra.
CREATE INDEX idx_incidencia_equipo_fecha ON incidencia (equipo_id, fecha DESC);
```

> `reportado_por` en `SET NULL`: el historial de la incidencia vale por sí
> mismo aunque se pierda el dato de quién la reportó.

> `categoria` es **texto libre y no un enum**, por el mismo criterio que
> `equipo.tipo`: cada institución rompe cosas distintas, y una lista cerrada
> haría que la primera falla no prevista pidiera un cambio de esquema para
> poder anotarse. Es una decisión con un costo asumido —"Batería" y "batería"
> son dos cadenas— que se compensa fuera de la base: el formulario sugiere las
> ya usadas y los reportes agrupan por `lower(categoria)`. El `CHECK` solo
> impide las dos formas de escribir "nada" que no son `NULL` (la cadena vacía
> y los espacios), para que exista **un** valor que signifique sin clasificar y
> no tres.
>
> `NULL` no es un dato faltante sino un estado real: una máquina que no
> enciende y que nadie diagnosticó todavía tiene una falla y ninguna
> categoría. Los reportes la cuentan aparte en vez de descartarla (RF-06.7).

### `licencia_software`
Licencias de software con vencimiento periódico, una por (equipo, software).
Ver RF-03.11 a RF-03.14.

| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| equipo_id | UUID | FK → equipo.id **ON DELETE CASCADE**, NOT NULL |
| nombre | VARCHAR(100) | NOT NULL, CHECK no vacío y sin espacios al borde |
| dias_duracion | INTEGER | NOT NULL, CHECK entre 1 y 3650 |
| dias_aviso | INTEGER | NOT NULL DEFAULT 1, CHECK entre 0 y 365 |
| fecha_vencimiento | DATE | **NULL** = a verificar |
| ultima_renovacion | DATE | NULL |
| vencimiento_fijado_por | UUID | FK → usuario.id **ON DELETE SET NULL**, NULL |
| vencimiento_fijado_en | TIMESTAMPTZ | NULL |
| avisado_previo_para | DATE | NULL |
| avisado_vencimiento_para | DATE | NULL |
| creada_en | TIMESTAMPTZ | NOT NULL DEFAULT now() |

```sql
CREATE UNIQUE INDEX ux_licencia_equipo_nombre ON licencia_software (equipo_id, lower(nombre));
CREATE INDEX idx_licencia_vencimiento ON licencia_software (fecha_vencimiento)
    WHERE fecha_vencimiento IS NOT NULL;
```

> **No hay ninguna columna con "los días que faltan".** El contador es
> `fecha_vencimiento - hoy`, calculado al leer (RF-03.12). Guardarlo obligaría
> a un job que lo decremente todos los días, y bastaría con que el servidor
> estuviera apagado uno para que quedara mal para siempre.

> **`fecha_vencimiento` NULL significa "todavía no se verificó", no "no vence
> nunca".** Es el estado real de una licencia cargada antes de poder sentarse
> delante de la máquina. Con la columna `NOT NULL`, la única salida sería
> inventar una fecha — y la tentación es "se renovó hoy", que falla en la
> dirección peligrosa: si en realidad vencía en tres días, el sistema regala
> treinta de silencio justo cuando tendría que avisar.

> **Las dos marcas de aviso guardan una FECHA, no un booleano:** la fecha de
> vencimiento para la que ya salió cada aviso. Eso hace idempotente al barrido
> sin estado extra ni resets — al renovar cambia `fecha_vencimiento`, las
> marcas dejan de coincidir solas y el ciclo nuevo vuelve a avisar. Reiniciar
> el proceso diez veces en un día manda un solo aviso.

> **`vencimiento_fijado_en` no es `ultima_renovacion`.** La primera es cuándo
> se escribió en el sistema; la segunda, cuándo se renovó de verdad. La
> diferencia cubre el caso habitual: "la renové el martes y lo cargué el
> jueves". `ultima_renovacion` queda `NULL` cuando el vencimiento se fijó por
> otro camino (por los días que faltan, o escribiendo la fecha), porque
> deducirla sería inventar un dato.

> **La unicidad es un índice funcional sobre `lower(nombre)` y no una columna
> normalizada**: acá el nombre se muestra en pantalla y en los correos, y
> pasarlo todo a minúsculas dejaría "autocad 2027" a la vista.

> **`vencimiento_fijado_por` en `SET NULL`** por lo mismo que
> `regla_recurrencia.creado_por`: sin política de borrado, eliminar
> definitivamente a un usuario (RF-01.9) muere con un 500 arrastrado por esta
> FK.

### `equipo_preferencia`
Qué materia prefiere cada equipo (RF-03.21). Ordena la lista y permite comparar
prioridades al solicitar un desplazamiento explícito con `equiposATomar`.
La marca por sí sola no modifica reservas ni oculta equipos. El servicio
revalida alcance, prioridades, anticipación y conflictos al crear la reserva.

| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| equipo_id | UUID | FK → equipo.id **ON DELETE CASCADE**, NOT NULL |
| materia_nombre | VARCHAR(100) | NOT NULL, CHECK no vacío y sin espacios en los bordes |
| materia_norm | VARCHAR(100) | GENERATED ALWAYS AS `translate(lower(materia_nombre), …)` STORED |
| anio | SMALLINT | NULL, CHECK entre 1 y 15 |
| modalidad | VARCHAR(80) | NULL, CHECK no vacía y sin espacios al borde |
| division | VARCHAR(12) | NULL, CHECK no vacía y sin espacios al borde |
| modalidad_norm | VARCHAR(80) | GENERATED, con COALESCE del NULL a cadena vacía |
| division_norm | VARCHAR(12) | GENERATED, igual |
| prioridad | SMALLINT | NOT NULL DEFAULT 1, CHECK entre 1 y 9 |
| curso_exacto | BOOLEAN | NOT NULL DEFAULT false; CHECK: si es true, anio no puede ser NULL |
| creada_en | TIMESTAMPTZ | NOT NULL DEFAULT now() |
| | | UNIQUE **NULLS NOT DISTINCT** (equipo_id, materia_norm, modalidad_norm, anio, division_norm, curso_exacto) |

```sql
CREATE INDEX idx_equipo_preferencia_materia ON equipo_preferencia (materia_norm);
CREATE INDEX idx_equipo_preferencia_equipo  ON equipo_preferencia (equipo_id);
```

> **El vínculo es por nombre y no una FK a `materia`.** `materia` es por curso y
> `ArchivarYClonar` la recrea con UUID nuevo cada año (RF-02.5); `curso`
> también. Una FK a cualquiera de las dos borraría todas las marcas el 31/12,
> que es justo cuando el Admin espera que sigan puestas. Por lo mismo el año y
> la división son **datos literales** y no una referencia a `curso`.
>
> El riesgo obvio de guardar texto —que el nombre se fragmente— se ataca por
> dos lados: el Admin **elige de la lista de nombres que ya existen** en vez de
> tipear (es el único que los escribe, porque quien se registra sólo los
> sugiere), y el cruce va por la columna normalizada, así que "Matemática" y
> "matematica" son la misma materia.

> **`NULLS NOT DISTINCT` no es un detalle de estilo.** Con el `UNIQUE` normal de
> SQL dos filas `(equipo, materia, NULL, NULL)` se consideran distintas entre
> sí, así que la misma marca sin curso se podría cargar infinitas veces.
> Disponible desde Postgres 15; este proyecto corre 16.

> **Reglas generales y cuál gana.** Con `curso_exacto=false`, `(NULL, NULL)` vale para toda materia con
> ese nombre; `(3, NULL)` para todo tercer año; `(3, 'B')` sólo para 3°B. Un
> mismo equipo puede tener varias, y al reservar **gana la más específica** —la
> que tiene más ejes puestos—; a igual especificidad, la prioridad más fuerte.
>
> **En reglas generales los ejes son independientes y opcionales** (migración 009): son los
> tres datos que tiene un curso, y la consulta que ordena los equipos los lee
> de sus COLUMNAS, no partiendo su nombre. El cruce de los dos textos va por
> las columnas generadas, así que **ignora tildes y mayúsculas** igual que el
> de la materia.
>
> Se fue la regla "una división sin año no significa nada": los ejes de ahora
> se sostienen cada uno solo. `NULLS NOT DISTINCT` sigue haciendo falta por
> `anio`, que es el único de los tres que puede ser NULL — las otras dos
> columnas del índice son generadas y nunca lo son.

> **`ON DELETE CASCADE`** porque una marca no significa nada sin su equipo: dar
> de baja la máquina se lleva sus marcas y no hay nada que preservar.

> **Curso concreto (migración 029).** Con `curso_exacto=true`, los tres ejes se
> comparan exactamente: año obligatorio, y modalidad/división NULL exige que
> el curso tampoco tenga ese atributo. Su especificidad es tres, incluso si
> carece de modalidad o división. La misma comparación se usa en equipos
> disponibles, desplazamientos, reposición y detección de marcas huérfanas.
> La validación de altas/ediciones exige una coincidencia no archivada en el
> ciclo activo; la marca se sigue guardando por nombre y atributos para
> sobrevivir a la clonación anual.
>
> Las filas anteriores reciben false y conservan todos sus datos y alcance.
> La reversión de 029 se rechaza mientras haya marcas concretas: quitar ese
> indicador podría ampliar sus prioridades sin querer. Requiere revisar y
> resolver esos alcances antes de bajar la migración.

### `regla_recurrencia`
El **patrón** temporal de una reserva que se repite: materia + día de semana +
horario + rango de fechas. No guarda los equipos — eso vive en los
`reserva_grupo` que la regla materializa, uno por ocurrencia.

| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| materia_id | UUID | FK → materia.id, NOT NULL |
| creado_por | UUID | FK → usuario.id **ON DELETE SET NULL**, NULL |
| dia_semana | VARCHAR(10) | NOT NULL, CHECK (`LUNES`…`VIERNES`) |
| hora_inicio | TIME | NOT NULL |
| hora_fin | TIME | NOT NULL, CHECK (hora_fin <> hora_inicio) |
| fecha_inicio | DATE | NOT NULL |
| fecha_fin | DATE | NOT NULL, CHECK (fecha_fin >= fecha_inicio) |

### Bloques que cruzan la medianoche

Las escuelas nocturnas dictan de 22:00 a 01:00. Eso era inexpresable mientras el esquema exigía `hora_fin > hora_inicio`: había que partir la clase en dos reservas —una hasta las 23:59 y otra desde las 00:00 del día siguiente— que el sistema trataba como cosas sin relación. Cancelar una dejaba la otra viva, los reportes contaban dos clases donde hubo una, y el equipo figuraba devuelto a medianoche.

La regla es la que cualquiera lee sin que se la expliquen:

| | Significa |
|---|---|
| `hora_fin > hora_inicio` | termina el mismo día |
| `hora_fin < hora_inicio` | **termina al día siguiente** |
| `hora_fin = hora_inicio` | inválido — lo rechaza el CHECK |

La igualdad podría querer decir "veinticuatro horas" y se rechaza igual: nadie escribe 08:00–08:00 buscando un día entero, y dejarlo pasar haría que el tope de duración contestara con un mensaje sobre las horas que no explica el verdadero problema, que es un tipeo.

> **Dónde vive la regla.** En la función `fin_de_pared(fecha, hora_inicio, hora_fin)`, que usan la constraint `EXCLUDE` de `reserva`, los barridos y todos los listados. Es `IMMUTABLE` porque sin eso Postgres no la acepta dentro del índice de la constraint. Su gemelo en Go es `domain.FinDePared`, y **las dos tienen que decir lo mismo**: si divergen, la aplicación acepta reservas que la base rechaza o —peor— deja pasar solapamientos que creía haber chequeado.

> **Lo que NO cruza la medianoche es `horario_admin`**, el horario de presencia de cada Admin: el cálculo de "¿hay alguien ahora?" es de un solo día, así que un Admin del turno noche declara dos tramos. La jornada de la institución sí cruza, porque contra ella se validan las reservas.

### `jornada_institucion`

Qué días y entre qué horas abre la escuela. Es la única tabla del sistema **sin dueño**: describe a la institución entera, no a una persona.

| Columna | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| dia_semana | VARCHAR(10) | NOT NULL, CHECK entre los siete días |
| hora_inicio | TIME | NOT NULL |
| hora_fin | TIME | NOT NULL, CHECK (hora_fin <> hora_inicio) |

> **Tabla vacía y día sin filas significan cosas opuestas.** Vacía = no hay horario declarado, y entonces no hay restricción. Con filas cargadas, un día sin filas es un día en que la escuela no abre. Por eso la validación lee la tabla completa y no solo el día que le preguntan (ver `PermiteReserva` en `availability/domain`).
>
> **Se reemplaza entera, en una transacción.** No hay alta ni baja de una fila suelta: la jornada es una sola decisión de siete días, y mientras se aplicaba por partes quedaba a la vista una jornada a medias que `PermiteReserva` ya estaba usando para aceptar o rechazar reservas. Los ids son nuevos en cada guardado, y eso no molesta a nadie: ninguna otra tabla los referencia.
>
> **De esta tabla también sale el corte de fin de jornada** del barrido de entregas: el fin más tardío del día, más una hora. Sin filas, se cae a `CIERRE_JORNADA` (ver `docs/11-operacion.md`).

> **Varias filas por día a propósito**: turno mañana y turno noche, con el mediodía afuera. El solapamiento se rechaza en la aplicación —igual que en `horario_admin` y por la misma razón: tabla chica, escritura casi nula, y una constraint `EXCLUDE` sobre `TIME` exigiría un tipo de rango que Postgres no trae.

> `dia_semana` admite los siete días. Lo sostiene un `CHECK` en la base y no
> solo el enum de Go: sin él, cualquier `INSERT` que no pase por la aplicación
> entra igual. Ojo con qué fija ese CHECK — el **vocabulario** del enum, no
> los días que la escuela abre. Eso último se declara aparte y se valida en la
> aplicación, porque cambia de una institución a otra y una constraint no es
> el lugar para un dato de configuración.

> **`creado_por` es nullable a propósito.** RF-01.9 permite eliminar
> definitivamente una cuenta para liberar su email, y lo asociado a ella pierde
> la referencia en vez de borrarse. Con esta FK `NOT NULL` y sin política de
> borrado, cualquier docente que hubiera creado una reserva recurrente quedaba
> imposible de eliminar: el `DELETE` moría con violación de FK y la API
> devolvía 500.

> **La relación con los equipos no se guarda acá.** Una tabla puente
> `regla_recurrencia ↔ equipo` sería información duplicada que solo se
> escribiría: cancelar "esta y las siguientes" (RF-04.6) se resuelve por
> `reserva_grupo.regla_recurrencia_id`, y qué equipos toca cada ocurrencia ya
> está en sus filas `reserva`.

### `reserva_grupo`
"La reserva" tal como la percibe el docente: una materia, una fecha, un
horario — independientemente de cuántos equipos incluya, y **sin restricción de
que todos pertenezcan al mismo carro**.

| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| materia_id | UUID | FK → materia.id, NOT NULL |
| creado_por | UUID | FK → usuario.id **ON DELETE SET NULL**, NULL |
| nombre_docente_snapshot | VARCHAR(200) | NOT NULL |
| fecha | DATE | NOT NULL |
| hora_inicio | TIME | NOT NULL |
| hora_fin | TIME | NOT NULL, CHECK (hora_fin <> hora_inicio) |
| estado | VARCHAR(25) | NOT NULL DEFAULT 'CONFIRMADA', CHECK IN ('CONFIRMADA','PARCIALMENTE_CANCELADA','CANCELADA','FINALIZADA','NO_RETIRADA') |
| version | BIGINT | NOT NULL DEFAULT 0, CHECK (version >= 0); revisión interna de escritura |
| regla_recurrencia_id | UUID | FK → regla_recurrencia.id **ON DELETE SET NULL**, NULL |
| creada_en | TIMESTAMPTZ | NOT NULL DEFAULT now() |
| recordatorio_enviado_en | TIMESTAMPTZ | NULL |

```sql
CREATE INDEX idx_reserva_grupo_materia    ON reserva_grupo (materia_id);
CREATE INDEX idx_reserva_grupo_creado_por ON reserva_grupo (creado_por);
CREATE INDEX idx_reserva_grupo_regla      ON reserva_grupo (regla_recurrencia_id) WHERE regla_recurrencia_id IS NOT NULL;

-- El barrido de recordatorios: las que todavía no se avisaron (RF-08.11).
CREATE INDEX idx_grupo_sin_recordar ON reserva_grupo (fecha, hora_inicio)
    WHERE recordatorio_enviado_en IS NULL AND estado = 'CONFIRMADA';
```

> `creado_por` en `SET NULL`: si el usuario se elimina definitivamente, la
> reserva sigue existiendo con su `nombre_docente_snapshot` intacto.

> `recordatorio_enviado_en` es un **instante y no un booleano** porque lo
> primero que se pregunta cuando alguien dice "no me llegó" es a qué hora
> salió. Vive en el grupo y no en cada `reserva`: el recordatorio es uno por
> clase, no uno por equipo.

> **`recordatorio_enviado_en` es la única marca que le queda al grupo.** Antes
> eran dos: la acompañaba `aviso_sin_retirar_en`, del aviso de los 15 minutos,
> que se retiró con él en la 1.18.0 (RF-08.20) y la migración 003 borró junto
> con su índice parcial.
>
> Que la liberación (RF-08.10) no tenga marca propia no es un olvido: no avisa
> nada, y su condición se recalcula sola contra la hora y las entregas
> registradas. Una marca ahí sería un estado que mantener sin nada que
> proteger.

**Regla de recálculo de `estado`** (se ejecuta cada vez que cambia el estado de
una `reserva` hija):

- Si quedan reservas `CONFIRMADA`, el grupo queda `PARCIALMENTE_CANCELADA`
  cuando también hay canceladas; en otro caso queda `CONFIRMADA`.
- Sin confirmadas, alguna `FINALIZADA` → grupo `FINALIZADA`, incluso si las
  otras se cancelaron o no se retiraron.
- Sin confirmadas ni finalizadas, alguna `NO_RETIRADA` → grupo `NO_RETIRADA`,
  incluso si las otras se cancelaron.
- Todas `CANCELADA` → grupo `CANCELADA`.
- Los grupos terminales no se reabren. Un grupo sin hijos conserva su estado.

La cancelación, el cambio de equipo, la entrega con reserva, la liberación y
la finalización coordinan el agregado en una transacción: bloquean primero
todos los grupos involucrados por ID y después sus reservas por ID, y releen
las filas antes de decidir. La escritura del hijo y el recálculo del grupo
se confirman juntos. `UPDATE` comprueba e incrementa `version`: una escritura
obsoleta se rechaza como conflicto (HTTP 409), conservando la cancelación y
sus datos. La versión es interna; no cambia el contrato de la API.

La migración **021** añade las versiones con valor inicial cero. Conserva los
datos existentes; no recalcula automáticamente grupos históricos.

### `reserva`

La migración 033 agrega `bloqueo_operacion_id UUID NULL`, con índice parcial.
Un CHECK lo exige en filas `BLOQUEO` y lo prohíbe en las normales. Una solicitud
nueva asigna la misma identidad a todos sus equipos. El trigger conserva esa
identidad al actualizar y toma el ID de la fila para un bloqueo individual que
no declara lote. Los bloqueos anteriores reciben su propio ID como operación:
no se deducen lotes por actor, fecha, horario ni motivo.

Desde la migración 030, `equipo_id` no puede cambiar si existe cualquier préstamo
vinculado a esa reserva, incluso devuelto. Otro trigger exige que el equipo de un
préstamo por reserva coincida con el de ésta. La aplicación coordina las escrituras
y compara el mapa `equiposEsperados` antes de entregar o liberar el lote.

La migración 034 protege las nuevas fechas e intervalos de `reserva`,
`reserva_grupo` y `regla_recurrencia` según el año de la materia. Calcula la última
ocurrencia real para una serie nocturna. El fin es exclusivo; el 31/12 a las 23:00
puede terminar a las 00:00 del 01/01, pero no a la 01:00. La migración no altera los
registros históricos ni impide cancelar o cerrar registros anteriores.

La ocupación de **un** equipo en **una** franja: es la unidad que protege la
constraint de anti-solapamiento. Para las reservas normales es "un equipo
dentro de un grupo"; para un bloqueo administrativo es una fila suelta, sin
grupo ni materia.

| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| reserva_grupo_id | UUID | FK → reserva_grupo.id **ON DELETE CASCADE**, NULL en los BLOQUEO |
| bloqueo_operacion_id | UUID | NOT NULL sólo para BLOQUEO; identidad de la solicitud |
| docente_id_historico | UUID | Sin FK, identidad estable para reportes; obligatoria en NORMAL |
| equipo_id | UUID | FK → equipo.id, NOT NULL |
| materia_id | UUID | FK → materia.id, NULL en los BLOQUEO |
| nombre_docente_snapshot | VARCHAR(200) | NULL en los BLOQUEO |
| fecha | DATE | NOT NULL |
| hora_inicio | TIME | NOT NULL |
| hora_fin | TIME | NOT NULL, CHECK (hora_fin <> hora_inicio) |
| estado | VARCHAR(15) | NOT NULL DEFAULT 'CONFIRMADA', CHECK IN ('CONFIRMADA','CANCELADA','FINALIZADA','NO_RETIRADA') |
| version | BIGINT | NOT NULL DEFAULT 0, CHECK (version >= 0); revisión interna de escritura |
| tipo | VARCHAR(20) | NOT NULL DEFAULT 'NORMAL', CHECK IN ('NORMAL','BLOQUEO') |
| motivo_bloqueo | TEXT | NULL en las NORMAL; NOT NULL y no vacío en las BLOQUEO |
| creado_por | UUID | FK → usuario.id **ON DELETE SET NULL**, NULL |
| creada_en | TIMESTAMPTZ | NOT NULL DEFAULT now() |
| cancelado_por | UUID | FK → usuario.id **ON DELETE SET NULL**, NULL |
| motivo_cancelacion | TEXT | NULL |
| cancelada_en | TIMESTAMPTZ | NULL |

```sql
-- Invariante: NORMAL siempre pertenece a un grupo y a una materia;
-- BLOQUEO nunca pertenece a un grupo ni a una materia, y siempre dice por qué.
ALTER TABLE reserva ADD CONSTRAINT chk_reserva_tipo_coherente CHECK (
  (tipo = 'NORMAL' AND reserva_grupo_id IS NOT NULL AND materia_id IS NOT NULL
   AND motivo_bloqueo IS NULL)
  OR
  (tipo = 'BLOQUEO' AND reserva_grupo_id IS NULL AND materia_id IS NULL
   AND motivo_bloqueo IS NOT NULL AND btrim(motivo_bloqueo) <> '')
);

CREATE EXTENSION IF NOT EXISTS btree_gist;

-- La garantía que sostiene todo el sistema: dos reservas confirmadas no
-- pueden pisarse sobre el mismo equipo. Es una constraint y no una
-- validación en Go a propósito — una validación se puede ganar por carrera y
-- esto no, y vale además contra cualquier cosa que escriba directo en la base.
--
-- Se usa `fecha + hora_inicio` (aritmética DATE + TIME, pura) en vez de
-- concatenar texto y castear: un EXCLUDE es un índice GiST por debajo y
-- Postgres exige que sus expresiones sean IMMUTABLE. El cast de texto a
-- timestamp depende de DateStyle, así que es STABLE y la constraint se
-- rechaza con "functions in index expression must be marked IMMUTABLE".
--
-- El WHERE deja fuera las canceladas, finalizadas y no retiradas: una franja
-- que se liberó tiene que poder volver a reservarse.
ALTER TABLE reserva ADD CONSTRAINT no_solapamiento
  EXCLUDE USING gist (
    equipo_id WITH =,
    tsrange(fecha + hora_inicio, fecha + hora_fin) WITH &&
  )
  WHERE (estado = 'CONFIRMADA');

CREATE INDEX idx_reserva_equipo_fecha ON reserva (equipo_id, fecha);
CREATE INDEX idx_reserva_creado_por   ON reserva (creado_por);
CREATE INDEX idx_reserva_grupo        ON reserva (reserva_grupo_id) WHERE reserva_grupo_id IS NOT NULL;
CREATE INDEX idx_reserva_materia      ON reserva (materia_id) WHERE materia_id IS NOT NULL;

-- El mostrador arma su pantalla con las confirmadas de hoy (RF-08.15).
CREATE INDEX idx_reserva_confirmadas_del_dia ON reserva (fecha, hora_inicio) WHERE estado = 'CONFIRMADA';
```

> `fecha`/`hora_inicio`/`hora_fin` se duplican de `reserva_grupo` hacia
> `reserva` a propósito: el `EXCLUDE` necesita filtrar por `equipo_id` + rango
> horario sin depender de un JOIN.

> `reserva_grupo_id` en `CASCADE`: al archivar un ciclo lectivo basta con
> `DELETE FROM reserva_grupo WHERE materia_id IN (...)` — las filas `reserva`
> hijas se van solas, sin necesitar dos sentencias en el orden correcto.

> **Por qué `BLOQUEO` no lleva `materia_id` ni `reserva_grupo_id`:** no es la
> reserva de un docente para dar clase, es un Admin tomando equipos concretos
> en un rango horario. Forzarlo a pertenecer a una materia no significaría
> nada.
>
> **Y por qué en cambio SÍ lleva `motivo_bloqueo`, obligatorio:** ese es el
> lugar donde una reserva normal tiene su materia. Sin él, un bloqueo es un
> rato ocupado sin explicación — y el caso más común es bloquear con
> anticipación, cuando todavía no hay ninguna reserva que cancelar y por lo
> tanto ningún `motivo_cancelacion` donde el porqué pudiera quedar escrito. El
> `CHECK` lo exige en los dos sentidos: obligatorio en los `BLOQUEO`,
> prohibido en las `NORMAL`, para que no haya dos lugares donde decir para qué
> es una franja.

> **`reserva` ya no tiene `avisado_equipo_no_disponible_en`.** La eliminó la
> migración 004 junto con el aviso que la usaba: era la marca de "a esta reserva
> ya le avisamos que le falta una máquina", y ese aviso se retiró porque deducía
> un problema que el sistema no podía confirmar —una PC que no volvió a horario no
> es necesariamente una PC que va a faltar en la clase siguiente—. El recorte
> completo de avisos está en `01-requisitos.md` RF-05; acá interesa que la columna
> no existe, ni en el esquema ni en la entidad.

### `prestamo`
La custodia física de un equipo: quién lo tiene **ahora**. Ver RF-08.

| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| equipo_id | UUID | FK → equipo.id, NOT NULL |
| reserva_id | UUID | FK → reserva.id **ON DELETE SET NULL**, NULL = préstamo sin reserva o desvinculado al cerrar el ciclo |
| entregado_a_usuario_id | UUID | FK → usuario.id **ON DELETE SET NULL**, NULL |
| entregado_a_nombre | VARCHAR(200) | NOT NULL, CHECK no vacío y sin espacios al borde |
| retirado_por | VARCHAR(200) | NULL, CHECK no vacío y sin espacios al borde |
| destino | TEXT | NULL = no se anotó a dónde iba |
| devolucion_estimada | TIMESTAMPTZ | NULL = no se pactó hora |
| entregado_por | UUID | FK → usuario.id **ON DELETE SET NULL**, NULL |
| entregado_en | TIMESTAMPTZ | NOT NULL DEFAULT now() |
| devuelto_en | TIMESTAMPTZ | **NULL = la máquina sigue afuera**, CHECK ≥ `entregado_en` |
| recibido_por | UUID | FK → usuario.id **ON DELETE SET NULL**, NULL |
| observaciones | TEXT | NULL |
| avisado_cierre_para | DATE | NULL |

```sql
CREATE UNIQUE INDEX ux_prestamo_abierto ON prestamo (equipo_id) WHERE devuelto_en IS NULL;
CREATE INDEX idx_prestamo_abiertos ON prestamo (entregado_en) WHERE devuelto_en IS NULL;
CREATE INDEX idx_prestamo_equipo   ON prestamo (equipo_id, entregado_en DESC);
CREATE INDEX idx_prestamo_reserva  ON prestamo (reserva_id) WHERE reserva_id IS NOT NULL;
```

> **`prestamo` no es `reserva`, y esa es la razón de que exista la tabla.** La
> reserva es el derecho a usar un equipo en una franja; el préstamo es dónde
> está la máquina. Existen por separado: hay reservas que nadie vino a buscar,
> préstamos sin reserva (alguien pide una máquina para un trámite) y préstamos
> que sobreviven a su reserva (la clase terminó y el equipo no volvió).

> **El índice único parcial es la garantía que el papel no puede dar:** un
> equipo no puede tener dos préstamos abiertos. Es parcial
> (`WHERE devuelto_en IS NULL`) para conservar el historial completo — la misma
> máquina prestada cien veces son cien filas, pero como mucho una abierta.

> **No hay ninguna columna en `equipo` que diga "prestado".** El estado se
> deriva de si existe un préstamo abierto, por la misma razón que el contador
> de licencias no se guarda: lo que se duplica se desincroniza.

> **`entregado_a_nombre` va siempre, aunque haya `entregado_a_usuario_id`.** Es
> un snapshot, igual que `reserva_grupo.nombre_docente_snapshot`: si la cuenta
> se elimina definitivamente (RF-01.9), el registro tiene que seguir diciendo
> quién se llevó la máquina. Y el usuario es opcional porque quien pide un
> equipo para un trámite puede no tener cuenta.

> **`retirado_por` se guarda al lado de `entregado_a_nombre`, no en su lugar**
> (RF-08.19). Quien responde por el equipo es el docente que reservó; que mande
> a un alumno o a un colega a buscarlo es lo habitual y se anota aparte. Es
> texto libre y no una FK porque casi nunca es alguien con cuenta.

> **`reserva_id` en `SET NULL` y no `CASCADE`:** al archivar un ciclo lectivo
> se borran físicamente sus reservas (§3), y el registro de que alguien se
> llevó una máquina vale por sí mismo aunque la reserva que lo originó ya no
> exista. Mismo criterio que `notificacion.reserva_id`.

> **La marca del barrido.** `avisado_cierre_para` existe para que el corte de
> fin de jornada salga una sola vez por préstamo. Lo único que importa es si
> está puesta o no; la fecha que guarda sirve para saber de qué jornada fue,
> no para decidir si vuelve a salir.
>
> **Era una de dos.** `avisado_demora_en`, la del reclamo de devolución, se
> retiró en la 1.18.0 junto con ese aviso (RF-08.12) — y con ella su índice
> parcial, que seguía costando en cada escritura de una de las tablas más
> movidas del sistema. Lo mismo con `reserva_grupo.aviso_sin_retirar_en` y
> RF-08.20. Ver la migración `003_barrido_sin_admin.sql`.

### `prestamo_contexto_academico` (migración 031)

Una constancia por entrega vinculada a una reserva. La captura se crea en la misma
operación SQL que el préstamo y se conserva abierta o devuelta, aunque después se
renombre la materia o el cierre anual elimine la reserva.

| Campo | Tipo | Restricciones |
|---|---|---|
| prestamo_id | UUID | PK y FK a `prestamo.id`, `ON DELETE CASCADE` |
| reserva_id_original | UUID | NOT NULL, dato histórico sin FK |
| materia_id | UUID | NOT NULL, dato histórico sin FK |
| materia_nombre | VARCHAR(100) | NOT NULL, no vacío |
| contenedor_id | UUID | NOT NULL, dato histórico sin FK |
| contenedor_tipo | TEXT | `CURSO` o `ESPACIO` |
| contenedor_nombre | VARCHAR(100) | NOT NULL, no vacío |
| curso_anio | SMALLINT | Obligatorio para CURSO, NULL para ESPACIO |
| curso_division | VARCHAR(12) | NULL en espacios o cuando no corresponde |
| modalidad | VARCHAR(80) | NULL cuando no corresponde |
| ciclo_id | UUID | NOT NULL, dato histórico sin FK |
| ciclo_anio | SMALLINT | NOT NULL |
| reconstruido | BOOLEAN | NOT NULL DEFAULT false |

Sólo tiene FK hacia el préstamo: ninguna eliminación académica debe borrar o
reinterpretar la constancia. No equivale a un catálogo duplicado que deba
sincronizarse; representa los datos de aquella entrega. El DTO la expone como
`contextoAcademico`. El destino de una entrega por reserva se completa a partir
del curso o espacio, conservando un destino anterior escrito por el operador.

La migración reconstruye los préstamos abiertos o devueltos cuya reserva todavía
existe y marca `reconstruido=true`. No infiere vínculos a partir de nombres libres,
responsables o fechas. Un préstamo sin reserva permanece sin contexto académico.
La bajada de 031 se bloquea mientras haya constancias para evitar perder historia.

### `notificacion`
| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| usuario_id | UUID | FK → usuario.id **ON DELETE CASCADE**, NOT NULL |
| reserva_id | UUID | FK → reserva.id **ON DELETE SET NULL**, NULL |
| sobre_usuario_id | UUID | FK → usuario.id **ON DELETE CASCADE**, NULL |
| pedido_id | UUID | NULL, referencia de tarea para pedidos; sin FK |
| hilo_id | UUID | NULL, referencia de tarea para conversaciones; sin FK |
| mensaje | TEXT | NOT NULL |
| tipo | VARCHAR(30) | NOT NULL DEFAULT 'GENERAL', CHECK IN ('GENERAL','DOCENTE_PENDIENTE','RESERVA_CANCELADA','LICENCIA_POR_VENCER','EQUIPO_SIN_DEVOLVER','PEDIDO_DE_LIBERACION','PEDIDO_DE_MATERIA','PEDIDO_DE_MATERIA_RESUELTO','SUGERENCIA','SUGERENCIA_RESPONDIDA') |
| estado | VARCHAR(10) | NOT NULL DEFAULT 'NO_LEIDA', CHECK IN ('NO_LEIDA','LEIDA') |
| creada_en | TIMESTAMPTZ | NOT NULL DEFAULT now() |
| leida_en | TIMESTAMPTZ | NULL |

```sql
CREATE INDEX idx_notif_usuario_estado ON notificacion (usuario_id, estado);
CREATE INDEX idx_notif_sobre_usuario  ON notificacion (sobre_usuario_id, tipo) WHERE sobre_usuario_id IS NOT NULL;
```

> `usuario_id` en `CASCADE`: acá el destinatario es la razón de ser de la fila
> — si su cuenta se elimina, sus notificaciones no le sirven a nadie más.
>
> `sobre_usuario_id` es **de quién habla** el aviso, no a quién va: un Admin
> recibe "hay una cuenta esperando aprobación" y esta columna dice cuál. Es lo
> que permite cerrar ese aviso cuando la cuenta se resuelve, sin leer el texto
> del mensaje. `CASCADE` por lo mismo: si esa cuenta se elimina, el aviso sobre
> ella deja de tener sentido.
>
> `reserva_id` apunta a la fila `reserva` (un equipo puntual), no al grupo —
> así el aviso puede ser específico aunque el resto del grupo siga confirmado.
> Va en `SET NULL` **por necesidad, no por prolijidad**: al archivar un ciclo
> sus `reserva` se eliminan físicamente (§3), y sin esta política el `DELETE`
> fallaría por violación de FK. El `mensaje` ya tiene el texto completo, así
> que la notificación sigue siendo legible con la referencia en `NULL`.

> `tipo` **sí** es un enum, a diferencia del tipo de equipo o la categoría de
> falla: sobre él decide el sistema —qué acción ofrecer, qué avisos
> deduplicar—, no la institución. La pantalla elige el botón por este campo y
> nunca leyendo el mensaje: cambiar una redacción no puede romper una acción.

> **`RESERVA_NO_RETIRADA` y `RESERVA_POR_COMENZAR` ya no son tipos de aviso.**
> Se retiraron con las notificaciones que los usaban: el aviso de los 15 minutos
> (RF-08.20) y el de "una PC tuya puede no estar" (RF-08.22). Las migraciones
> 003 y 004 los sacaron del `CHECK` y convirtieron a `GENERAL` las
> notificaciones viejas que los tenían — que se conservan, porque son el
> historial de alguien y su `mensaje` sigue diciendo algo cierto sobre lo que
> pasó ese día.
>
> Ojo con el homónimo: **`NO_RETIRADA` sigue existiendo como estado de una
> `reserva`** (RF-08.10), y no tiene nada que ver. Aquello era un tipo de
> notificación; esto es lo que le pasa a la reserva que nadie retiró.

> **El pedido de liberación es un mensaje, sin negociación dentro del sistema.**
> No modifica la reserva ni concede prioridad. Desde 023, `pedido_liberacion`
> reclama una clave única `(reserva_id, solicitante_id, fecha)` en la misma
> transacción que el evento. La notificación no sostiene esa unicidad: leerla,
> borrarla o demorar su entrega no permite repetir el reclamo del día.
>
> `sobre_usuario_id` es de quién **habla** el aviso, y acá eso es **quien pide**,
> no el destinatario: el aviso le llega al dueño y trata sobre el otro docente.
> Es el mismo uso que en "hay una cuenta esperando aprobación".

### `preferencia_email`
Qué copias por correo quiere recibir cada persona (RF-05.13). Guarda el canal,
nunca el aviso: lo que se apaga acá sigue apareciendo en la campana.

| Campo | Tipo | Restricciones |
|---|---|---|
| usuario_id | UUID | FK → usuario.id **ON DELETE CASCADE**, NOT NULL, PK (con categoria) |
| categoria | VARCHAR(30) | NOT NULL, PK (con usuario_id), CHECK con las 15 configurables (9 personales + 6 de administración) |
| activa | BOOLEAN | NOT NULL |

> **La ausencia de fila no es "apagado": es "todavía no eligió".** Ahí manda el
> valor por defecto de la categoría, que vive en el código
> (`domain.CategoriaEmail.ActivaPorDefecto`) y no en la base — es una decisión
> de producto que se lee mejor al lado de la lista de categorías que repartida
> en un `DEFAULT` por columna.
>
> Por eso se guardan también las **apagadas**. Si la tabla tuviera únicamente
> lo tildado, destildar un aviso que arranca encendido sería indistinguible de
> no haber abierto nunca el panel, y volvería a encenderse en la lectura
> siguiente. Guardar el panel escribe una fila por categoría de una vez.
>
> **Los dos correos de la cuenta no están en el `CHECK` y no pueden estar.** El
> código de recuperación y el "ya podés entrar" salen siempre; se muestran en
> el panel tildados y sin casilla, y que la base rechace la fila es la última
> garantía de que nadie los apague por accidente.
>
> **Solo se escriben las categorías que esa persona podía elegir.** A un
> docente no se le guarda una fila apagada por cada aviso de administración:
> el día que lo asciendan tiene que recibir los defaults de esas categorías, y
> una fila en `false` se lo impediría para siempre sin que nadie recuerde por
> qué.
>
> Sin índice propio: la PK `(usuario_id, categoria)` sirve a las tres consultas
> que existen —las de una persona, el `LEFT JOIN` por categoría con el que se
> arma la lista de Admin destinatarios, y la búsqueda por email con la que cada
> correo personal se pregunta si sale—.
>
> `CASCADE` por lo mismo que `notificacion`: la preferencia no significa nada
> sin la cuenta que la eligió.

> **Las categorías no son los `notificacion.tipo`.** Son dos listas parecidas y
> conviene no confundirlas: el `tipo` clasifica un aviso interno para decidir
> qué botón ofrece la pantalla, y la `categoria` agrupa por "de qué me avisa
> este mail", que es lo que una persona puede querer tildar. Un solo correo
> —el corte de jornada— resume varios avisos; varios `tipo` no tienen correo
> ninguno; y dos correos de esta tabla (los de la cuenta) no tienen `tipo`
> porque no generan aviso interno.

### `horario_admin`
Patrón semanal recurrente de presencia en el laboratorio — puramente
de guardia (RF-07): no afecta permisos ni reservas, pero de él depende que el barrido automático actúe (RF-07.6).

| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| usuario_id | UUID | FK → usuario.id **ON DELETE CASCADE**, NOT NULL |
| dia_semana | VARCHAR(10) | NOT NULL, CHECK (`LUNES`…`VIERNES`) |
| hora_inicio | TIME | NOT NULL |
| hora_fin | TIME | NOT NULL, CHECK (hora_fin > hora_inicio) |

```sql
CREATE INDEX idx_horario_admin_usuario ON horario_admin (usuario_id);
```

> Sin versionado ni `vigente_desde`/`vigente_hasta`: a diferencia de
> `regla_recurrencia` —que materializa una fila por ocurrencia, porque cada una
> puede reservarse o cancelarse individualmente— acá no hay nada que
> materializar. Es un patrón que se evalúa contra el día y la hora de la
> consulta, así que editar un bloque cambia el patrón de inmediato para todas
> las semanas futuras.

> **Dos bloques del mismo Admin no pueden pisarse el mismo día** (RF-07.7), y
> esa regla vive en el servicio y no en la base: garantizarla con una
> constraint pediría `btree_gist` sobre un rango de `TIME`, y el solapamiento
> no rompe ningún cálculo — "¿hay alguien ahora?" pregunta si **algún** tramo
> cubre el momento, y dos que se pisan dan el mismo resultado que uno solo. Se
> rechaza para que el horario que se muestra sea legible. Dos bloques que se
> tocan en el borde —uno termina 12:00, el otro empieza 12:00— no se pisan: es
> el caso más común, el turno de la mañana y el de la tarde.

> **Estas dos tablas dejaron de ser decorativas en la 1.18.0.** De ellas sale
> ahora la condición del barrido automático (RF-07.6): sin ningún Admin cuyo
> horario cubra el momento —y que no haya declarado ausencia para ese día— el
> sistema no libera reservas ni avisa que falta una máquina, porque sin nadie
> registrando entregas no puede distinguir "nadie vino" de "nadie lo anotó".
> Un horario mal cargado ya no es solo una pantalla que miente: es un barrido
> que actúa cuando no debería, o que se calla cuando debería actuar.

### `horario_admin_excepcion`
Cubre tanto una excepción planificada (horario distinto un día puntual) como el
botón rápido "marcarme no disponible ahora" — son la misma fila, con
`fecha = hoy` en el segundo caso.

| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| usuario_id | UUID | FK → usuario.id **ON DELETE CASCADE**, NOT NULL |
| fecha | DATE | NOT NULL |
| tipo | VARCHAR(20) | NOT NULL, CHECK IN ('NO_DISPONIBLE','HORARIO_MODIFICADO') |
| hora_inicio | TIME | NULL (solo si `tipo = HORARIO_MODIFICADO`) |
| hora_fin | TIME | NULL (solo si `tipo = HORARIO_MODIFICADO`, CHECK hora_fin > hora_inicio) |
| motivo | TEXT | NULL |
| | | UNIQUE (usuario_id, fecha) |

```sql
ALTER TABLE horario_admin_excepcion ADD CONSTRAINT chk_excepcion_horario_coherente CHECK (
  (tipo = 'NO_DISPONIBLE'      AND hora_inicio IS NULL     AND hora_fin IS NULL)
  OR
  (tipo = 'HORARIO_MODIFICADO' AND hora_inicio IS NOT NULL AND hora_fin IS NOT NULL)
);

CREATE INDEX idx_horario_excepcion_usuario_fecha ON horario_admin_excepcion (usuario_id, fecha);
```

**Cálculo de "¿disponible ahora?"** (resuelto en el momento de la consulta, no
almacenado):

1. Buscar la excepción de ese Admin con `fecha = hoy`.
   - `tipo = NO_DISPONIBLE` → no disponible, sin importar el patrón semanal.
   - `tipo = HORARIO_MODIFICADO` → comparar la hora actual contra el horario de
     la excepción.
2. Si no hay excepción para hoy → comparar la hora actual contra los bloques de
   `horario_admin` de ese día de semana; alcanza con caer dentro de alguno.
3. `UNIQUE(usuario_id, fecha)` garantiza que no haya ambigüedad: como máximo
   una excepción por Admin por día.

### `audit_log`
| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| usuario_id | UUID | NOT NULL, **sin FK** |
| accion | VARCHAR(100) | NOT NULL |
| entidad | VARCHAR(50) | NOT NULL |
| entidad_id | UUID | NULL |
| detalle | JSONB | NULL |
| ip_origen | INET | NULL |
| creado_en | TIMESTAMPTZ | NOT NULL DEFAULT now() |

```sql
CREATE INDEX idx_audit_usuario ON audit_log (usuario_id, creado_en DESC);
```

> **Sin FK a `usuario`, a propósito**: si una cuenta se elimina, lo que hizo
> tiene que seguir registrado. Y `accion` es texto libre y no un enum porque
> los valores guardados son el nombre que tenía una operación **en su
> momento**: reescribir un registro de auditoría es precisamente lo que un
> registro de auditoría no debe permitir. El catálogo de acciones está en
> `09-seguridad-rbac.md` §5.

### `foto_de_perfil`
| Campo | Tipo | Restricciones |
|---|---|---|
| usuario_id | UUID | PK, FK → usuario ON DELETE CASCADE |
| contenido | BYTEA | NOT NULL |
| tipo | VARCHAR(20) | NOT NULL, CHECK image/webp \| image/jpeg \| image/png |
| actualizada_en | TIMESTAMPTZ | NOT NULL DEFAULT now() |

> **En una tabla aparte y no como columna de `usuario`**: la imagen pesa
> cientos de veces más que el resto de la fila y se lee en una sola pantalla.
> Adentro, cada listado de usuarios y cada JOIN que resuelve el nombre de un
> docente se la habría llevado puesta.
>
> **El tipo se deduce de los bytes del archivo, no de lo que declare quien
> sube** (ver `internal/auth/domain/foto_de_perfil.go`). La lista es cerrada y
> sin SVG: un SVG puede traer JavaScript adentro y se serviría desde el mismo
> origen que la aplicación, o sea con acceso a la sesión de quien lo mire.
> El backend comprueba el tope de 200 KiB y dimensiones de hasta 2048 × 2048
> antes de decodificar. También valida las dimensiones del frame WebP interno;
> sólo guarda una imagen decodificable y conserva la anterior si falla el reemplazo.
>
> El `ON DELETE CASCADE` es lo que hace que borrar una cuenta se lleve su
> foto. Guardarlas en disco dejaría archivos huérfanos, fuera de la copia de
> seguridad —que hoy es solo de Postgres— y sin forma de saber de quién eran.

### `pedido_de_materia`

| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| usuario_id | UUID | NOT NULL, FK → usuario ON DELETE CASCADE |
| materia_id | UUID | NULL, FK → materia ON DELETE CASCADE |
| materia_creada_id | UUID | NULL, FK → materia ON DELETE SET NULL; sólo para un pedido de materia nueva APROBADO (019) |
| curso_solicitado | VARCHAR(100) | NULL |
| materia_solicitada | VARCHAR(100) | NULL |
| motivo | TEXT | NOT NULL, no vacío |
| estado | VARCHAR(20) | NOT NULL, CHECK PENDIENTE \| APROBADO \| RECHAZADO |
| respuesta | TEXT | NULL |
| resuelto_por | UUID | NULL, FK → usuario ON DELETE SET NULL |
| resuelto_en | TIMESTAMPTZ | NULL |
| creado_en | TIMESTAMPTZ | NOT NULL DEFAULT now() |

```sql
CREATE UNIQUE INDEX idx_pedido_materia_abierto
    ON pedido_de_materia (usuario_id, materia_id)
    WHERE estado = 'PENDIENTE' AND materia_id IS NOT NULL;
CREATE INDEX idx_pedido_materia_creada
    ON pedido_de_materia (materia_creada_id)
    WHERE materia_creada_id IS NOT NULL;
```

La migración 019 vincula la materia creada al aprobar sin cambiar la forma ni
los textos originales de la solicitud. Conserva `materia_id` para las materias
que ya existían al pedir. Los pedidos legados quedan con `materia_creada_id`
vacío: no se infiere el vínculo por nombre. Eliminar una materia creada
conserva el pedido y su resolución, con el vínculo en NULL.

La resolución bloquea el pedido con `FOR UPDATE` y confirma creación,
asignación y resolución en una sola transacción. El UPDATE exige PENDIENTE.
Repetir la misma decisión devuelve la constancia existente sin repetir sus
efectos ni cambiar respuesta, curso, rol, administrador o fecha; la decisión
opuesta se rechaza. El aviso se publica después del commit.

Un docente pide poder dictar —y por lo tanto reservar computadoras para— una
materia más. Al registrarse ya se podía decir qué materia se dicta
(`usuario.materia_solicitada`); esto es lo mismo pero repetible, porque a
mitad de año a alguien le asignan una materia nueva.

> **Dos formas de pedir, excluyentes** (`chk_pedido_una_forma`): o se elige
> una materia que existe (`materia_id`), o se escribe una que todavía no está
> cargada (`materia_solicitada` + `curso_solicitado`, texto libre igual que en
> el registro). Con las dos —o con ninguna— no hay forma de saber qué se pidió.
>
> **El índice único es parcial**: vale solo mientras el pedido esté sin
> resolver. Apretar dos veces el botón mandaba dos avisos a todos los Admin
> por lo mismo; volver a pedir el año que viene es legítimo.
>
> **La aprobación es una decisión humana y el sistema no la automatiza.**
> Aceptar habilita a reservar los mismos equipos que usa quien ya dicta esa
> materia (tocarle las reservas no puede: eso está prohibido en
> `reservation`). Si el pedido corresponde se sabe hablando con la persona o
> con los directivos. El sistema deja el pedido escrito con su motivo, le
> avisa a quien ya la dicta para que no se entere tarde, y guarda en
> `audit_log` quién resolvió qué.

### `sugerencia` (el hilo)
| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| usuario_id | UUID | NOT NULL, FK → usuario ON DELETE CASCADE |
| tipo | VARCHAR(20) | NOT NULL, CHECK AYUDA \| PROBLEMA \| SUGERENCIA |
| asunto | VARCHAR(150) | NOT NULL, no vacío |
| pantalla | VARCHAR(200) | NULL |
| version | VARCHAR(20) | NULL |
| estado | VARCHAR(20) | NOT NULL, CHECK ABIERTA \| RESUELTA |
| creada_en | TIMESTAMPTZ | NOT NULL DEFAULT now() |
| ultima_actividad_en | TIMESTAMPTZ | NOT NULL DEFAULT now() |

### `sugerencia_mensaje` (cada intervención)
| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| sugerencia_id | UUID | NOT NULL, FK → sugerencia ON DELETE CASCADE |
| autor_id | UUID | NULL, FK → usuario ON DELETE SET NULL |
| de_admin | BOOLEAN | NOT NULL |
| texto | TEXT | NOT NULL, no vacío |
| escrito_en | TIMESTAMPTZ | NOT NULL DEFAULT now() |

La bandeja de soporte (RF-09): por acá se pide ayuda, se cuenta que algo del
sistema no anda y se proponen cambios. Es **una conversación**, no un mensaje
con una respuesta.

> **No hay `texto` en el hilo.** El mensaje inicial es la primera fila de
> `sugerencia_mensaje` y no tiene nada de distinto salvo ser el primero.
> Guardarlo aparte obligaría a leer dos lugares para mostrar una conversación,
> y a decidir en cuál de los dos vive una respuesta.
>
> **`de_admin` se guarda, no se deduce del rol del autor.** Si a un docente lo
> ascienden a `ADMIN`, lo que escribió antes lo escribió como docente y el hilo
> tiene que seguir leyéndose igual. `autor_id` en `SET NULL` porque borrar
> media conversación deja la otra media sin sentido.
>
> **`ultima_actividad_en` es por lo que se ordena la bandeja**, y por eso
> existe además de `creada_en`: un hilo de la semana pasada al que le acaban de
> escribir es el que tiene a alguien esperando.
>
> **El `tipo` decide algo más que el orden**: los correos de un `AYUDA` no se
> pueden desactivar (RF-09.5), los de los otros dos sí.
>
> **No confundir con `incidencia`**: aquella es una computadora que no
> arranca —marca el equipo y lo saca de circulación—; esto es una conversación
> con una persona. Lo resuelve gente distinta.
>
> **`pantalla` y `version` las completa la aplicación, no la persona.** Un "no
> anda" sin saber desde dónde se escribió obliga a ir a buscar a quien lo
> escribió para preguntarle qué estaba haciendo, y con alguien que ya se
> sintió torpe usando el sistema esa conversación no vuelve a pasar.
>
> **Contestar no cierra el hilo**, a diferencia de como era antes: cerrar es un
> acto aparte y un mensaje de quien preguntó lo reabre. Una respuesta que
> cerraba dejaba sin manera de decir "ya probé y no anda".

## 3. Archivado de ciclo lectivo: qué se borra y qué se preserva

Archivar un ciclo lectivo **no es un soft-delete de las reservas** — es un
borrado real. El propósito de archivar es evitar recrear cursos, materias y
asignaciones docente↔materia el año siguiente; **no** es preservar el detalle
de cada reserva.

1. Se conservan `curso`, `espacio`, `materia` y `docente_materia`. Cursos,
   espacios y materias quedan con `archivado = true`; las asignaciones no se borran. **`archivado` es el único estado de un curso y de una
   materia**: hasta la migración 016 lo acompañaba una bandera `activo` que
   ninguna línea del código ponía en `false` y que ninguna regla consultaba, pero
   que viajaba en la respuesta de la API. Se quitó — el significado que aparentaba
   ya lo tiene `archivado`, y darle uno aparte habría agregado un segundo eje de
   estados que explicar en cada pantalla. Cuidado con el nombre: el `activo` de
   `ciclo_lectivo` **no** se tocó y no tiene nada que ver, marca cuál es el único
   ciclo abierto y lo sostiene un índice único parcial.
2. Antes de borrar nada, se calcula y persiste un **snapshot histórico
   agregado** (`historico_uso_equipo` / `historico_uso_docente`) con las
   estadísticas del año que termina.
3. Se **eliminan físicamente**: todos los `reserva_grupo`, `reserva` y
   `regla_recurrencia` cuya `materia_id` pertenece a un curso o espacio de ese ciclo, más
   los bloqueos administrativos (`reserva` con `tipo = BLOQUEO`) del año de ese
   ciclo — no tienen materia, así que se ubican por año.
4. `incidencia` **no se toca**: pertenece al equipo, no al ciclo lectivo.
   `prestamo` tampoco — su `reserva_id` queda en `NULL` y el registro de que
   alguien se llevó la máquina sobrevive. `prestamo_contexto_academico` conserva también la materia, el curso o espacio y el ciclo capturados en aquella entrega, cuando existen.

Desde la migración 018, el snapshot, el archivo, la limpieza, el clonado
opcional y la constancia del resultado se confirman juntos. Un fallo revierte
la operación completa. El cierre bloquea el ciclo con `FOR UPDATE`; los
triggers de reserva y grupo toman `FOR SHARE`, impiden escribir sobre un ciclo
archivado o sellado y permiten terminar primero las escrituras ya iniciadas.
Las consultas posteriores al bloqueo usan `READ COMMITTED` para incluirlas.

### `snapshot_ciclo` (sello del histórico, migración 018)

| Campo | Tipo | Restricciones |
|---|---|---|
| ciclo_id | UUID | PK, FK → ciclo_lectivo.id |
| anio | INTEGER | NOT NULL, UNIQUE |
| sellado_en | TIMESTAMPTZ | NOT NULL, default now() |
| legado | BOOLEAN | NOT NULL, default false |

El sello se escribe después de validar cantidades y minutos contra la fuente
y las filas persistidas. Un snapshot sellado no se recalcula ni se reemplaza.
Los ciclos archivados antes de 018 se sellan como legados, conservando sus
históricos; una fuente ya borrada no permite reconstruir estadísticas faltantes.

### `cierre_ciclo` (resultado durable, migración 018)

| Campo | Tipo | Restricciones |
|---|---|---|
| ciclo_id | UUID | PK, FK → ciclo_lectivo.id |
| anio_destino | INTEGER | NULL si no se pidió clonado |
| nuevo_ciclo_id | UUID | NULL sin clonado; sin FK para conservar la respuesta |
| cursos_clonados | INTEGER | NOT NULL, >= 0 |
| materias_clonadas | INTEGER | NOT NULL, >= 0 |
| completado_en | TIMESTAMPTZ | NOT NULL, default now() |

El destino y el UUID nuevo son ambos nulos o ambos no nulos. Repetir el mismo
pedido devuelve la respuesta original; un destino distinto genera conflicto.
Un archivo legado sin esta constancia requiere revisión si quedó incompleto.

### `historico_uso_equipo` (permanente, uno por equipo por año)
| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| anio | INTEGER | NOT NULL |
| equipo_id | UUID | FK → equipo.id, NOT NULL |
| etiqueta_snapshot | VARCHAR(100) | NOT NULL |
| identificador_snapshot | INTEGER | NULL |
| carro_nombre_snapshot | VARCHAR(100) | NULL |
| minutos_reservados | INTEGER | NOT NULL |
| cantidad_reservas | INTEGER | NOT NULL |
| | | UNIQUE (anio, equipo_id) |

> **`etiqueta_snapshot` es el nombre que se muestra**, congelado: "PC 7" o el
> nombre del equipo suelto. El identificador y el carro son nullable porque un
> equipo que no está en ningún carro no tiene ninguno de los dos — armar el
> rótulo a partir de ellos dejaría al proyector archivado como "PC 0 ()".

### `historico_uso_docente` (permanente, uno por docente por año)
| Campo | Tipo | Restricciones |
|---|---|---|
| id | UUID | PK |
| anio | INTEGER | NOT NULL |
| usuario_id | UUID | FK → usuario.id **ON DELETE SET NULL**, NULL |
| nombre_docente_snapshot | VARCHAR(200) | NOT NULL |
| cantidad_reservas | INTEGER | NOT NULL |
| minutos_totales | INTEGER | NOT NULL |
| docente_id_historico | UUID | NOT NULL, sin FK; sobrevive a la eliminación de cuenta |
| | | UNIQUE (anio, docente_id_historico) — migración 018 |

```sql
CREATE INDEX idx_historico_equipo_anio  ON historico_uso_equipo (anio);
CREATE INDEX idx_historico_docente_anio ON historico_uso_docente (anio);
```

> `usuario_id` queda en `NULL` si esa cuenta se elimina físicamente (RF-01.9);
> la fila sobrevive y sigue siendo legible por `nombre_docente_snapshot`. Sin
> esa política, el hard delete de un docente que figurara en cualquier snapshot
> fallaría con violación de FK.
>
> La agrupación usa `docente_id_historico`, que también se guarda de forma
> inmutable en cada reserva normal desde 018. Cambiar el nombre o eliminar la
> cuenta no divide los totales; los homónimos siguen separados. En reservas
> anteriores sin cuenta se usa el grupo como identidad de respaldo: el UUID
> original ya eliminado no puede recuperarse.


> Estas dos tablas **sí** son un read-model permanente (a diferencia de la
> decisión de "sin CQRS" para reportes del ciclo activo, §4), pero se calculan
> **una sola vez, al archivar**, y no se sincronizan continuamente por eventos.
> Son la única fuente de verdad para años ya cerrados, porque el detalle de
> esos años ya no existe.
>
> **`incidencia` no necesita una tabla histórica equivalente**: nunca se
> elimina al archivar, así que el reporte de incidencias (RF-06.3) siempre se
> resuelve con una consulta directa.

## 4. Reportes: consultas agregadas para el ciclo activo, tablas históricas para años cerrados

A esta escala no hace falta un read-model continuo sincronizado por eventos —
pero sí uno puntual al archivar (§3), ya que el detalle se borra. Los reportes
de RF-06 se resuelven así:

- **Ciclo lectivo activo** (con `reserva`/`reserva_grupo` todavía en la base):
  consultas directas.
- **Ciclos ya archivados**: se leen de `historico_uso_equipo` /
  `historico_uso_docente`.
- **Los que no son de un ciclo** (estado del inventario, equipos fuera de
  circulación, incidencias por categoría — RF-06.5 a RF-06.7): consultas
  directas sobre `equipo` e `incidencia`, siempre. Ninguna de las dos tablas se
  archiva, así que no hay un "año cerrado" del que leerlas ni razón para
  materializarlas: describen lo que hay hoy, no lo que pasó en un período.

```sql
-- Uso por equipo en un rango de fechas (ciclo activo).
-- El JOIN a carro va LEFT: un equipo suelto no tiene carro, y con INNER
-- desaparecería del reporte en vez de aparecer sin carro.
SELECT e.id AS equipo_id, e.identificador, c.nombre AS carro_nombre,
       SUM(EXTRACT(EPOCH FROM (r.hora_fin - r.hora_inicio)) / 60)::int AS minutos_reservados,
       COUNT(*) AS cantidad_reservas
FROM reserva r
JOIN equipo e ON e.id = r.equipo_id
LEFT JOIN carro c ON c.id = e.carro_id
WHERE r.fecha BETWEEN $1 AND $2 AND r.estado NOT IN ('CANCELADA','NO_RETIRADA')
GROUP BY e.id, e.identificador, c.nombre;

-- Uso por docente (ciclo activo).
-- LEFT JOIN y sin filtrar por creado_por: una cuenta eliminada (RF-01.9)
-- deja esa columna en NULL, y sus horas tienen que seguir contando.
SELECT r.creado_por AS usuario_id,
       COALESCE(MAX(u.nombre || ' ' || u.apellido), r.nombre_docente_snapshot, '') AS docente,
       COUNT(*) AS cantidad_reservas,
       SUM(EXTRACT(EPOCH FROM (r.hora_fin - r.hora_inicio)) / 60)::int AS minutos_totales
FROM reserva r
LEFT JOIN usuario u ON u.id = r.creado_por
WHERE r.fecha BETWEEN $1 AND $2 AND r.estado NOT IN ('CANCELADA','NO_RETIRADA')
GROUP BY r.creado_por, r.nombre_docente_snapshot;

-- Uso por equipo en un año ya archivado
SELECT equipo_id, etiqueta_snapshot, minutos_reservados, cantidad_reservas
FROM historico_uso_equipo
WHERE anio = $1;
```

> **`cantidad_reservas` cuenta filas `reserva`, no clases.** Un docente que
> reservó ocho equipos para una clase suma ocho, no una. Es coherente con el
> reporte por equipo —que es de filas— pero no con lo que el docente llama
> "una reserva"; si alguna vez se quiere el número de clases, es
> `COUNT(DISTINCT reserva_grupo_id)`.

> **`NO_RETIRADA` no cuenta como uso** (RF-08.10). Una clase que nadie vino a
> buscar no es una clase dada, y contarla infla justamente el número con el
> que se justifica una compra: un carro que nadie retira figuraría como el
> más usado de la institución.

> **Una cuenta eliminada sigue contando.** El `JOIN` a `usuario` es LEFT y no
> se filtra por `creado_por IS NOT NULL`: al eliminar definitivamente una
> cuenta (RF-01.9) esa columna queda en NULL, y con INNER las horas de esa
> persona desaparecían del año. El nombre sale entonces de
> `nombre_docente_snapshot`, que existe para eso. Por lo mismo se agrupa
> también por esa columna: en un `GROUP BY` los NULL se juntan entre sí, así
> que sin ella todas las cuentas borradas caerían en un único renglón.
>
> En el snapshot, esas filas quedan con `usuario_id` NULL. Como el `UNIQUE
> (anio, usuario_id)` no las deduplica —Postgres no considera iguales a dos
> NULL— el archivado las borra antes de reescribirlas, para que reintentarlo
> no las acumule.

> **Los bloqueos administrativos cuentan.** No tienen materia, así que el
> filtro por ciclo no los alcanza, y se los ata al ciclo por el año de la
> fecha: igual ocupan el equipo, y sin ellos una máquina muy usada para
> exámenes figuraría como poco usada.

> **Toda consulta sobre `equipo` une a `carro` con `LEFT JOIN`**, salvo que la
> pregunta sea explícitamente *por carro* (las incidencias agrupadas por carro
> de RF-06.3). Con `INNER`, un equipo suelto no queda sin nombre: **desaparece
> de la consulta**, que es un modo de fallar mucho peor.

## 5. Unicidad de texto: una sola regla para todos los nombres

Seis cosas del sistema se identifican por un texto que escribe una persona: el
carro, el equipo suelto, la materia, la licencia de software, el número de serie
y el curso dentro de su ciclo. Para las seis, **dos textos nombran la misma cosa
si coinciden sin tildes, sin mayúsculas y con los espacios colapsados.**

Lo sostiene `clave_texto(text)` —una función `IMMUTABLE`, que es lo que permite
indexarla— y los seis índices únicos cuelgan de ella:

| índice | sobre |
|---|---|
| `ux_carro_nombre` | `clave_texto(nombre)` |
| `ux_equipo_suelto_nombre` | `clave_texto(nombre)`, parcial sobre los sueltos y vivos |
| `ux_equipo_numero_serie` | `clave_texto(numero_serie)`, parcial sobre los vivos |
| `ux_materia_curso_nombre` | `(curso_id, clave_texto(nombre))` |
| `ux_licencia_equipo_nombre` | `(equipo_id, clave_texto(nombre))` |
| `ux_curso_ciclo_nombre` | `(ciclo_lectivo_id, clave_texto(COALESCE(modalidad,'')), anio, clave_texto(COALESCE(division,'')))` |

El `COALESCE` del curso no es decorativo: `clave_texto()` es `STRICT`, así que
sobre `NULL` devuelve `NULL`, y en un índice único dos `NULL` no son iguales
entre sí. Sin él, dos cursos de 1° sin división ni modalidad —el caso normal de
una universidad— dejarían de ser el mismo curso para la base.

**Por qué una función y no la expresión repetida en cada índice.** Una expresión
copiada seis veces funciona hasta que alguien toca una copia. Con la función,
que se separen deja de ser posible.

El curso lo demuestra: fue el último en sumarse (migración 015) y, mientras su
índice dependió de las columnas generadas de la 009, la carga masiva de RF-02.12
tenía que **replicar esa expresión en Go** para buscar un curso existente,
mientras que para buscar una materia llamaba a la función. Esa constante ya no
existe.

**Por qué no la columna generada `nombre_norm`.** Esa columna saca tildes y
mayúsculas pero no colapsa espacios, y el espacio de más es el peor de los tres
casos: «Educación Física» y «Educación  Física» se imprimen idénticas en todas
las pantallas, así que si entran las dos nadie puede ver por qué la cosa aparece
duplicada ni cuál borrar. Con las tildes al menos se ve la diferencia.

### Las dos funciones, y por qué son dos

- `canonizar_texto(t)` — el texto tal como se **guarda**: colapsa espacios y
  conserva caja y tildes.
- `clave_texto(t)` — el texto con el que se **compara**: además baja a
  minúsculas y saca las tildes.

Son dos preguntas distintas —«¿cómo se escribe esto?» y «¿esto y aquello son la
misma cosa?»— y guardar la clave sería mostrarle al Admin sus carros en
minúsculas y sin tildes.

### El espejo en Go, y el test que lo sostiene

`internal/shared/texto` tiene las mismas dos: `Canonizar` y `Clave`. Existe
porque Go decide, antes de escribir, si una fila es un duplicado —y devuelve un
409 legible en vez del error crudo del índice—. Si las dos definiciones se
separan, el síntoma no es un test en rojo sino una carga masiva que revienta
contra un índice en el medio.

Por eso hay un test de **paridad contra Postgres real**
(`migrations/clave_texto_test.go`): compara las dos implementaciones sobre una
batería de entradas. No es ceremonia — encontró una divergencia real apenas se
escribió: el `\s` de Postgres **no** matchea el espacio duro (U+00A0) y
`strings.Fields` de Go **sí**. Por eso las dos listas de qué cuenta como espacio
están escritas a mano y explícitas en los dos lados.

### Qué pasó con los duplicados que ya estaban

Las migraciones 010 y 011 los **renombran, nunca los borran**: un carro
duplicado tiene equipos colgando, una licencia tiene avisos, una materia tiene
reservas y docentes. Una migración que corre sola al arrancar el contenedor no
puede llevarse eso puesto.

Primero se canonizan los espacios de todos los nombres —un espacio doble es un
accidente, no un dato—, y a lo que siga repitiéndose se le agrega « (2)», que lo
deja visible en la pantalla para que un Admin decida a mano cuál sobrevive. El
nombre limpio se lo queda **el que está en uso** (el carro con más equipos, el
equipo con más préstamos, la materia con más reservas), porque renombrar la fila
que todo el mundo usa para dejarle el nombre bueno a una copia huérfana es
exactamente al revés.

**El número de serie es la excepción: ahí la migración falla en vez de
renombrar.** Una serie inventada deja de coincidir con la etiqueta pegada a la
máquina, y dos equipos vivos con la misma serie son dos máquinas mal cargadas —
eso lo resuelve una persona, no un `UPDATE`.

### La cadena vacía

`NOT NULL` no impide `''`. La 011 agrega `CHECK (btrim(x) <> '')` sobre lo que
escribe una persona y se muestra como la identidad de algo: `carro.nombre`,
`materia.nombre`, `incidencia.descripcion`, `usuario.nombre`/`apellido`/`email`
y `notificacion.mensaje`.

Los snapshots históricos quedan afuera a propósito: son copias congeladas de un
texto que ya se validó cuando estaba vivo, y un CHECK ahí podría hacer fallar un
archivado por un dato viejo que ya no se puede corregir.

## 6. Eliminar una cuenta: qué sobrevive y qué no

Las foráneas que apuntan a `usuario` se ejercen con el borrado definitivo (RF-01.9)
todas a la vez. La pregunta no es qué hace cada `ON DELETE` —eso está en la
tabla de cada entidad— sino **cuál de las dos mitades toca cada una**, porque
quien aprieta el botón lo hace para liberar un email y se lleva más que eso.

### Sobrevive perdiendo la referencia (`SET NULL`)

Todo lo que es **registro de algo que pasó**: reservas, incidencias, entregas y
devoluciones, el histórico de uso, las cancelaciones. Ninguna pierde
información legible: donde hacía falta el nombre hay un snapshot ya guardado
(`nombre_docente_snapshot`, `entregado_a_nombre`), justamente para que el
registro siga contestando quién fue cuando la cuenta ya no está. Una entrada de
auditoría hecha por esa cuenta también sobrevive, con el identificador del actor
y sin su nombre.

### Se borra (`CASCADE`)

| Tabla | Por qué no sobrevive |
|---|---|
| `notificacion` | Un aviso sin destinatario no es nada: nadie lo va a leer. |
| `preferencia_notificacion` | Son ajustes de esa persona sobre sus propios avisos. |
| `sugerencia` + `sugerencia_mensaje` | El hilo de soporte entero, **incluidas las respuestas que escribió el Admin**. |
| `pedido_de_materia` | Un pedido para dictar algo, de alguien que ya no está. |
| `docente_materia` | Ya no hay quién dicte: la materia queda sin ese docente (y si era el único, RF-02.8 ya canceló sus reservas al darlo de baja). |
| `horario_admin` y `horario_admin_excepcion` | Un horario de guardia sin persona no significa nada. |
| `foto_de_perfil` | Es de la cuenta. |
| `codigo_recuperacion` | Vence solo; sin cuenta no sirve para nada. |
| `baja_usuario` + `baja_usuario_materia` | Progreso de una baja completa. El borrado se rechaza mientras quede pendiente. |

### Por qué la operación lo informa

Dos de esas cascadas **destruyen algo que nadie pidió destruir**: el hilo de
soporte se lleva las respuestas del propio Admin, y el horario de guardia decide,
desde RF-07.6, si el barrido actúa en esos tramos. Borrar la cuenta del último
Admin con guardia cargada cambia el comportamiento del sistema, y el efecto
aparece semanas después, cuando ya nadie lo relaciona con aquel borrado.

Que se borren está bien —ninguna de esas filas significa algo sin su dueño—; lo
que no estaba bien es que se borraran en silencio. `DELETE /api/auth/usuarios/{id}`
devuelve cuántas filas se llevó cada cascada, y el mismo detalle queda en la
auditoría (`CUENTA_ELIMINADA_DEFINITIVAMENTE`), que es donde hay que mirar
cuando la pregunta llega tarde y las filas ya no están. El conteo va **dentro de
la misma transacción y antes del `DELETE`**: después no hay nada que contar.

## 7. Índices de claves foráneas

Postgres indexa sola la columna **referenciada** de una clave foránea (es la
PK), pero no la que **referencia**. Sin ese índice, cada borrado del padre
recorre la tabla hija entera para cumplir el `ON DELETE` — una vez por fila
borrada.

No se nota con la base recién cargada. Se nota en las dos operaciones que borran
de a muchas, que además corren desatendidas: **cerrar el año** (RF-02.4, borra
todas las reservas del ciclo) y **eliminar una cuenta** (RF-01.9, toca diez
columnas que apuntan a `usuario`).

Medido sobre la base de desarrollo, con 16.000 avisos cargados:

| reservas borradas | sin índice | con índice |
|---|---|---|
| 400 | 4,5 s | 0,88 s |
| 1.600 | 18,7 s | 1,03 s |

Lo que importa no es el 5× de la primera fila sino la **forma de las dos
columnas**: cuadruplicar las reservas cuadruplica el tiempo sin índice y deja el
otro casi igual. El trabajo inevitable —poner en NULL los avisos que de verdad
apuntan a algo— no depende de cuántas reservas se borren; el recorrido de la
tabla, sí, una vez por cada una.

### Son índices parciales

Todos llevan `WHERE columna IS NOT NULL`, salvo el único de la lista que es NOT
NULL. Sale gratis: el chequeo de una foránea busca siempre por un valor
concreto, nunca por NULL. Y Postgres deduce que `col = $1` implica
`col IS NOT NULL`, que es lo que le permite usar el índice parcial igual —
**verificado con EXPLAIN sobre la forma exacta que usa el trigger de integridad
referencial** (sentencia preparada, con parámetro, `FOR KEY SHARE`), no asumido.
Hay un test que lo fija.

Cuánto achica depende de la columna: en `notificacion.reserva_id` y
`reserva.cancelado_por` es la enorme mayoría de las filas; en
`prestamo.entregado_por` casi ninguna es nula y el índice queda igual de grande
que uno entero. Ahí no gana nada y tampoco pierde.

### Dos foráneas a propósito SIN índice

- `historico_uso_equipo.equipo_id` — un equipo nunca se borra de verdad (la baja
  es lógica, `equipo.dado_de_baja`), así que esta foránea no se ejerce jamás en
  un DELETE. Y la tabla se consulta sólo por `anio`, que ya tiene índice.
- `historico_uso_docente.usuario_id` — acá el padre sí se borra, pero la tabla
  tiene una fila por docente por año: cientos, no millones.

El criterio no es «toda foránea lleva índice» sino **«lleva índice la foránea
cuyo padre se borra y cuya tabla hija crece»**. La lista de excepciones vive en
el test (`migrations/indices_de_foraneas_test.go`), no sólo acá: agregar una
foránea nueva sin índice lo hace fallar, así que el autor tiene que decidir y
dejar escrito de qué lado cae. Sin eso la deuda se acumula en silencio, que es
como llegaron a ser quince.

## 8. Cuánto crecen las tablas que nada limpia

`audit_log`, `notificacion`, `prestamo` e `incidencia` no tienen purga automática.
Las notificaciones sí pueden borrarse por su destinatario y se eliminan en
cascada al borrar su cuenta. Auditoría, préstamos e incidencias conservan sus
constancias. Los números siguientes son una estimación de retención para una
institución, no una medición del volumen actual de una instalación.

Costo marginal real por fila, medido insertando veinte mil filas y comparando el
tamaño (no dividiendo el total, que a pocos cientos de filas es casi todo piso
fijo de índices):

| tabla | bytes por fila | filas al año | crecimiento |
|---|---|---|---|
| `audit_log` | 296 | ~4.400 | **1,3 MB/año** |
| `notificacion` | del mismo orden | ~6.000 | ~1,8 MB/año |

Veinte años de auditoría son 26 MB. Construir un trabajo de borrado para eso
sería agregar riesgo —borrar datos— y una pieza más que mantener, para un
problema que no existe. Y en `audit_log` específicamente, borrar es exactamente
lo que una auditoría no debe hacer.

**Cuándo volver a mirarlo**: si alguna pasa del millón de filas, o si el tamaño
en disco se vuelve un problema para la copia de seguridad diaria. Ninguna de las
dos cosas está cerca.

> **Un tamaño inflado no siempre es crecimiento.** Durante esta revisión
> `notificacion` figuraba con 17 MB para 27 filas: era hinchazón de índices
> dejada por un banco de pruebas que insertó y deshizo doscientas mil filas. Un
> `REINDEX` la dejó en 104 kB. Antes de concluir que una tabla creció, conviene
> mirar `pg_stat_user_tables` —`n_tup_ins` contra `n_live_tup`— y separar la
> tabla de sus índices.

## 9. Notas de diseño

- `equipo.freezado` es informativo (Deep Freeze instalado), sin efecto
  funcional sobre reservas.
- `equipo.dado_de_baja` / `equipo.fecha_baja`: soft delete de inventario — la
  fila se conserva para no perder el historial asociado.
- `usuario.estado` incluye `BAJA` como estado terminal (sin reactivación),
  distinto de `RECHAZADA`.
- `reserva_grupo` / `reserva` / `regla_recurrencia` no persisten
  indefinidamente: se **eliminan físicamente** al archivar el ciclo lectivo de
  su materia (§3), a diferencia de `curso`/`materia`/`docente_materia`, que
  solo se marcan `archivado = true`.
- Lo que la institución escribe es texto libre (`equipo.tipo`,
  `incidencia.categoria`, `reserva.motivo_bloqueo`); lo que el sistema
  interpreta es un enum con `CHECK` (estados, roles, `notificacion.tipo`).
</invoke>

## Migraciones 022–026: recuperación, tareas, eventos y auditoría

`codigo_recuperacion_unico_sin_usar` exige una sola fila con `usado_en IS NULL` por usuario. La sustitución y los intentos se serializan con bloqueo de usuario.

`notificacion.pedido_id` y `notificacion.hilo_id` identifican tareas independientes. No tienen FK para conservar la referencia histórica tras borrar la tarea. `pedido_liberacion` reclama `(reserva_id, solicitante_id, fecha)` con clave primaria y referencias que se borran en cascada; se inserta en la misma transacción que el evento del aviso.

`evento_pendiente` guarda ID ordenado, tipo y clase de payload, payload cifrado, creación, procesamiento, intentos, próxima fecha de reintento y último error. El índice parcial selecciona pendientes. Evento procesado y avisos se confirman juntos; el payload se vacía en ese commit.

`auditar_cambio_sensible()` agrega una entrada `CAMBIO_TRANSACCIONAL` por fila sensible modificada. La constancia participa en la escritura original y permanece tras borrar la entidad. Registra actor/IP de la transacción y campos/estados permitidos; no guarda hashes, contraseñas, ciphertext ni texto libre.

La migración 026 instala ese mismo trigger en `equipo_preferencia`: sus altas,
ediciones y borrados deciden futuras autorizaciones de desplazamiento y quedan
registrados en la misma transacción. La bajada elimina el trigger y conserva
las entradas de `audit_log`.

## Actividad y configuración operativa (migración 035)

`prestamo.origen` conserva `CON_RESERVA`, `SIN_RESERVA` o `NO_DETERMINADO`.
Un trigger reconoce la referencia explícita al insertar y prohíbe reescribir el
origen de una entrega. La actualización identifica los préstamos con vínculos
recuperables; los anteriores sin vínculo no se clasifican por coincidencias.
El cierre puede eliminar `reserva_id` sin perder el origen ni el contexto académico.

`snapshot_ciclo.actividad` guarda en JSONB el agregado inmutable de reservas y
movimientos por equipo y responsable. Es un resumen de cierre; los hechos siguen
en sus tablas relacionales. NULL identifica cierres anteriores sin ese detalle,
que no se reconstruyen. La lectura de actividad comparte coordinación institucional
y el sellado toma modo exclusivo antes de bloquear el ciclo.

`configuracion_operacion` es una fila institucional, con cinco columnas enteras
para los plazos/horas, restricciones de rango y `version` positiva. No contiene
secretos ni preferencias personales. El guardado exige la versión anterior y
confirma su auditoría junto con la escritura; no mantiene una copia en memoria.

El levantamiento por `bloqueo_operacion_id` usa el índice de la migración 033 y
bloquea todas las filas de esa identidad por ID, incluidos estados terminales.
La identidad es inmutable y las operaciones nuevas no admiten agregar miembros
por API. Una transacción cancela las confirmadas y conserva los demás estados;
no necesita una tabla o migración adicional. Los bloqueos históricos mantienen
una identidad por fila y no se agrupan por coincidencias de atributos.

## Evidencia y avisos de seguridad

La migración 041 extiende `audit_log` con categoría, resultado, solicitud,
sesión pública y referencias HMAC. `auditoria_envio` contiene un payload
minimizado e inalterable para la API/analizador, secuencia de diagnóstico,
marca de evaluación local y metadatos de lease/reintento/recepción externos.
Su PK/FK `evento_id` referencia el registro original e impide borrarlo sin
conciliar la entrega. `auditoria_aviso` deduplica por regla, agrupación y
ventana; `auditoria_salida_estado` conserva el último recibo por salida.
La evaluación local no confirma una entrega externa. Véase [el procedimiento
de auditoría](21-auditoria-y-evidencia.md) para permisos, privacidad y retención.
