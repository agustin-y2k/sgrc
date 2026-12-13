# ADR 004 — Permisos explícitos y MFA con identidad portable

Estado: aceptado para la etapa de control de acceso.

## Contexto

La institución necesita separar administración, entregas y auditoría, proteger acciones sensibles y conservar la posibilidad de trasladar PostgreSQL o sustituir el motor. La identidad de una passkey depende del sitio público y del usuario, no del proveedor de base.

## Decisión

- Mantener un catálogo puro y cerrado de permisos por tarea. Cada ruta comprueba capacidades después de consultar estado, rol y versión vigentes. El cliente recibe una proyección para presentar acciones; no define autorizaciones.
- Ofrecer cuatro perfiles exclusivos: ADMIN, DOCENTE, OPERADOR y AUDITOR. Cambiar perfil conserva historia y relaciones, incrementa versión de sesión y requiere administrador distinto del titular. No se incorpora un editor arbitrario de permisos.
- Exigir WebAuthn con verificación de usuario a ADMIN/OPERADOR/AUDITOR después de contraseña o Google. Utilizar la biblioteca mantenida `go-webauthn/webauthn`; evitar criptografía propia en producción. Solicitar atestación `none`.
- Persistir el UUID como handle binario, RP ID y registro público completo de credencial. El correo mutable no identifica el autenticador. No almacenar biometría, PIN ni claves privadas.
- Separar contrato de aplicación (`GestorMFA`) de adaptador PostgreSQL/WebAuthn. El adaptador consume desafíos una vez y utiliza transacciones/bloqueos para factores, códigos, prueba de sesión y auditoría. Las migraciones 038–040 no contienen identidades de proveedor ni secretos de instalación. Los índices de la 040 cubren las referencias utilizadas al borrar desafíos y retirar llaves.
- Rotar el secreto opaco manteniendo ID público y límite absoluto de sesión. Exigir prueba reciente para acciones sensibles y no reejecutar escrituras automáticamente desde la interfaz.
- Recuperar con primer factor reciente y código aleatorio de un solo uso, guardado sólo como hash. La recuperación restringe la sesión hasta inscribir una llave nueva. Una marca persistente impide que borrar llaves o cambiar contraseña reactive el registro sin MFA.

## Consecuencias

Conservar dominio y UUID permite cambiar servidor/proveedor sin volver a inscribir llaves. Cambiar dominio requiere planificar recuperación o reinscripción. Cambiar motor requiere implementar atomicidad equivalente y migrar bytes, metadatos y revocaciones; JSON portable no sustituye esas garantías.

Los clientes API privilegiados deben completar WebAuthn. La pérdida total de factores y códigos exige gestión institucional del incidente; no existe bypass por reset de contraseña. La restauración de un backup requiere reconciliar factores/códigos revocados e invalidar sesiones y desafíos antes de reabrir.

Procedimiento y límites: [acceso por tarea y passkeys](../20-acceso-por-tarea-y-passkeys.md).
