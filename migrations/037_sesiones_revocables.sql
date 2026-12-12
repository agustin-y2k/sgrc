-- +goose Up
CREATE TABLE sesion (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash)=32),
    usuario_id uuid NOT NULL REFERENCES usuario(id) ON DELETE CASCADE,
    version_sesion integer NOT NULL CHECK (version_sesion>=0),
    debe_cambiar_password boolean NOT NULL,
    recordarme boolean NOT NULL,
    creada_en timestamptz NOT NULL,
    ultimo_uso timestamptz NOT NULL,
    vence_en timestamptz NOT NULL,
    revocada_en timestamptz,
    CHECK (creada_en<=ultimo_uso AND ultimo_uso<=vence_en)
);
CREATE INDEX idx_sesion_usuario ON sesion(usuario_id, creada_en DESC);
CREATE INDEX idx_sesion_vencimiento ON sesion(vence_en);

-- +goose Down
DROP TABLE sesion;
