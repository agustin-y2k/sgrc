-- +goose Up
ALTER TABLE audit_log ALTER COLUMN creado_en SET DEFAULT clock_timestamp();
ALTER TABLE audit_log
    ADD COLUMN categoria varchar(16) NOT NULL DEFAULT 'negocio'
        CHECK (categoria IN ('negocio','seguridad','control')),
    ADD COLUMN resultado varchar(16) NOT NULL DEFAULT 'exito'
        CHECK (resultado IN ('exito','rechazado','error')),
    ADD COLUMN solicitud_id uuid,
    ADD COLUMN sesion_id uuid,
    ADD COLUMN origen_ref varchar(48) CHECK (origen_ref ~ '^o1\.[A-Za-z0-9_-]{43}$'),
    ADD COLUMN sujeto_ref varchar(48) CHECK (sujeto_ref ~ '^u1\.[A-Za-z0-9_-]{43}$');

CREATE INDEX idx_audit_seguridad_reciente ON audit_log(creado_en, accion)
    WHERE categoria='seguridad' OR categoria='control';

-- Un objeto temporal del escritor no puede sustituir el destino del trigger.
ALTER FUNCTION auditar_cambio_sensible() SET search_path=pg_catalog,public,pg_temp;

-- Una entrega por registro evita perder commits fuera de orden. No se usa
-- un cursor MAX(id): una transacción anterior puede confirmar más tarde.
CREATE TABLE auditoria_envio (
    evento_id uuid PRIMARY KEY REFERENCES audit_log(id) ON DELETE RESTRICT,
    secuencia bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
    evaluada_en timestamptz,
    datos bytea NOT NULL CHECK (octet_length(datos) BETWEEN 1 AND 65536),
    creada_en timestamptz NOT NULL DEFAULT now(),
    lease_id uuid,
    retenido_hasta timestamptz,
    proximo_intento timestamptz NOT NULL DEFAULT now(),
    confirmado_en timestamptz,
    intentos integer NOT NULL DEFAULT 0 CHECK (intentos >= 0),
    ultimo_codigo varchar(32)
);
CREATE INDEX idx_auditoria_envio_pendiente ON auditoria_envio(proximo_intento, secuencia)
    WHERE confirmado_en IS NULL;

CREATE INDEX idx_auditoria_envio_evaluar ON auditoria_envio(secuencia) WHERE evaluada_en IS NULL;

CREATE TABLE auditoria_aviso (
    id uuid PRIMARY KEY,
    regla varchar(48) NOT NULL,
    agrupacion varchar(100) NOT NULL,
    ventana timestamptz NOT NULL,
    datos bytea NOT NULL CHECK (octet_length(datos) BETWEEN 1 AND 32768),
    creada_en timestamptz NOT NULL DEFAULT now(),
    lease_id uuid,
    retenido_hasta timestamptz,
    proximo_intento timestamptz NOT NULL DEFAULT now(),
    confirmado_en timestamptz,
    intentos integer NOT NULL DEFAULT 0 CHECK (intentos >= 0),
    ultimo_codigo varchar(32),
    UNIQUE(regla, agrupacion, ventana)
);
CREATE INDEX idx_auditoria_aviso_pendiente ON auditoria_aviso(proximo_intento, creada_en)
    WHERE confirmado_en IS NULL;

CREATE TABLE auditoria_salida_estado (
    destino varchar(16) PRIMARY KEY CHECK (destino IN ('evidencia','alerta')),
    ultimo_intento timestamptz,
    ultimo_exito timestamptz,
    ultimo_codigo varchar(32)
);

-- +goose StatementBegin
CREATE FUNCTION completar_contexto_auditoria() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.solicitud_id := coalesce(NEW.solicitud_id, nullif(current_setting('sgrc.solicitud',true),'')::uuid);
    NEW.sesion_id := coalesce(NEW.sesion_id, nullif(current_setting('sgrc.sesion',true),'')::uuid);
    NEW.origen_ref := coalesce(NEW.origen_ref, nullif(current_setting('sgrc.origen_ref',true),''));
    NEW.sujeto_ref := coalesce(NEW.sujeto_ref, nullif(current_setting('sgrc.sujeto_ref',true),''));
    IF NEW.accion='AUDITORIA_CONTROL' THEN
        NEW.categoria := 'control';
    ELSIF NEW.accion LIKE 'MFA\_%' ESCAPE '\' OR NEW.accion IN (
        'LOGIN_ACEPTADO','LOGIN_RECHAZADO','LOGOUT','SESION_REVOCADA',
        'PASSWORD_CAMBIADA','ROL_ASIGNADO','MFA_RECHAZADO','RECUPERACION_RECHAZADA',
        'ACCESO_DENEGADO','LIMITE_DE_INTENTOS','PASSWORD_RESETEADA',
        'PASSWORD_RECUPERADA_POR_EMAIL','ROL_PROMOVIDO_A_ADMIN','ROL_DEGRADADO_A_DOCENTE',
        'ADMIN_CREADO','CUENTA_ELIMINADA_DEFINITIVAMENTE','PASSWORD_DE_EQUIPO_REVELADA',
        'ESTRUCTURA_EXPORTADA'
    ) THEN
        NEW.categoria := 'seguridad';
    END IF;
    -- Seguridad usa referencias HMAC; no duplica IP en claro. El histórico
    -- previo permanece intacto y se trata mediante la política de retención.
    IF NEW.categoria IN ('seguridad','control') THEN NEW.ip_origen := NULL; END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER contexto_de_auditoria BEFORE INSERT ON audit_log
    FOR EACH ROW EXECUTE FUNCTION completar_contexto_auditoria();

-- El escritor puede agregar auditoría, pero no editar sus entregas. La función
-- tiene objetos calificados y search_path fijo; no ejecuta SQL del llamador.
-- +goose StatementBegin
CREATE FUNCTION encolar_evidencia_auditoria() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE
    evidencia jsonb;
BEGIN
    evidencia := jsonb_strip_nulls(jsonb_build_object(
        'version',1,'eventoId',NEW.id,'fecha',NEW.creado_en,
        'actorId',nullif(NEW.usuario_id,'00000000-0000-0000-0000-000000000000'::uuid),
        'accion',CASE WHEN NEW.accion ~ '^[A-Z][A-Z0-9_]{0,99}$' THEN NEW.accion ELSE 'OTRO_EVENTO' END,
        'entidad',CASE WHEN NEW.entidad ~ '^[a-z][a-z0-9_]{0,49}$' THEN NEW.entidad ELSE 'otra' END,
        'entidadId',NEW.entidad_id,'categoria',NEW.categoria,'resultado',NEW.resultado,
        'solicitudId',NEW.solicitud_id,'sesionId',NEW.sesion_id,
        'origenRef',NEW.origen_ref,'sujetoRef',NEW.sujeto_ref,
        'omitidos',CASE WHEN NEW.accion='AUDITORIA_CONTROL' AND jsonb_typeof(NEW.detalle->'omitidos')='number'
            THEN NEW.detalle->'omitidos' END,
        'codigo',CASE WHEN NEW.detalle->>'codigo' IN (
            'credenciales','google','recuperacion','mfa','permiso','sesion','intentos','operacion','sistema'
        ) THEN NEW.detalle->>'codigo' END
    ));
    -- No se exportan detalle libre, IP, nombres, emails, contraseñas o cuerpos.
    INSERT INTO public.auditoria_envio(evento_id,datos)
        VALUES(NEW.id,convert_to(evidencia::text,'UTF8'));
    RETURN NULL;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION encolar_evidencia_auditoria() FROM PUBLIC;
CREATE TRIGGER evidencia_durable AFTER INSERT ON audit_log
    FOR EACH ROW EXECUTE FUNCTION encolar_evidencia_auditoria();

-- +goose Down
ALTER TABLE audit_log ALTER COLUMN creado_en SET DEFAULT now();
ALTER FUNCTION auditar_cambio_sensible() RESET search_path;
DROP TRIGGER evidencia_durable ON audit_log;
DROP FUNCTION encolar_evidencia_auditoria();
DROP TRIGGER contexto_de_auditoria ON audit_log;
DROP FUNCTION completar_contexto_auditoria();
DROP TABLE auditoria_salida_estado;
DROP TABLE auditoria_aviso;
DROP TABLE auditoria_envio;
DROP INDEX idx_audit_seguridad_reciente;
ALTER TABLE audit_log DROP COLUMN sujeto_ref,DROP COLUMN origen_ref,
    DROP COLUMN sesion_id,DROP COLUMN solicitud_id,DROP COLUMN resultado,DROP COLUMN categoria;
