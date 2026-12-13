# ADR 005: auditoría transaccional y salidas opcionales

Estado: aceptada.

## Contexto

El registro debe acompañar operaciones sensibles, permitir investigar rechazos
y conservar evidencia trasladable sin imponer proveedor, suscripción ni motor
de destino. Los avisos locales deben funcionar sin integrar servicios externos.

## Decisión

Los límites HTTP autenticados comparten una transacción sin repetir handlers;
los adaptadores de sesiones y recuperación persisten su evidencia antes de
confirmar. MFA mantiene su consumo de desafíos fuera del rollback de prueba.
Los rechazos se observan después y se registran con referencias HMAC por
propósito, sin copiar secretos o cuerpos de solicitudes.

PostgreSQL implementa una cola por registro mediante un trigger protegido.
Los payloads de salida se minimizan al insertar y el proceso analizador no
puede modificarlos ni escribir datos operativos. La identidad de ejecución de
la API no puede confirmar entregas. No se usa un cursor por secuencia máxima,
que perdería transacciones con commit tardío.

El módulo `evidencia/application` contiene contratos, reglas y coordinación;
`infrastructure` implementa PostgreSQL y HTTP. La evaluación local tiene una
marca independiente de los recibos externos. Avisos y exportación son salidas
independientes, configurables por instalación y desactivadas por defecto.
El adaptador HTTP confirma UUID y SHA-256 de los bytes recibidos; el receptor
es idempotente y persiste antes de responder. No se asume que un webhook
comercial implemente ese contrato ni que un túnel sea almacenamiento durable.

## Consecuencias

El modo local utiliza el software distribuido y no exige contratar servicios.
Cambiar proveedor externo no cambia la aplicación; cambiar motor requiere
adaptadores y equivalentes a los triggers y privilegios, con pruebas de
atomicidad. Mover PostgreSQL conserva UUID, colas, evaluación y recibos.

El administrador de base/host conserva poder sobre los registros locales.
La resistencia a esa identidad requiere almacenamiento independiente con
retención y control de credenciales propios. Sin salida configurada no se
afirma copia externa ni notificación remota. Una alerta entregada no demuestra
resolución de un incidente. La implementación apoya controles de seguridad y
privacidad; no declara certificación de la institución.
