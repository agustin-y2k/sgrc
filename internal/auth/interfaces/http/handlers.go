package http

import (
	"log"

	"github.com/gofiber/fiber/v2"

	"github.com/agustin-y2k/sgrc/internal/auth/application"
	"github.com/agustin-y2k/sgrc/internal/auth/domain"
	"github.com/agustin-y2k/sgrc/internal/shared/audit"
	"github.com/agustin-y2k/sgrc/internal/shared/autorizacion"
	"github.com/agustin-y2k/sgrc/internal/shared/middleware"
	"github.com/agustin-y2k/sgrc/internal/shared/paginacion"
)

// Handler agrupa todos los endpoints de auth — un solo Service inyectado,
// cero acceso directo a Postgres ni a argon2/JWT desde acá (eso ya está
// resuelto en application/ e infrastructure/).
type Handler struct {
	mfa          application.GestorMFA
	sesiones     application.GestorSesiones
	cookieSesion string
	cookieSegura bool
	svc          *application.Service
	auditor      audit.Auditor
	// googleClientID solo se usa para publicarlo en GET /api/auth/config, que es
	// de donde el frontend lo lee para dibujar el botón de Google.
	googleClientID string
	// remitenteDeCorreo se publica en el mismo lugar y por la misma razón: las
	// pantallas donde alguien espera un correo tienen que poder decir de qué
	// dirección va a llegar.
	remitenteDeCorreo string
}

func NewHandler(svc *application.Service, auditor audit.Auditor, googleClientID, remitenteDeCorreo string) *Handler {
	return &Handler{svc: svc, auditor: auditor, googleClientID: googleClientID,
		remitenteDeCorreo: remitenteDeCorreo}
}

// auditar registra una entrada de auditoría sin abortar la respuesta HTTP si
// falla — un fallo de accountability no debe deshacer una acción de negocio
// que ya se ejecutó con éxito (ver docs/09-seguridad-rbac.md §5).
func (h *Handler) auditar(c *fiber.Ctx, actorID, accion, entidad string, entidadID *string, detalle map[string]any) {
	if err := h.auditor.Registrar(c.UserContext(), audit.Entrada{
		UsuarioID: actorID,
		Accion:    accion,
		Entidad:   entidad,
		EntidadID: entidadID,
		Detalle:   detalle,
		IPOrigen:  middleware.IPCliente(c),
	}); err != nil {
		log.Printf("auditoría: no se pudo registrar %s sobre %s: %v", accion, entidad, err)
	}
}

// claimsDelContexto es el único punto donde un handler protegido lee el
// usuario autenticado — si JWTAuth no corrió antes (error de wiring en
// routes.go), esto responde 401 en vez de panickear con un nil pointer.
func claimsDelContexto(c *fiber.Ctx) (*middleware.Claims, error) {
	claims := middleware.ClaimsFromCtx(c)
	if claims == nil {
		return nil, fiber.NewError(fiber.StatusUnauthorized, "no autenticado")
	}
	return claims, nil
}

// POST /api/auth/registro
func (h *Handler) Registrar(c *fiber.Ctx) error {
	var req registroRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}

	_, err := h.svc.Registrar(c.UserContext(), req.Nombre, req.Apellido, req.Email, req.Password,
		application.SolicitudDeAsignacion{Curso: req.CursoSolicitado, Materia: req.MateriaSolicitada,
			Rol: req.RolSolicitado, Cargo: req.CargoSolicitado})
	if err != nil {
		return mapearError(err)
	}
	return c.SendStatus(fiber.StatusCreated)
}

// POST /api/auth/login
func (h *Handler) Login(c *fiber.Ctx) error {
	var req loginRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}

	res, err := h.svc.Login(c.UserContext(), req.Email, req.Password, req.Recordarme)
	if err != nil {
		return mapearError(err)
	}

	token, err := h.publicarSesion(c, res.Token, false)
	if err != nil {
		return err
	}
	return c.JSON(loginResponse{Token: token, DebeCambiarPassword: res.DebeCambiarPassword})
}

// GET /api/auth/config — pública, sin autenticar.
func (h *Handler) Config(c *fiber.Ctx) error {
	return c.JSON(configPublicaResponse{
		GoogleClientID:       h.googleClientID,
		RemitenteDeCorreo:    h.remitenteDeCorreo,
		RecuperacionPorEmail: h.svc.RecuperacionPorEmailDisponible(),
	})
}

// POST /api/auth/password/olvide — paso 1 de la recuperación.
func (h *Handler) OlvidePassword(c *fiber.Ctx) error {
	var req olvidePasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}

	if err := h.svc.SolicitarRecuperacionDePassword(c.UserContext(), req.Email); err != nil {
		return mapearError(err)
	}

	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
		"mensaje": "Si ese email corresponde a una cuenta habilitada, te va a llegar un código en unos minutos. " +
			"Revisá también la carpeta de spam.",
	})
}

// POST /api/auth/password/restablecer — paso 2 de la recuperación.
func (h *Handler) RestablecerPassword(c *fiber.Ctx) error {
	var req restablecerPasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}

	usuarioID, err := h.svc.RestablecerPasswordConCodigo(c.UserContext(), req.Email, req.Codigo, req.PasswordNueva)
	if err != nil {
		return mapearError(err)
	}

	// El actor es la propia cuenta: acá no hay ningún Admin ni ningún token, la
	// persona probó ser el dueño con el código que le llegó al mail.
	h.auditar(c, usuarioID, audit.PasswordRecuperadaPorEmail, "usuario", &usuarioID, nil)

	// Sin token: el cambio de contraseña no inicia sesión.
	return c.SendStatus(fiber.StatusNoContent)
}

// POST /api/auth/google — ingreso con una cuenta de Google ya registrada.
func (h *Handler) LoginConGoogle(c *fiber.Ctx) error {
	var req googleLoginRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}

	res, err := h.svc.LoginConGoogle(c.UserContext(), req.Credential, req.Recordarme)
	if err != nil {
		return mapearError(err)
	}

	token, err := h.publicarSesion(c, res.Token, false)
	if err != nil {
		return err
	}
	return c.JSON(loginResponse{Token: token, DebeCambiarPassword: res.DebeCambiarPassword})
}

// POST /api/auth/google/registro — autorregistro con cuenta de Google.
func (h *Handler) RegistrarConGoogle(c *fiber.Ctx) error {
	var req googleRegistroRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}

	_, err := h.svc.RegistrarConGoogle(c.UserContext(), req.Credential, req.Nombre, req.Apellido,
		application.SolicitudDeAsignacion{Curso: req.CursoSolicitado, Materia: req.MateriaSolicitada,
			Rol: req.RolSolicitado, Cargo: req.CargoSolicitado})
	if err != nil {
		return mapearError(err)
	}
	return c.SendStatus(fiber.StatusCreated)
}

// GET /api/mi-perfil
func (h *Handler) Me(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	u, err := h.svc.ObtenerPerfil(c.UserContext(), claims.UserID)
	if err != nil {
		return mapearError(err)
	}
	respuesta := toUsuarioResponse(u)
	if h.mfa != nil {
		estado, err := h.mfa.Estado(c.UserContext(), application.ReferenciaSesion{UsuarioID: claims.UserID, SesionID: claims.SesionID})
		if err != nil {
			return mapearErrorMFA(c, err)
		}
		respuesta.MFA = &estado
	}
	return c.JSON(respuesta)
}

// PATCH /api/mi-perfil — cambiar el propio nombre y apellido.
func (h *Handler) ActualizarMisDatos(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	var req actualizarMisDatosRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}

	// claims.Recordarme y no un campo del request: la duración de la sesión se
	// eligió al entrar, y una pantalla de perfil no es lugar para cambiarla.
	u, token, err := h.svc.ActualizarMisDatos(c.UserContext(), claims.UserID, req.Nombre, req.Apellido, claims.Recordarme, claims.VersionSesion)
	if err != nil {
		return mapearError(err)
	}

	// Se audita aunque el actor sea el dueño de la cuenta: el nombre es con lo
	// que el resto de la escuela lo identifica en las reservas y en las
	// entregas, así que quién lo cambió y cuándo tiene que quedar registrado.
	h.auditar(c, u.ID, audit.NombreCambiado, "usuario", &u.ID, map[string]any{
		"nombre":   u.Nombre,
		"apellido": u.Apellido,
	})

	if h.sesiones != nil {
		// Editar el nombre no prolonga la sesión ni necesita otra credencial.
		token = middleware.TokenSesion(c, h.cookieSesion)
		if h.esNavegador(c) {
			token = h.sesiones.TokenCSRF(token)
		}
	}
	return c.JSON(actualizarMisDatosResponse{Usuario: toUsuarioResponse(u), Token: token})
}

// POST /api/auth/cambiar-password
func (h *Handler) CambiarPassword(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	var req cambiarPasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}

	token, err := h.svc.CambiarPassword(c.UserContext(), claims.UserID, req.PasswordActual, req.PasswordNueva, claims.Recordarme)
	if err != nil {
		return mapearError(err)
	}
	// El token viejo sigue diciendo debeCambiarPassword=true, así que el cliente
	// tiene que reemplazarlo por este o quedaría bloqueado por su propio cambio
	// exitoso (RF-01.6).
	token, err = h.publicarSesion(c, token, true)
	if err != nil {
		return err
	}
	return c.JSON(cambiarPasswordResponse{Token: token})
}

// GET /api/auth/usuarios (Admin)
func (h *Handler) ListarUsuarios(c *fiber.Ctx) error {
	var filtroEstado *domain.Estado
	if v := c.Query("estado"); v != "" {
		e, err := domain.ParseEstado(v)
		if err != nil {
			return mapearError(err)
		}
		filtroEstado = &e
	}

	var filtroRol *domain.Rol
	if v := c.Query("rol"); v != "" {
		r, err := domain.ParseRol(v)
		if err != nil {
			return mapearError(err)
		}
		filtroRol = &r
	}

	pagina, err := paginacion.Parsear(c.Query("page"), c.Query("pageSize"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	usuarios, total, err := h.svc.Listar(c.UserContext(), filtroEstado, filtroRol, pagina)
	if err != nil {
		return mapearError(err)
	}

	data := make([]usuarioResponse, len(usuarios))
	for i, u := range usuarios {
		data[i] = toUsuarioResponse(u)
	}

	return c.JSON(listarUsuariosResponse{Data: data, Meta: pagina.Meta(total)})
}

// PATCH /api/auth/usuarios/{id}/estado (Admin)
func (h *Handler) CambiarEstado(c *fiber.Ctx) error {
	id := c.Params("id")
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	var req cambiarEstadoRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}

	var accion string
	switch req.Estado {
	case string(domain.EstadoAprobada):
		if !autorizacion.Permite(claims.Rol, autorizacion.UsuariosAprobar) {
			return fiber.ErrForbidden
		}
		err = h.svc.Aprobar(c.UserContext(), id, claims.UserID)
		accion = audit.CuentaAprobada
	case string(domain.EstadoRechazada):
		if !autorizacion.Permite(claims.Rol, autorizacion.UsuariosDeshabilitar) {
			return fiber.ErrForbidden
		}
		err = h.svc.Rechazar(c.UserContext(), id)
		accion = audit.CuentaRechazada
	case string(domain.EstadoBaja):
		if !autorizacion.Permite(claims.Rol, autorizacion.UsuariosDeshabilitar) {
			return fiber.ErrForbidden
		}
		err = h.svc.DarDeBaja(c.UserContext(), id)
		accion = audit.CuentaBaja
	default:
		return fiber.NewError(fiber.StatusBadRequest, "estado debe ser APROBADA, RECHAZADA o BAJA")
	}
	if err != nil {
		return mapearError(err)
	}
	h.auditar(c, claims.UserID, accion, "usuario", &id, nil)
	return c.SendStatus(fiber.StatusOK)
}

// POST /api/auth/usuarios/{id}/reset-password (Admin)
func (h *Handler) ResetearPassword(c *fiber.Ctx) error {
	id := c.Params("id")
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	temporal, err := h.svc.ResetearPassword(c.UserContext(), id)
	if err != nil {
		return mapearError(err)
	}
	h.auditar(c, claims.UserID, audit.PasswordReseteada, "usuario", &id, nil)
	return c.JSON(resetPasswordResponse{PasswordTemporal: temporal})
}

// POST /api/auth/usuarios/{id}/promover-a-admin (Admin) Son dos rutas que
// dicen lo que hacen —esta y degradar-a-docente— y no un PATCH /rol genérico:
// cada una tiene sus propias condiciones y su propia entrada de auditoría, y
// ninguna es "escribir un campo".
func (h *Handler) PromoverAAdmin(c *fiber.Ctx) error {
	id := c.Params("id")
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	if err := h.svc.PromoverAAdmin(c.UserContext(), id); err != nil {
		return mapearError(err)
	}
	// Dar permisos de Admin es de lo más sensible que puede pasar en el
	// sistema: queda registrado quién lo hizo y a quién.
	h.auditar(c, claims.UserID, audit.RolPromovidoAAdmin, "usuario", &id, nil)
	return c.SendStatus(fiber.StatusOK)
}

// POST /api/auth/usuarios/{id}/degradar-a-docente (Admin) El ID del
// solicitante va al servicio porque nadie puede degradarse a sí mismo (ver
// Service.DegradarADocente): es la única regla de esta operación que depende
// de quién la pide y no del estado de la cuenta afectada.
func (h *Handler) DegradarADocente(c *fiber.Ctx) error {
	id := c.Params("id")
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	if err := h.svc.DegradarADocente(c.UserContext(), id, claims.UserID); err != nil {
		return mapearError(err)
	}
	// Igual que promover: quitar permisos también cambia quién puede hacer
	// qué, así que queda registrado quién lo hizo y sobre quién.
	h.auditar(c, claims.UserID, audit.RolDegradadoADocente, "usuario", &id, nil)
	return c.SendStatus(fiber.StatusOK)
}

// DELETE /api/auth/usuarios/{id} (Admin) — hard delete, solo desde BAJA o RECHAZADA
func (h *Handler) EliminarDefinitivamente(c *fiber.Ctx) error {
	id := c.Params("id")
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	res, err := h.svc.EliminarDefinitivamente(c.UserContext(), id)
	if err != nil {
		return mapearError(err)
	}
	// El detalle va a la auditoría además de a la respuesta: la respuesta la lee
	// quien apretó el botón, y el registro contesta la pregunta que aparece
	// después —«¿por qué este docente no aparece en el horario de guardia?»—
	// cuando ya no hay nada que consultar porque las filas no están.
	h.auditar(c, claims.UserID, audit.CuentaEliminadaDefinitiva, "usuario", &id, detalleDeEliminacion(res))
	return c.JSON(toEliminacionResponse(res))
}

// POST /api/auth/admins (Admin) — crea otro Admin, auto-aprobado
func (h *Handler) CrearAdmin(c *fiber.Ctx) error {
	claims, err := claimsDelContexto(c)
	if err != nil {
		return err
	}

	var req crearAdminRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "cuerpo de la petición inválido")
	}

	nuevoAdmin, err := h.svc.CrearAdmin(c.UserContext(), claims.UserID, req.Nombre, req.Apellido, req.Email, req.Password)
	if err != nil {
		return mapearError(err)
	}
	h.auditar(c, claims.UserID, audit.AdminCreado, "usuario", &nuevoAdmin.ID, nil)
	return c.SendStatus(fiber.StatusCreated)
}

// GET /api/auth/usuarios/{id} (Admin) — la ficha de una persona.
//
// Existe por lo mismo que los demás GET individuales: la API dejaba ELIMINAR
// una cuenta que no se podía pedir. El permiso es el del listado, Admin; la
// ficha propia se pide por /api/mi-perfil, que no necesita serlo.
func (h *Handler) ObtenerUsuario(c *fiber.Ctx) error {
	u, err := h.svc.ObtenerUsuario(c.UserContext(), c.Params("id"))
	if err != nil {
		return mapearError(err)
	}
	return c.JSON(toUsuarioResponse(u))
}
