package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/agustin-y2k/sgrc/internal/shared/secretos"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Recifrar sólo cambia la protección de los datos, nunca las contraseñas de
// los equipos. La transacción falla completa si falta una clave de lectura.
func recifrarDatos(ctx context.Context, pool *pgxpool.Pool, cuentas, eventos *secretos.Cifrador) (int, int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Mismo lock del despachador: no cambia payloads mientras se entregan.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(0x534752430018)); err != nil {
		return 0, 0, err
	}
	type dato struct{ id, contexto, cifrado string }
	var datos []dato
	rows, err := tx.Query(ctx, `SELECT id::text,equipo_id::text,password_cifrada FROM equipo_cuenta WHERE password_cifrada IS NOT NULL AND password_cifrada<>'' ORDER BY id FOR UPDATE`)
	if err != nil {
		return 0, 0, err
	}
	for rows.Next() {
		var id, equipo, cifrado string
		if err := rows.Scan(&id, &equipo, &cifrado); err != nil {
			rows.Close()
			return 0, 0, err
		}
		datos = append(datos, dato{id, "equipo_cuenta:" + equipo + ":" + id, cifrado})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	nCuentas := 0
	for _, d := range datos {

		claro, err := cuentas.DescifrarConContexto(d.cifrado, d.contexto)
		if err != nil {
			return 0, 0, fmt.Errorf("no se pudo leer una credencial; se revierte el recifrado completo")
		}
		if cuentas.Vigente(d.cifrado, true) {
			continue
		}
		cifrado, err := cuentas.CifrarConContexto(claro, d.contexto)
		if err != nil {
			return 0, 0, err
		}
		if _, err := tx.Exec(ctx, `UPDATE equipo_cuenta SET password_cifrada=$2 WHERE id=$1`, d.id, cifrado); err != nil {
			return 0, 0, err
		}
		nCuentas++
	}
	rows, err = tx.Query(ctx, `SELECT id::text,tipo,clase,payload FROM evento_pendiente WHERE procesado_en IS NULL ORDER BY id FOR UPDATE`)
	if err != nil {
		return 0, 0, err
	}
	datos = nil
	for rows.Next() {
		var id, tipo, clase, cifrado string
		if err := rows.Scan(&id, &tipo, &clase, &cifrado); err != nil {
			rows.Close()
			return 0, 0, err
		}
		datos = append(datos, dato{id, "evento:" + tipo + ":" + clase, cifrado})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	nEventos := 0
	for _, d := range datos {

		claro, err := eventos.DescifrarConContexto(d.cifrado, d.contexto)
		if err != nil {
			return 0, 0, fmt.Errorf("no se pudo leer un evento; se revierte el recifrado completo")
		}
		if eventos.Vigente(d.cifrado, true) {
			continue
		}
		cifrado, err := eventos.CifrarConContexto(claro, d.contexto)
		if err != nil {
			return 0, 0, err
		}
		if _, err := tx.Exec(ctx, `UPDATE evento_pendiente SET payload=$2 WHERE id=$1::bigint`, d.id, cifrado); err != nil {
			return 0, 0, err
		}
		nEventos++
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, 0, err
	}
	return nCuentas, nEventos, nil
}

func ejecutarRecifrado(dsn string) int {
	ctx, cancelar := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancelar()
	cuentas, err := secretos.NuevoConAnteriores(os.Getenv("CUENTAS_SECRET"), os.Getenv("CUENTAS_SECRET_ANTERIORES_JSON"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "configuración de claves de cuentas inválida")
		return 1
	}
	secretoEventos := os.Getenv("OUTBOX_SECRET")
	if secretoEventos == "" {
		secretoEventos = "eventos:" + os.Getenv("JWT_SECRET")
	}
	eventos, err := secretos.NuevoConAnteriores(secretoEventos, os.Getenv("OUTBOX_SECRET_ANTERIORES_JSON"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "configuración de claves de eventos inválida")
		return 1
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "no se pudo abrir la conexión de recifrado")
		return 1
	}
	defer pool.Close()
	if err := verificarRolDeEjecucion(ctx, pool); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	c, e, err := recifrarDatos(ctx, pool, cuentas, eventos)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("Recifrado confirmado: %d credenciales y %d eventos.\n", c, e)
	return 0
}
