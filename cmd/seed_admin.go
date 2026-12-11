package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	authdomain "github.com/agustin-y2k/sgrc/internal/auth/domain"
	"github.com/agustin-y2k/sgrc/internal/shared/adminseed"
	"github.com/agustin-y2k/sgrc/internal/shared/security"
)

// pgxUsuarioRepo implementa adminseed.Repo contra Postgres real.
type pgxUsuarioRepo struct {
	pool *pgxpool.Pool
}

// ExisteAdminActivo mira el estado además del rol: un ADMIN en BAJA no puede
// entrar, así que para lo que decide esta consulta —si el sistema tiene
// acceso administrativo— es como si no estuviera.
func (r *pgxUsuarioRepo) ExisteAdminActivo(ctx context.Context) (bool, error) {
	var existe bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM usuario WHERE rol = 'ADMIN' AND estado = 'APROBADA')`,
	).Scan(&existe)
	return existe, err
}

// CrearAdmin sólo admite la creación inicial sobre una base sin usuarios.
// Recuperar una instalación existente es un procedimiento distinto.
func (r *pgxUsuarioRepo) CrearAdmin(ctx context.Context, email, passwordHash string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(1397183044)`); err != nil {
		return err
	}
	var usuarios int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM usuario`).Scan(&usuarios); err != nil {
		return err
	}
	if usuarios != 0 {
		return errors.New("la base ya tiene usuarios: el bootstrap no puede reactivar ni reemplazar cuentas")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO usuario(nombre,apellido,email,password_hash,rol,estado,fecha_aprobacion) VALUES('Admin','Inicial',$1,$2,'ADMIN','APROBADA',now())`, email, passwordHash); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	log.Print("bootstrap: administrador inicial creado")
	return nil
}

func ejecutarBootstrap(dsn string) int {
	ctx, cancelar := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelar()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, "no se pudo conectar para crear el administrador inicial")
		return 1
	}
	defer pool.Close()
	if err := verificarEsquema(ctx, pool); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := verificarRolDeEjecucion(ctx, pool); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := seedAdminSiHaceFalta(ctx, pool, os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// seedAdminSiHaceFalta se ejecuta sólo desde la operación bootstrap — envuelve
// adminseed.SembrarSiHaceFalta con las piezas concretas (Postgres + argon2id
// vía internal/shared/security + variables de entorno reales).
func seedAdminSiHaceFalta(ctx context.Context, pool *pgxpool.Pool, getenv func(string) string) error {
	repo := &pgxUsuarioRepo{pool: pool}
	// Se normaliza con la misma función que usa el registro: si el .env trae
	// "Admin@Escuela.test", la fila tiene que quedar igual que si esa cuenta
	// se hubiera creado desde la aplicación. El ON CONFLICT de arriba ya compara
	// por lower(email) y no se dejaría engañar, pero la fila guardada sí queda
	// con la caja que venga del .env, y esa es la que se ve en pantalla.
	email := authdomain.NormalizarEmail(getenv("SEED_ADMIN_EMAIL"))
	password := getenv("SEED_ADMIN_PASSWORD")
	return adminseed.SembrarSiHaceFalta(ctx, repo, security.HashPassword, email, password)
}
