-- +goose Up
-- Reduce exposición sin borrar credenciales ni cambiar las claves del SO.
UPDATE equipo_cuenta SET visibilidad='SOLO_ADMIN', actualizada_en=now()
WHERE privilegio='ADMINISTRADOR' AND visibilidad='PUBLICA';
ALTER TABLE equipo_cuenta ADD CONSTRAINT chk_cuenta_privilegiada_reservada
CHECK (privilegio <> 'ADMINISTRADOR' OR visibilidad = 'SOLO_ADMIN');

-- +goose Down
ALTER TABLE equipo_cuenta DROP CONSTRAINT chk_cuenta_privilegiada_reservada;
-- Revertir el esquema nunca vuelve a publicar un secreto restringido.
