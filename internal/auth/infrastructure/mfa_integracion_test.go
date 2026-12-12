//go:build integration

package infrastructure

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/agustin-y2k/sgrc/internal/auth/application"
	"github.com/agustin-y2k/sgrc/internal/auth/domain"
	"github.com/agustin-y2k/sgrc/internal/shared/middleware"
	"github.com/agustin-y2k/sgrc/internal/shared/pgtransaccion"
	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const origenMFADeTest = "https://sgrc.test"

type llaveMFADeTest struct {
	privada  *ecdsa.PrivateKey
	id       []byte
	contador uint32
}

func nuevaLlaveMFADeTest(t *testing.T) *llaveMFADeTest {
	t.Helper()
	privada, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 32)
	if _, err := rand.Read(id); err != nil {
		t.Fatal(err)
	}
	return &llaveMFADeTest{privada: privada, id: id}
}

func jsonMFADeTest(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func desafioPublicoMFADeTest(t *testing.T, d application.DesafioMFA) string {
	t.Helper()
	var opciones struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(d.Opciones, &opciones); err != nil {
		t.Fatal(err)
	}
	if opciones.PublicKey.Challenge == "" {
		t.Fatal("falta el desafío público")
	}
	return opciones.PublicKey.Challenge
}

func (k *llaveMFADeTest) registro(t *testing.T, d application.DesafioMFA) json.RawMessage {
	t.Helper()
	pub, err := webauthncbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1,
		-2: k.privada.PublicKey.X.FillBytes(make([]byte, 32)), -3: k.privada.PublicKey.Y.FillBytes(make([]byte, 32))})
	if err != nil {
		t.Fatal(err)
	}
	rp := sha256.Sum256([]byte("sgrc.test"))
	auth := append([]byte(nil), rp[:]...)
	auth = append(auth, 0x45) // presencia, verificación de usuario y datos de atestación.
	auth = append(auth, make([]byte, 4+16)...)
	auth = binary.BigEndian.AppendUint16(auth, uint16(len(k.id)))
	auth = append(auth, k.id...)
	auth = append(auth, pub...)
	atestacion, err := webauthncbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": auth})
	if err != nil {
		t.Fatal(err)
	}
	cliente := jsonMFADeTest(t, map[string]any{"type": "webauthn.create", "challenge": desafioPublicoMFADeTest(t, d), "origin": origenMFADeTest, "crossOrigin": false})
	return jsonMFADeTest(t, map[string]any{"id": base64.RawURLEncoding.EncodeToString(k.id), "rawId": base64.RawURLEncoding.EncodeToString(k.id), "type": "public-key", "clientExtensionResults": map[string]any{},
		"response": map[string]any{"clientDataJSON": base64.RawURLEncoding.EncodeToString(cliente), "attestationObject": base64.RawURLEncoding.EncodeToString(atestacion), "transports": []string{"internal"}}})
}

func (k *llaveMFADeTest) afirmacion(t *testing.T, d application.DesafioMFA, usuarioID, origen string, uv bool) json.RawMessage {
	t.Helper()
	k.contador++
	cliente := jsonMFADeTest(t, map[string]any{"type": "webauthn.get", "challenge": desafioPublicoMFADeTest(t, d), "origin": origen, "crossOrigin": false})
	rp := sha256.Sum256([]byte("sgrc.test"))
	auth := append([]byte(nil), rp[:]...)
	flags := byte(0x01)
	if uv {
		flags |= 0x04
	}
	auth = append(auth, flags)
	auth = binary.BigEndian.AppendUint32(auth, k.contador)
	hCliente := sha256.Sum256(cliente)
	mensaje := append(append([]byte(nil), auth...), hCliente[:]...)
	hMensaje := sha256.Sum256(mensaje)
	firma, err := ecdsa.SignASN1(rand.Reader, k.privada, hMensaje[:])
	if err != nil {
		t.Fatal(err)
	}
	uid := uuid.MustParse(usuarioID)
	return jsonMFADeTest(t, map[string]any{"id": base64.RawURLEncoding.EncodeToString(k.id), "rawId": base64.RawURLEncoding.EncodeToString(k.id), "type": "public-key", "clientExtensionResults": map[string]any{},
		"response": map[string]any{"clientDataJSON": base64.RawURLEncoding.EncodeToString(cliente), "authenticatorData": base64.RawURLEncoding.EncodeToString(auth), "signature": base64.RawURLEncoding.EncodeToString(firma), "userHandle": base64.RawURLEncoding.EncodeToString(uid[:])}})
}

type entornoMFADeTest struct {
	pool     *pgxpool.Pool
	gestor   *GestionMFA
	sesiones *GestionSesiones
	firmador *JWTFirmador
	usuario  *domain.Usuario
	ctx      context.Context
}

func nuevoEntornoMFADeTest(t *testing.T) *entornoMFADeTest {
	t.Helper()
	pool := levantarPostgresDeTest(t)
	u := usuarioDeTest("mfa@example.test", domain.RolAdmin, domain.EstadoAprobada)
	if err := NewPostgresRepo(pool).Crear(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	secret := []byte(strings.Repeat("s", 48))
	sesiones, err := NuevaGestionSesiones(pool, secret, origenMFADeTest)
	if err != nil {
		t.Fatal(err)
	}
	gestor, err := NuevaGestionMFA(pool, sesiones, origenMFADeTest)
	if err != nil {
		t.Fatal(err)
	}
	return &entornoMFADeTest{pool: pool, gestor: gestor, sesiones: sesiones,
		firmador: NewJWTFirmador(secret, 2*time.Hour, 7*24*time.Hour), usuario: u,
		ctx: pgtransaccion.ConActor(context.Background(), u.ID, "127.0.0.1")}
}

func (e *entornoMFADeTest) nuevaSesion(t *testing.T) application.SesionEmitida {
	t.Helper()
	u, err := NewPostgresRepo(e.pool).BuscarPorID(e.ctx, e.usuario.ID)
	if err != nil {
		t.Fatal(err)
	}
	firmado, err := e.firmador.Firmar(u, false)
	if err != nil {
		t.Fatal(err)
	}
	s, err := e.sesiones.Emitir(e.ctx, firmado, "", false)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (e *entornoMFADeTest) ref(t *testing.T, token string) application.ReferenciaSesion {
	t.Helper()
	c, err := e.sesiones.Validar(e.ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	return application.ReferenciaSesion{UsuarioID: c.UserID, SesionID: c.SesionID}
}

func (e *entornoMFADeTest) registrar(t *testing.T, ref application.ReferenciaSesion, llave *llaveMFADeTest) application.ResultadoMFA {
	t.Helper()
	d, err := e.gestor.IniciarRegistro(e.ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.gestor.CompletarRegistro(e.ctx, ref, d.ID, "Llave de prueba", llave.registro(t, d))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (e *entornoMFADeTest) estadoHTTP(t *testing.T, token string) int {
	t.Helper()
	app := fiber.New()
	aut := middleware.Autenticacion{Secret: e.sesiones.secret, ExigirMFA: true, Sesiones: e.sesiones, Vigente: NewVerificadorCuentaVigente(e.pool).Vigente}
	app.Get("/protegido", aut.Requerida(), func(c *fiber.Ctx) error { return c.SendStatus(200) })
	req := httptest.NewRequest("GET", "/protegido", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	return res.StatusCode
}

func TestMFA_RegistroVerificacionYRecuperacionConservanLimiteYRevocanTokens(t *testing.T) {
	e := nuevoEntornoMFADeTest(t)
	primaria := e.nuevaSesion(t)
	ref := e.ref(t, primaria.Token)
	sesionOriginalID := ref.SesionID
	llave := nuevaLlaveMFADeTest(t)
	r := e.registrar(t, ref, llave)
	if len(r.CodigosRecuperacion) != 10 || !r.Sesion.Expira.Equal(primaria.Expira) {
		t.Fatal("registro sin códigos o con ampliación del vencimiento")
	}
	if _, err := e.sesiones.Validar(e.ctx, primaria.Token); !errors.Is(err, middleware.ErrSesionNoVigente) {
		t.Fatalf("la credencial anterior a MFA sigue siendo válida: %v", err)
	}
	ref = e.ref(t, r.Sesion.Token)
	if ref.SesionID != sesionOriginalID {
		t.Fatal("MFA perdió la identidad de la sesión")
	}
	estado, err := e.gestor.Estado(e.ctx, ref)
	if err != nil || !estado.Verificada || !estado.Configurada || len(estado.Credenciales) != 1 {
		t.Fatalf("registro no dejó MFA vigente: %+v %v", estado, err)
	}
	if err := e.gestor.EliminarCredencial(e.ctx, ref, estado.Credenciales[0].ID); !errors.Is(err, application.ErrMFAUltimaCredencial) {
		t.Fatalf("se pudo eliminar la última llave: %v", err)
	}

	// Un login nuevo vuelve a exigir la llave, aun cuando la cuenta ya tenga MFA.
	login := e.nuevaSesion(t)
	refLogin := e.ref(t, login.Token)
	c, err := e.sesiones.Validar(e.ctx, login.Token)
	if err != nil || middleware.MFAValidaEn(c, time.Now()) {
		t.Fatal("un login de primer factor obtuvo MFA")
	}
	d, err := e.gestor.IniciarVerificacion(e.ctx, refLogin)
	if err != nil {
		t.Fatal(err)
	}
	respuesta := llave.afirmacion(t, d, e.usuario.ID, origenMFADeTest, true)
	verificada, err := e.gestor.CompletarVerificacion(e.ctx, refLogin, d.ID, respuesta)
	if err != nil {
		t.Fatal(err)
	}
	if !verificada.Sesion.Expira.Equal(login.Expira) {
		t.Fatal("MFA amplió el límite original")
	}
	if _, err := e.gestor.CompletarVerificacion(e.ctx, refLogin, d.ID, respuesta); !errors.Is(err, application.ErrMFADesafioVencido) {
		t.Fatalf("se reutilizó el desafío: %v", err)
	}
	if _, err := e.sesiones.Validar(e.ctx, login.Token); !errors.Is(err, middleware.ErrSesionNoVigente) {
		t.Fatal("la credencial de primer factor heredó la elevación")
	}

	recuperacion := e.nuevaSesion(t)
	refRecuperacion := e.ref(t, recuperacion.Token)
	restringida, err := e.gestor.Recuperar(e.ctx, refRecuperacion, r.CodigosRecuperacion[0])
	if err != nil {
		t.Fatal(err)
	}
	refRestringida := e.ref(t, restringida.Sesion.Token)
	c, err = e.sesiones.Validar(e.ctx, restringida.Sesion.Token)
	if err != nil || !c.MFARecuperacion || middleware.MFAValidaEn(c, time.Now()) {
		t.Fatal("la recuperación autorizó operaciones privilegiadas")
	}
	if !restringida.Sesion.Expira.Equal(recuperacion.Expira) {
		t.Fatal("recuperar amplió el límite de sesión")
	}
	if _, err := e.sesiones.Validar(e.ctx, verificada.Sesion.Token); !errors.Is(err, middleware.ErrSesionNoVigente) {
		t.Fatal("la recuperación no revocó las otras sesiones")
	}
	// Aunque ya no queden llaves, la contraseña sola no puede iniciar otra.
	primariaAjena := e.nuevaSesion(t)
	refAjena := e.ref(t, primariaAjena.Token)
	if _, err := e.gestor.IniciarRegistro(e.ctx, refAjena); !errors.Is(err, application.ErrMFARecienteNecesaria) {
		t.Fatalf("la ausencia de llaves volvió a habilitar un alta sin recuperación: %v", err)
	}
	if _, err := e.gestor.Recuperar(e.ctx, refAjena, r.CodigosRecuperacion[0]); !errors.Is(err, application.ErrMFAInvalida) {
		t.Fatalf("el código de recuperación pudo usarse dos veces: %v", err)
	}
	reemplazo := e.registrar(t, refRestringida, nuevaLlaveMFADeTest(t))
	estado, err = e.gestor.Estado(e.ctx, e.ref(t, reemplazo.Sesion.Token))
	if err != nil || !estado.Verificada || estado.Recuperacion || len(estado.Credenciales) != 1 || len(reemplazo.CodigosRecuperacion) != 10 {
		t.Fatalf("no se completó la recuperación con llave nueva: %+v %v", estado, err)
	}
	if _, err := e.gestor.Recuperar(e.ctx, e.ref(t, e.nuevaSesion(t).Token), r.CodigosRecuperacion[1]); !errors.Is(err, application.ErrMFAInvalida) {
		t.Fatalf("el reemplazo conservó códigos anteriores: %v", err)
	}
	// Un logout que ya había autenticado la sesión antes de la rotación
	// debe cerrar también la credencial nueva, aunque la anterior ya no exista.
	if err := e.sesiones.RevocarID(e.ctx, refRestringida.UsuarioID, refRestringida.SesionID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.sesiones.Validar(e.ctx, reemplazo.Sesion.Token); !errors.Is(err, middleware.ErrSesionNoVigente) {
		t.Fatal("un logout en curso dejó viva la credencial rotada")
	}
}

func TestMFA_RechazaOrigenUVDesafiosVencidosYDeOtraSesion(t *testing.T) {
	e := nuevoEntornoMFADeTest(t)
	llave := nuevaLlaveMFADeTest(t)
	e.registrar(t, e.ref(t, e.nuevaSesion(t).Token), llave)
	for _, caso := range []struct {
		nombre, origen string
		uv             bool
	}{
		{"origen ajeno", "https://atacante.test", true},
		{"sin verificación del usuario", origenMFADeTest, false},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			ref := e.ref(t, e.nuevaSesion(t).Token)
			d, err := e.gestor.IniciarVerificacion(e.ctx, ref)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.gestor.CompletarVerificacion(e.ctx, ref, d.ID, llave.afirmacion(t, d, e.usuario.ID, caso.origen, caso.uv)); !errors.Is(err, application.ErrMFAInvalida) {
				t.Fatalf("aceptó una afirmación inválida: %v", err)
			}
		})
	}
	ref := e.ref(t, e.nuevaSesion(t).Token)
	d, err := e.gestor.IniciarVerificacion(e.ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	respuesta := llave.afirmacion(t, d, e.usuario.ID, origenMFADeTest, true)
	otra := e.ref(t, e.nuevaSesion(t).Token)
	if _, err := e.gestor.CompletarVerificacion(e.ctx, otra, d.ID, respuesta); !errors.Is(err, application.ErrMFADesafioVencido) {
		t.Fatalf("otra sesión usó el desafío: %v", err)
	}
	if _, err := e.pool.Exec(e.ctx, `UPDATE mfa_desafio SET vence_en=now()-interval '1 second' WHERE id=$1`, d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.gestor.CompletarVerificacion(e.ctx, ref, d.ID, respuesta); !errors.Is(err, application.ErrMFADesafioVencido) {
		t.Fatalf("aceptó un desafío vencido: %v", err)
	}
}

func TestMFA_RegistroRevierteSiFallaLaAuditoria(t *testing.T) {
	e := nuevoEntornoMFADeTest(t)
	primaria := e.nuevaSesion(t)
	ref := e.ref(t, primaria.Token)
	d, err := e.gestor.IniciarRegistro(e.ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	llave := nuevaLlaveMFADeTest(t)
	_, err = e.pool.Exec(e.ctx, `CREATE FUNCTION rechazar_auditoria_mfa_de_test() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.accion LIKE 'MFA_%' THEN RAISE EXCEPTION 'fallo de auditoría simulado'; END IF; RETURN NEW; END $$;
 CREATE TRIGGER rechazar_mfa_de_test BEFORE INSERT ON audit_log FOR EACH ROW EXECUTE FUNCTION rechazar_auditoria_mfa_de_test()`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.gestor.CompletarRegistro(e.ctx, ref, d.ID, "Llave", llave.registro(t, d)); err == nil {
		t.Fatal("confirmó el registro sin auditoría durable")
	}
	var total, codigos int
	var iniciada *time.Time
	if err := e.pool.QueryRow(e.ctx, `SELECT (SELECT count(*) FROM mfa_credencial),(SELECT count(*) FROM mfa_codigo_recuperacion),mfa_iniciada_en FROM usuario WHERE id=$1`, e.usuario.ID).Scan(&total, &codigos, &iniciada); err != nil {
		t.Fatal(err)
	}
	if total != 0 || codigos != 0 || iniciada != nil {
		t.Fatal("el fallo de auditoría dejó un registro parcial")
	}
	c, err := e.sesiones.Validar(e.ctx, primaria.Token)
	if err != nil || middleware.MFAValidaEn(c, time.Now()) {
		t.Fatal("el rollback no conservó la sesión de primer factor")
	}
}

func TestMFA_RechazaFirmaRPHandleYUsuarioAjenos(t *testing.T) {
	e := nuevoEntornoMFADeTest(t)
	llave := nuevaLlaveMFADeTest(t)
	e.registrar(t, e.ref(t, e.nuevaSesion(t).Token), llave)
	for _, campo := range []string{"signature", "authenticatorData", "userHandle"} {
		t.Run(campo, func(t *testing.T) {
			ref := e.ref(t, e.nuevaSesion(t).Token)
			d, err := e.gestor.IniciarVerificacion(e.ctx, ref)
			if err != nil {
				t.Fatal(err)
			}
			var respuesta map[string]any
			if err := json.Unmarshal(llave.afirmacion(t, d, e.usuario.ID, origenMFADeTest, true), &respuesta); err != nil {
				t.Fatal(err)
			}
			campos := respuesta["response"].(map[string]any)
			bytes, err := base64.RawURLEncoding.DecodeString(campos[campo].(string))
			if err != nil {
				t.Fatal(err)
			}
			bytes[0] ^= 0xff
			campos[campo] = base64.RawURLEncoding.EncodeToString(bytes)
			if _, err := e.gestor.CompletarVerificacion(e.ctx, ref, d.ID, jsonMFADeTest(t, respuesta)); !errors.Is(err, application.ErrMFAInvalida) {
				t.Fatalf("aceptó %s adulterado: %v", campo, err)
			}
			if _, err := e.gestor.CompletarVerificacion(e.ctx, ref, d.ID, llave.afirmacion(t, d, e.usuario.ID, origenMFADeTest, true)); !errors.Is(err, application.ErrMFADesafioVencido) {
				t.Fatal("un intento inválido no consumió el desafío")
			}
		})
	}
	ref := e.ref(t, e.nuevaSesion(t).Token)
	d, err := e.gestor.IniciarVerificacion(e.ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	otro := usuarioDeTest("otra-mfa@example.test", domain.RolAuditor, domain.EstadoAprobada)
	if err := NewPostgresRepo(e.pool).Crear(e.ctx, otro); err != nil {
		t.Fatal(err)
	}
	refAjena := application.ReferenciaSesion{UsuarioID: otro.ID, SesionID: ref.SesionID}
	if _, err := e.gestor.CompletarVerificacion(e.ctx, refAjena, d.ID, llave.afirmacion(t, d, e.usuario.ID, origenMFADeTest, true)); !errors.Is(err, application.ErrMFADesafioVencido) {
		t.Fatal("otro usuario pudo utilizar el desafío")
	}
}

func TestMFA_RenovarCodigosNoRenuevaPruebaYPasswordNoRestableceFactores(t *testing.T) {
	e := nuevoEntornoMFADeTest(t)
	r := e.registrar(t, e.ref(t, e.nuevaSesion(t).Token), nuevaLlaveMFADeTest(t))
	ref := e.ref(t, r.Sesion.Token)
	antes, err := e.sesiones.Validar(e.ctx, r.Sesion.Token)
	if err != nil {
		t.Fatal(err)
	}
	otra := e.nuevaSesion(t)
	codigos, err := e.gestor.RenovarCodigos(e.ctx, ref)
	if err != nil || len(codigos) != 10 {
		t.Fatalf("no renovó los códigos: %v", err)
	}
	despues, err := e.sesiones.Validar(e.ctx, r.Sesion.Token)
	if err != nil || !antes.MFAVerificadaEn.Equal(*despues.MFAVerificadaEn) {
		t.Fatal("renovar códigos amplió la prueba")
	}
	if _, err := e.sesiones.Validar(e.ctx, otra.Token); !errors.Is(err, middleware.ErrSesionNoVigente) {
		t.Fatal("no revocó la otra sesión")
	}
	if _, err := e.gestor.Recuperar(e.ctx, e.ref(t, e.nuevaSesion(t).Token), r.CodigosRecuperacion[1]); !errors.Is(err, application.ErrMFAInvalida) {
		t.Fatal("persistió un código anterior")
	}
	repo := NewPostgresRepo(e.pool)
	u, err := repo.BuscarPorID(e.ctx, e.usuario.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ActualizarPassword(e.ctx, u, "hash-de-prueba-reemplazado", false); err != nil {
		t.Fatal(err)
	}
	if estado := e.estadoHTTP(t, r.Sesion.Token); estado != 401 {
		t.Fatalf("el cambio de contraseña conservó una sesión: HTTP %d", estado)
	}
	primaria := e.nuevaSesion(t)
	estado, err := e.gestor.Estado(e.ctx, e.ref(t, primaria.Token))
	if err != nil || !estado.Configurada || estado.Verificada || len(estado.Credenciales) != 1 {
		t.Fatal("cambiar contraseña restableció o validó MFA")
	}
	if _, err := e.gestor.IniciarRegistro(e.ctx, e.ref(t, primaria.Token)); !errors.Is(err, application.ErrMFARecienteNecesaria) {
		t.Fatal("la contraseña reemplazada permitió inscribir otra llave")
	}
}

func TestMFA_CambioDePerfilRevocaSesionesSinEliminarLlaves(t *testing.T) {
	e := nuevoEntornoMFADeTest(t)
	r := e.registrar(t, e.ref(t, e.nuevaSesion(t).Token), nuevaLlaveMFADeTest(t))
	repo := NewPostgresRepo(e.pool)
	u, err := repo.BuscarPorID(e.ctx, e.usuario.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CambiarRol(e.ctx, u, domain.RolOperador); err != nil {
		t.Fatal(err)
	}
	if estado := e.estadoHTTP(t, r.Sesion.Token); estado != 401 {
		t.Fatalf("el cambio de perfil no revocó la sesión: HTTP %d", estado)
	}
	primaria := e.nuevaSesion(t)
	estado, err := e.gestor.Estado(e.ctx, e.ref(t, primaria.Token))
	if err != nil || !estado.Requerida || !estado.Configurada || estado.Verificada || len(estado.Credenciales) != 1 {
		t.Fatal("cambiar de perfil perdió la inscripción o heredó MFA")
	}
}
