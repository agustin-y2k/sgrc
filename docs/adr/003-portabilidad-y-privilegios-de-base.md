# ADR 003 — Portabilidad y separación de privilegios de base

Estado: aceptado para la etapa de hardening inmediato.

## Contexto

El sistema debe poder trasladarse a otro servidor/proveedor PostgreSQL y permitir una futura sustitución de motor. Hoy usa características específicas de PostgreSQL para consistencia y coordinación. Eliminar esas garantías para aparentar SQL universal aumentaría el riesgo de dobles reservas, entregas inconsistentes o pérdida de auditoría.

## Decisión

1. Mantener reglas puras en `domain`, casos de uso y contratos de repositorio en `application`, y adaptadores concretos en `infrastructure`. El nuevo puerto `application.GestorSesiones` no expone PostgreSQL. No introducir un ORM como sustituto del análisis de portabilidad.
2. Separar aprovisionamiento de identidades del esquema y de los datos: `cmd/db_roles.go` es operación PostgreSQL; las migraciones numeradas contienen cambios de esquema/datos y no nombres o contraseñas de roles de una instalación.
3. Ejecutar migraciones con una identidad de despliegue, asumiendo un propietario sin login. La API usa sólo DML necesario, comprueba la versión exacta y no migra al arrancar. No cambia a un modo inseguro si falta el migrador o un permiso.
4. Hacer configurables host, puerto, base, identidades, TLS/CA y URLs por función. Evitar APIs de un proveedor en la lógica de negocio. Las migraciones que usan `SET ROLE` y locks de sesión necesitan conexión persistente directa o compatible.
5. Exportar PostgreSQL sin propietarios, ACL o comentarios de objetos preaprovisionados. Recrear identidades/permisos en el destino y probar restauración con otros nombres. El backup no contiene las claves externas de cifrado.
6. Preservar IDs y relaciones durante traslados y futuras transformaciones. No identificar personas o equipos por IDs autogenerados nuevos durante la importación. Conservar versiones de esquema y contratos de eventos.

## Qué exige cambiar de motor

Crear adaptadores para los contratos, migraciones del dialecto destino y un ETL que exporte/transforme/cargue datos. Especificar y probar la semántica de estas dependencias antes de reemplazarlas:

| Dependencia actual | Garantía a conservar |
|---|---|
| `EXCLUDE`/GiST y `btree_gist` | Prevenir reservas solapadas también con escrituras concurrentes. |
| Locks de fila y advisory locks | Coordinar cierres, entregas, bajas y consumidores de eventos. |
| Transacciones compartidas de `shared/pgtransaccion` | Confirmar negocio, auditoría y eventos juntos; no convertirlas en escrituras independientes. |
| Triggers y restricciones | Validar integridad por debajo de los handlers. |
| JSONB, arrays y operadores PostgreSQL | Conservar estructura, filtros y semántica de nulabilidad; no perder campos en un export CSV improvisado. |
| Funciones SQL y columnas generadas | Conservar normalización, unicidad y reglas de fechas. |
| UUID, timestamps y secuencias | Mantener referencias, precisión temporal y siguiente valor después de importar. |
| Cifrado con contexto | Mantener IDs, propósito y claves; cambiar identificadores puede impedir descifrar. |

Los contratos actuales de dominio ayudan a aislar el cambio; la unidad de trabajo compartida todavía tiene un adaptador PostgreSQL transversal que también deberá sustituirse. No se promete un cambio de motor cambiando sólo la URL.

La aceptación de ese futuro cambio debe incluir la misma suite de comportamiento sobre el adaptador nuevo, pruebas concurrentes de reservas/entregas, conciliación de datos y ensayo de reversión antes del corte. Nunca ejecutar un dual write improvisado sin estrategia de consistencia y reconciliación.

## Consecuencias

El traslado PostgreSQL es independiente de los nombres de usuarios del origen. Un cambio de motor sigue siendo trabajo explícito, concentrado en persistencia, coordinación y migración de datos. El despliegue necesita preparar roles antes de iniciar la API; un reinicio ya no altera el esquema ni recupera un administrador por una credencial almacenada permanentemente.

Referencias: [privilegios por defecto](https://www.postgresql.org/docs/16/sql-alterdefaultprivileges.html), [backup lógico PostgreSQL](https://www.postgresql.org/docs/16/app-pgdump.html).
