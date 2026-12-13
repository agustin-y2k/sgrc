#!/usr/bin/env python3
"""Prepara configuración local privada sin reemplazar archivos existentes."""

import os
import secrets
from pathlib import Path


SECRETOS = {
    "POSTGRES_PASSWORD", "DB_APP_PASSWORD", "DB_MIGRATOR_PASSWORD", "JWT_SECRET", "OUTBOX_SECRET", "CUENTAS_SECRET",
    "SEED_ADMIN_PASSWORD", "ADMIN_AUX_PASSWORD", "DOCENTE_PASSWORD", "AUDIT_CORRELATION_SECRET",
    "GRAFANA_PASSWORD",
}


def crear_si_falta(destino, contenido):
    try:
        fd = os.open(destino, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    except FileExistsError:
        if not destino.is_file():
            raise RuntimeError(f"{destino.name} existe pero no es un archivo")
        print(f"Se conserva {destino.name}")
        return
    with os.fdopen(fd, "w") as archivo:
        archivo.write(contenido)
    print(f"Creado {destino.name} (privado, permisos 0600)")


def main():
    raiz = Path(__file__).resolve().parents[1]
    lineas = (raiz / ".env.local.example").read_text().splitlines()
    encontradas = set()
    for i, linea in enumerate(lineas):
        clave, separador, valor = linea.partition("=")
        if separador and clave in SECRETOS:
            if valor != "cambiar":
                raise RuntimeError(f"La plantilla debe conservar el marcador de {clave}")
            encontradas.add(clave)
            lineas[i] = f"{clave}=LocalA1!{secrets.token_urlsafe(32)}"
    if encontradas != SECRETOS:
        raise RuntimeError("La plantilla local no contiene todos los secretos esperados")
    # Las plantillas deben estar completas antes de crear cualquier archivo.
    compose = (raiz / "docker-compose.local.example.yml").read_text()
    inicio = next(i for i, linea in enumerate(lineas) if linea and not linea.startswith("#"))
    configuracion = (
        "# CONFIGURACIÓN PRIVADA LOCAL. Contiene claves generadas: no publicar.\n"
        "# make local-init conserva este archivo si ya existe.\n\n"
        + "\n".join(lineas[inicio:]) + "\n"
    )
    inicio_compose = next(i for i, linea in enumerate(compose.splitlines())
                          if linea and not linea.startswith("#"))
    compose_privado = (
        "# CONFIGURACIÓN PRIVADA LOCAL. No publicar ajustes de esta instalación.\n"
        "# Los cambios reutilizables se incorporan a docker-compose.local.example.yml.\n"
        + "\n".join(compose.splitlines()[inicio_compose:]) + "\n"
    )
    crear_si_falta(raiz / ".env.local", configuracion)
    # Amplía instalaciones anteriores sin reemplazar ninguna clave existente.
    destino = raiz / ".env.local"
    actual = destino.read_text()
    presentes = {linea.partition("=")[0] for linea in actual.splitlines() if "=" in linea and not linea.startswith("#")}
    nuevas = [linea for linea in configuracion.splitlines()
              if "=" in linea and not linea.startswith("#")
              and linea.partition("=")[0] not in presentes
              and linea.partition("=")[0].startswith(("DB_", "POSTGRES_SSL", "APP_DATABASE_", "MIGRATION_DATABASE_", "ADMIN_DATABASE_", "AUDIT_"))]
    if nuevas:
        with destino.open("a") as archivo:
            archivo.write("\n# Roles separados para hardening; secretos anteriores conservados.\n" + "\n".join(nuevas) + "\n")
        print("Agregadas variables de roles y conexión faltantes (valores privados).")
    destino.chmod(0o600)

    crear_si_falta(raiz / "docker-compose.local.yml", compose_privado)
    print("Configuración lista. Las contraseñas se consultan en .env.local.")


if __name__ == "__main__":
    main()
