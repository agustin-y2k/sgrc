// Package infrastructure implementa application.Repo contra PostgreSQL
// real (pgx). Es la única capa de internal/auth que conoce SQL.
package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/agustin-y2k/sgrc/internal/auth/application"
	"github.com/agustin-y2k/sgrc/internal/auth/domain"
	"github.com/agustin-y2k/sgrc/internal/shared/paginacion"
	"github.com/agustin-y2k/sgrc/internal/shared/pgtransaccion"
)

// textoOpcional convierte "" a NULL: la columna es nullable y guardar la
// cadena vacía haría que "no lo declaró" y "lo dejó en blanco" se vean
// distinto en la base sin serlo.
func textoOpcional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func textoDe(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// codigoViolacionUnica es el código de error de Postgres para una violación
// de constraint UNIQUE (email duplicado, en nuestro caso).
const codigoViolacionUnica = "23505"

// codigoTextoInvalido: SQLSTATE 22P02 — "invalid input syntax for type X".
const codigoTextoInvalido = "22P02"

// PostgresRepo implementa application.Repo.
var _ application.Repo = (*PostgresRepo)(nil)

// consultor es el subconjunto de pgx que usan las consultas de este paquete —
// lo satisfacen tanto *pgxpool.Pool como pgx.Tx, que es lo que permite reusar
// los mismos métodos dentro y fuera de una transacción.
type consultor interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type PostgresRepo struct {
	db consultor
	// pool es nil cuando el repo ya está atado a una transacción.
	pool *pgxpool.Pool
}

func NewPostgresRepo(pool *pgxpool.Pool) *PostgresRepo {
	return &PostgresRepo{db: pool, pool: pool}
}

// EnTransaccion corre fn dentro de una única transacción.
func (r *PostgresRepo) EnTransaccion(ctx context.Context, fn func(application.Repo) error) error {
	if tx := pgtransaccion.DeContexto(ctx); tx != nil {
		return fn(&PostgresRepo{db: tx})
	}
	if r.pool == nil {
		return fn(r)
	}

	tx, err := pgtransaccion.Abrir(ctx, r.pool)
	if err != nil {
		return fmt.Errorf("iniciando transacción: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op si ya se hizo Commit

	if err := fn(&PostgresRepo{db: tx.Tx}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func esViolacionUnica(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == codigoViolacionUnica
}

func esIDInvalido(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == codigoTextoInvalido
}

// codigoViolacionFK: SQLSTATE 23503 — "foreign_key_violation".
const codigoViolacionFK = "23503"

func esViolacionFK(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == codigoViolacionFK
}

// errorDeFilas centraliza el chequeo de rows.Err(): pool.Query() no siempre
// devuelve el error de sintaxis inmediatamente — a veces aparece recién acá,
// después del loop.
func errorDeFilas(rows pgx.Rows) error {
	err := rows.Err()
	if err == nil {
		return nil
	}
	if esIDInvalido(err) {
		return application.ErrIDInvalido
	}
	return fmt.Errorf("iterando filas: %w", err)
}

const columnasUsuario = `id, nombre, apellido, email, password_hash, debe_cambiar_password, rol, estado, fecha_registro, fecha_aprobacion, aprobado_por, curso_solicitado, materia_solicitada, rol_solicitado, cargo_solicitado, google_sub, version_sesion,
 EXISTS(SELECT 1 FROM baja_usuario b WHERE b.usuario_id=usuario.id AND b.completada_en IS NULL)`

// BuscarPorEmail compara contra lower(email) y no contra la columna pelada.
func (r *PostgresRepo) BuscarPorEmail(ctx context.Context, email string) (*domain.Usuario, error) {
	row := r.conexion(ctx).QueryRow(ctx, `SELECT `+columnasUsuario+` FROM usuario WHERE lower(email) = lower($1)`, email)
	return escanearUsuario(row)
}

func (r *PostgresRepo) BuscarPorID(ctx context.Context, id string) (*domain.Usuario, error) {
	row := r.conexion(ctx).QueryRow(ctx, `SELECT `+columnasUsuario+` FROM usuario WHERE id = $1`, id)
	return escanearUsuario(row)
}

// BuscarPorGoogleSub resuelve el vínculo con una cuenta de Google.
func (r *PostgresRepo) BuscarPorGoogleSub(ctx context.Context, sub string) (*domain.Usuario, error) {
	if sub == "" {
		return nil, application.ErrUsuarioNoEncontrado
	}
	row := r.conexion(ctx).QueryRow(ctx,
		`SELECT `+columnasUsuario+` FROM usuario WHERE google_sub IS NOT NULL AND google_sub = $1`, sub)
	return escanearUsuario(row)
}

// filaUsuario son los destinos de un Scan sobre columnasUsuario, en ese mismo
// orden.
type filaUsuario struct {
	u                 domain.Usuario
	rolStr, estadoStr string
	// Las columnas nullable se escanean a *string y recién después se
	// traducen a "" — pgx no puede escribir un NULL en un string pelado.
	passwordHash, curso, materia, rolSolicitado, cargoSolicitado, googleSub *string
}

func (f *filaUsuario) destinos() []any {
	return []any{
		&f.u.ID, &f.u.Nombre, &f.u.Apellido, &f.u.Email, &f.passwordHash,
		&f.u.DebeCambiarPassword, &f.rolStr, &f.estadoStr, &f.u.FechaRegistro,
		&f.u.FechaAprobacion, &f.u.AprobadoPor, &f.curso, &f.materia, &f.rolSolicitado,
		&f.cargoSolicitado, &f.googleSub,
		&f.u.VersionSesion,
		&f.u.BajaPendiente,
	}
}

// usuario arma la entidad con lo escaneado, validando contra el dominio lo
// que en la base es un VARCHAR suelto.
func (f *filaUsuario) usuario() (*domain.Usuario, error) {
	rol, err := domain.ParseRol(f.rolStr)
	if err != nil {
		return nil, fmt.Errorf("rol inválido en la base para usuario %s: %w", f.u.ID, err)
	}
	estado, err := domain.ParseEstado(f.estadoStr)
	if err != nil {
		return nil, fmt.Errorf("estado inválido en la base para usuario %s: %w", f.u.ID, err)
	}
	f.u.Rol = rol
	f.u.Estado = estado
	f.u.PasswordHash = textoDe(f.passwordHash)
	f.u.CursoSolicitado = textoDe(f.curso)
	f.u.MateriaSolicitada = textoDe(f.materia)
	f.u.RolSolicitado = textoDe(f.rolSolicitado)
	f.u.CargoSolicitado = textoDe(f.cargoSolicitado)
	f.u.GoogleSub = textoDe(f.googleSub)

	return &f.u, nil
}

// escanearUsuarioConTotal es escanearUsuario más la columna que agrega
// COUNT(*) OVER() al listado paginado.
func escanearUsuarioConTotal(row pgx.Row, total *int) (*domain.Usuario, error) {
	var f filaUsuario
	if err := row.Scan(append(f.destinos(), total)...); err != nil {
		return nil, fmt.Errorf("escaneando usuario: %w", err)
	}
	return f.usuario()
}

// escanearUsuario centraliza el mapeo fila→entidad, incluyendo la traducción
// de "no encontrado" al error de negocio que application/ espera (nunca dejar
// que pgx.ErrNoRows se filtre hacia arriba tal cual).
func escanearUsuario(row pgx.Row) (*domain.Usuario, error) {
	var f filaUsuario
	if err := row.Scan(f.destinos()...); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, application.ErrUsuarioNoEncontrado
		}
		if esIDInvalido(err) {
			return nil, application.ErrIDInvalido
		}
		return nil, fmt.Errorf("escaneando usuario: %w", err)
	}
	return f.usuario()
}

func (r *PostgresRepo) Crear(ctx context.Context, u *domain.Usuario) error {
	_, err := r.conexion(ctx).Exec(ctx, `
		INSERT INTO usuario (id, nombre, apellido, email, password_hash, debe_cambiar_password, rol, estado, fecha_registro, curso_solicitado, materia_solicitada, rol_solicitado, cargo_solicitado, google_sub,fecha_aprobacion,aprobado_por)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14,$15,$16)
	`, u.ID, u.Nombre, u.Apellido, u.Email, textoOpcional(u.PasswordHash), u.DebeCambiarPassword,
		string(u.Rol), string(u.Estado), u.FechaRegistro,
		textoOpcional(u.CursoSolicitado), textoOpcional(u.MateriaSolicitada),
		textoOpcional(u.RolSolicitado), textoOpcional(u.CargoSolicitado),
		textoOpcional(u.GoogleSub), u.FechaAprobacion, u.AprobadoPor)

	if err != nil {
		if esViolacionUnica(err) {
			return application.ErrEmailYaRegistrado
		}
		if esViolacionFK(err) {
			return application.ErrReferenciaInexistente
		}
		if esIDInvalido(err) {
			return application.ErrIDInvalido
		}
		return fmt.Errorf("insertando usuario: %w", err)
	}
	return nil
}

// actualizarUsuario devuelve la fila realmente persistida, para que los tokens
// no se firmen con una copia anterior a un cambio de permisos o contraseña.
func (r *PostgresRepo) actualizarUsuario(ctx context.Context, id, sql string, args ...any) (*domain.Usuario, error) {
	u, err := escanearUsuario(r.conexion(ctx).QueryRow(ctx, sql+" RETURNING "+columnasUsuario, args...))
	if errors.Is(err, application.ErrUsuarioNoEncontrado) {
		if _, buscarErr := r.BuscarPorID(ctx, id); buscarErr != nil {
			return nil, buscarErr
		}
		return nil, application.ErrUsuarioModificado
	}
	if esViolacionUnica(err) {
		return nil, application.ErrEmailYaRegistrado
	}
	return u, err
}

func (r *PostgresRepo) ActualizarPerfil(ctx context.Context, anterior *domain.Usuario, nombre, apellido string) (*domain.Usuario, error) {
	return r.actualizarUsuario(ctx, anterior.ID, `UPDATE usuario SET nombre=$2, apellido=$3
  WHERE id=$1 AND estado=$4 AND rol=$5 AND version_sesion=$6`,
		anterior.ID, nombre, apellido, string(anterior.Estado), string(anterior.Rol), anterior.VersionSesion)
}

func (r *PostgresRepo) ActualizarPassword(ctx context.Context, anterior *domain.Usuario, hash string, temporal bool) (*domain.Usuario, error) {
	return r.actualizarUsuario(ctx, anterior.ID, `UPDATE usuario SET password_hash=$2,
  debe_cambiar_password=$3, version_sesion=version_sesion+1
  WHERE id=$1 AND estado=$4 AND version_sesion=$5
  AND password_hash IS NOT DISTINCT FROM $6`,
		anterior.ID, textoOpcional(hash), temporal, string(anterior.Estado), anterior.VersionSesion, textoOpcional(anterior.PasswordHash))
}

func (r *PostgresRepo) CambiarEstado(ctx context.Context, anterior *domain.Usuario, nuevo domain.Estado, ahora time.Time) (*domain.Usuario, error) {
	return r.actualizarUsuario(ctx, anterior.ID, `UPDATE usuario SET estado=$2::varchar,
  fecha_aprobacion=CASE WHEN $2::varchar='APROBADA' THEN $3 ELSE fecha_aprobacion END,
 aprobado_por=CASE WHEN $2::varchar='APROBADA' THEN $6 ELSE aprobado_por END
  WHERE id=$1 AND estado=$4 AND rol=$5`,
		anterior.ID, string(nuevo), ahora, string(anterior.Estado), string(anterior.Rol), anterior.AprobadoPor)
}

func (r *PostgresRepo) CambiarRol(ctx context.Context, anterior *domain.Usuario, nuevo domain.Rol) (*domain.Usuario, error) {
	return r.actualizarUsuario(ctx, anterior.ID, `UPDATE usuario SET rol=$2,version_sesion=version_sesion+1
  WHERE id=$1 AND estado=$3 AND rol=$4`,
		anterior.ID, string(nuevo), string(anterior.Estado), string(anterior.Rol))
}

func (r *PostgresRepo) VincularGoogle(ctx context.Context, anterior *domain.Usuario, sub string) (*domain.Usuario, error) {
	return r.actualizarUsuario(ctx, anterior.ID, `UPDATE usuario SET google_sub=$2
  WHERE id=$1 AND estado=$3 AND google_sub IS NOT DISTINCT FROM $4`,
		anterior.ID, textoOpcional(sub), string(anterior.Estado), textoOpcional(anterior.GoogleSub))
}

// Listar devuelve usuarios filtrados por estado/rol (nil = sin ese filtro).
func (r *PostgresRepo) Listar(ctx context.Context, filtroEstado *domain.Estado, filtroRol *domain.Rol, pagina paginacion.Pagina) ([]*domain.Usuario, int, error) {
	desde := ` FROM usuario WHERE 1=1`
	args := []any{}

	if filtroEstado != nil {
		args = append(args, string(*filtroEstado))
		desde += fmt.Sprintf(" AND estado = $%d", len(args))
	}
	if filtroRol != nil {
		args = append(args, string(*filtroRol))
		desde += fmt.Sprintf(" AND rol = $%d", len(args))
	}

	// El desempate por id es lo que hace que la paginación sea estable:
	// fecha_registro sola empata entre las cuentas sembradas en el mismo
	// segundo, y ahí una misma persona puede aparecer en dos páginas.
	query := `SELECT ` + columnasUsuario + `, COUNT(*) OVER() AS total` + desde +
		" ORDER BY fecha_registro DESC, id"

	argsPagina := append(append([]any{}, args...), pagina.Limit(), pagina.Offset())
	query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(argsPagina)-1, len(argsPagina))

	rows, err := r.conexion(ctx).Query(ctx, query, argsPagina...)
	if err != nil {
		return nil, 0, fmt.Errorf("listando usuarios: %w", err)
	}
	defer rows.Close()

	var resultado []*domain.Usuario
	total := 0
	for rows.Next() {
		u, err := escanearUsuarioConTotal(rows, &total)
		if err != nil {
			return nil, 0, fmt.Errorf("escaneando fila de la lista: %w", err)
		}
		resultado = append(resultado, u)
	}
	if err := errorDeFilas(rows); err != nil {
		return nil, 0, err
	}

	// Una página más allá del final no deja ninguna fila de la que leer COUNT(*)
	// OVER(), y el total en 0 haría que la pantalla dijera que no hay usuarios
	// teniendo la primera página llena.
	if len(resultado) == 0 && pagina.Offset() > 0 {
		if err := r.conexion(ctx).QueryRow(ctx, "SELECT COUNT(*)"+desde, args...).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("contando usuarios: %w", err)
		}
	}

	return resultado, total, nil
}

// ContarAdminsAprobados bloquea las filas que cuenta (FOR UPDATE).
func (r *PostgresRepo) ContarAdminsAprobados(ctx context.Context) (int, error) {
	var n int
	err := r.conexion(ctx).QueryRow(ctx, `
		SELECT COUNT(*) FROM (
			SELECT 1 FROM usuario WHERE rol = 'ADMIN' AND estado = 'APROBADA' ORDER BY id FOR UPDATE
		) AS admins_bloqueados
	`).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("contando admins aprobados: %w", err)
	}
	return n, nil
}

// Eliminar borra la cuenta y devuelve QUÉ se llevó con ella.
//
// El conteo se hace ANTES del DELETE, en la misma transacción: después ya no
// hay nada que contar. Y en una transacción porque si el borrado falla, el
// conteo que se devolvería no describiría nada que haya pasado.
//
// Existe porque la eliminación dispara diez cascadas y hasta acá no informaba
// ninguna. El Admin la pide para liberar un email (RF-01.9) y se lleva también
// el hilo de soporte con las respuestas que él mismo escribió, y el horario de
// guardia —que desde RF-07.6 decide si el barrido actúa—. Que eso pase está
// bien; que pase sin decirlo, no.
func (r *PostgresRepo) Eliminar(ctx context.Context, id string) (application.ResultadoEliminacion, error) {
	var res application.ResultadoEliminacion

	if r.pool == nil {
		return r.eliminarEn(ctx, r.db, id)
	}

	tx, err := pgtransaccion.Abrir(ctx, r.pool)
	if err != nil {
		return res, fmt.Errorf("iniciando transacción: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	res, err = r.eliminarEn(ctx, tx.Tx, id)
	if err != nil {
		return application.ResultadoEliminacion{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return application.ResultadoEliminacion{}, fmt.Errorf("confirmando la eliminación: %w", err)
	}
	return res, nil
}

func (r *PostgresRepo) eliminarEn(ctx context.Context, db consultor, id string) (application.ResultadoEliminacion, error) {
	var res application.ResultadoEliminacion

	// Sólo lo que se BORRA en cascada y el Admin no espera. Lo que sobrevive
	// perdiendo la referencia —reservas, préstamos, incidencias, el histórico—
	// no se cuenta: no se pierde nada y el número sería ruido.
	err := db.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM sugerencia          WHERE usuario_id = $1),
		       (SELECT count(*) FROM sugerencia_mensaje sm
		          JOIN sugerencia s ON s.id = sm.sugerencia_id WHERE s.usuario_id = $1),
		       (SELECT count(*) FROM horario_admin       WHERE usuario_id = $1),
		       (SELECT count(*) FROM notificacion        WHERE usuario_id = $1),
		       (SELECT count(*) FROM pedido_de_materia   WHERE usuario_id = $1)`,
		id).Scan(&res.HilosDeSoporte, &res.MensajesDeSoporte, &res.BloquesDeGuardia,
		&res.Notificaciones, &res.PedidosDeMateria)
	if err != nil {
		if esIDInvalido(err) {
			return res, application.ErrIDInvalido
		}
		return res, fmt.Errorf("contando lo que se va con la cuenta: %w", err)
	}

	tag, err := db.Exec(ctx, `DELETE FROM usuario WHERE id = $1 AND NOT EXISTS(SELECT 1 FROM baja_usuario WHERE usuario_id=$1 AND completada_en IS NULL)`, id)
	if err != nil {
		if esIDInvalido(err) {
			return application.ResultadoEliminacion{}, application.ErrIDInvalido
		}
		return application.ResultadoEliminacion{}, fmt.Errorf("eliminando usuario: %w", err)
	}
	if tag.RowsAffected() == 0 {
		var pendiente bool
		if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM baja_usuario WHERE usuario_id=$1 AND completada_en IS NULL)`, id).Scan(&pendiente); err != nil {
			return application.ResultadoEliminacion{}, err
		}
		if pendiente {
			return application.ResultadoEliminacion{}, application.ErrBajaPendiente
		}
		return application.ResultadoEliminacion{}, application.ErrUsuarioNoEncontrado
	}
	return res, nil
}

func (r *PostgresRepo) conexion(ctx context.Context) consultor {
	if tx := pgtransaccion.DeContexto(ctx); tx != nil {
		return tx
	}
	return r.db
}
