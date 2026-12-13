-- +goose Up
-- Que no queden credenciales no vuelve a habilitar un alta por contraseña:
-- una cuenta que ya configuró MFA deberá recuperarlo con el segundo factor.
ALTER TABLE usuario ADD COLUMN mfa_iniciada_en timestamptz;

CREATE TABLE mfa_credencial (
    id uuid PRIMARY KEY,
    usuario_id uuid NOT NULL REFERENCES usuario(id) ON DELETE CASCADE,
    rp_id varchar(253) NOT NULL,
    user_handle bytea NOT NULL CHECK (octet_length(user_handle) BETWEEN 1 AND 64),
    credential_id bytea NOT NULL UNIQUE CHECK (octet_length(credential_id) BETWEEN 1 AND 1024),
    datos bytea NOT NULL CHECK (octet_length(datos) BETWEEN 1 AND 131072),
    nombre varchar(100) NOT NULL CHECK (length(btrim(nombre)) BETWEEN 1 AND 100),
    creada_en timestamptz NOT NULL DEFAULT now(),
    ultimo_uso timestamptz
);
CREATE INDEX idx_mfa_credencial_usuario ON mfa_credencial(usuario_id,rp_id);

ALTER TABLE sesion ADD COLUMN mfa_verificada_en timestamptz;
ALTER TABLE sesion ADD COLUMN mfa_credencial_id uuid REFERENCES mfa_credencial(id) ON DELETE SET NULL;
ALTER TABLE sesion ADD COLUMN mfa_recuperacion boolean NOT NULL DEFAULT false;

CREATE TABLE mfa_desafio (
    id uuid PRIMARY KEY,
    usuario_id uuid NOT NULL REFERENCES usuario(id) ON DELETE CASCADE,
    sesion_id uuid NOT NULL REFERENCES sesion(id) ON DELETE CASCADE,
    proposito varchar(16) NOT NULL CHECK (proposito IN ('registro', 'verificacion')),
    datos bytea NOT NULL CHECK (octet_length(datos) BETWEEN 1 AND 131072),
    vence_en timestamptz NOT NULL
);
CREATE INDEX idx_mfa_desafio_vencimiento ON mfa_desafio(vence_en);

CREATE TABLE mfa_codigo_recuperacion (
    usuario_id uuid NOT NULL REFERENCES usuario(id) ON DELETE CASCADE,
    codigo_hash bytea NOT NULL CHECK (octet_length(codigo_hash)=32),
    usado_en timestamptz,
    PRIMARY KEY (usuario_id, codigo_hash)
);

-- +goose Down
DROP TABLE mfa_codigo_recuperacion;
DROP TABLE mfa_desafio;
ALTER TABLE sesion DROP COLUMN mfa_recuperacion;
ALTER TABLE sesion DROP COLUMN mfa_credencial_id;
ALTER TABLE sesion DROP COLUMN mfa_verificada_en;
DROP TABLE mfa_credencial;
ALTER TABLE usuario DROP COLUMN mfa_iniciada_en;
