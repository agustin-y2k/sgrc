-- +goose Up
ALTER TABLE usuario DROP CONSTRAINT usuario_rol_check;
ALTER TABLE usuario ADD CONSTRAINT usuario_rol_check
    CHECK (rol IN ('ADMIN', 'DOCENTE', 'OPERADOR', 'AUDITOR'));

-- +goose Down
-- No se convierten perfiles limitados en administradores al retroceder.
-- Si existen OPERADOR/AUDITOR, el rollback falla y conserva sus restricciones.
ALTER TABLE usuario DROP CONSTRAINT usuario_rol_check;
ALTER TABLE usuario ADD CONSTRAINT usuario_rol_check CHECK (rol IN ('ADMIN', 'DOCENTE'));
