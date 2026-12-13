-- +goose Up
-- Los borrados de usuario/sesión y el retiro de una llave deben resolver
-- sus referencias sin recorrer todas las sesiones o desafíos de la institución.
-- La primera columna cubre cada foránea; el índice compuesto también sirve
-- al reemplazo de desafíos por usuario, sesión y propósito.
CREATE INDEX idx_mfa_desafio_usuario_sesion_proposito
    ON mfa_desafio(usuario_id, sesion_id, proposito);
CREATE INDEX idx_mfa_desafio_sesion ON mfa_desafio(sesion_id);
CREATE INDEX idx_sesion_mfa_credencial ON sesion(mfa_credencial_id)
    WHERE mfa_credencial_id IS NOT NULL;

-- +goose Down
DROP INDEX idx_sesion_mfa_credencial;
DROP INDEX idx_mfa_desafio_sesion;
DROP INDEX idx_mfa_desafio_usuario_sesion_proposito;
