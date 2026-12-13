// Punto de entrada del monolito.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	// tzdata embebe la base de zonas horarias en el binario.
	_ "time/tzdata"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	academicapp "github.com/agustin-y2k/sgrc/internal/academic/application"
	academicinfra "github.com/agustin-y2k/sgrc/internal/academic/infrastructure"
	academichttp "github.com/agustin-y2k/sgrc/internal/academic/interfaces/http"
	auditoriaapp "github.com/agustin-y2k/sgrc/internal/auditoria/application"
	auditoriainfra "github.com/agustin-y2k/sgrc/internal/auditoria/infrastructure"
	auditoriahttp "github.com/agustin-y2k/sgrc/internal/auditoria/interfaces/http"
	authapp "github.com/agustin-y2k/sgrc/internal/auth/application"
	authinfra "github.com/agustin-y2k/sgrc/internal/auth/infrastructure"
	authhttp "github.com/agustin-y2k/sgrc/internal/auth/interfaces/http"
	availabilityapp "github.com/agustin-y2k/sgrc/internal/availability/application"
	availabilityinfra "github.com/agustin-y2k/sgrc/internal/availability/infrastructure"
	availabilityhttp "github.com/agustin-y2k/sgrc/internal/availability/interfaces/http"
	configuracionapp "github.com/agustin-y2k/sgrc/internal/configuracion/application"
	configuraciondomain "github.com/agustin-y2k/sgrc/internal/configuracion/domain"
	configuracioninfra "github.com/agustin-y2k/sgrc/internal/configuracion/infrastructure"
	configuracionhttp "github.com/agustin-y2k/sgrc/internal/configuracion/interfaces/http"
	evidenciainfra "github.com/agustin-y2k/sgrc/internal/evidencia/infrastructure"
	inventoryapp "github.com/agustin-y2k/sgrc/internal/inventory/application"
	inventoryinfra "github.com/agustin-y2k/sgrc/internal/inventory/infrastructure"
	inventoryhttp "github.com/agustin-y2k/sgrc/internal/inventory/interfaces/http"
	notificationapp "github.com/agustin-y2k/sgrc/internal/notification/application"
	notificationinfra "github.com/agustin-y2k/sgrc/internal/notification/infrastructure"
	notificationhttp "github.com/agustin-y2k/sgrc/internal/notification/interfaces/http"
	reportingapp "github.com/agustin-y2k/sgrc/internal/reporting/application"
	reportinginfra "github.com/agustin-y2k/sgrc/internal/reporting/infrastructure"
	reportinghttp "github.com/agustin-y2k/sgrc/internal/reporting/interfaces/http"
	reservationapp "github.com/agustin-y2k/sgrc/internal/reservation/application"
	reservationinfra "github.com/agustin-y2k/sgrc/internal/reservation/infrastructure"
	reservationhttp "github.com/agustin-y2k/sgrc/internal/reservation/interfaces/http"
	"github.com/agustin-y2k/sgrc/internal/shared/audit"
	"github.com/agustin-y2k/sgrc/internal/shared/email"
	"github.com/agustin-y2k/sgrc/internal/shared/eventbus"
	"github.com/agustin-y2k/sgrc/internal/shared/metricas"
	"github.com/agustin-y2k/sgrc/internal/shared/middleware"
	"github.com/agustin-y2k/sgrc/internal/shared/monitoreo"
	"github.com/agustin-y2k/sgrc/internal/shared/pgtransaccion"
	"github.com/agustin-y2k/sgrc/internal/shared/secretos"
	"github.com/agustin-y2k/sgrc/internal/shared/security"
	"github.com/agustin-y2k/sgrc/internal/shared/trazabilidad"
	sugerenciasapp "github.com/agustin-y2k/sgrc/internal/sugerencias/application"
	sugerenciasinfra "github.com/agustin-y2k/sgrc/internal/sugerencias/infrastructure"
	sugerenciashttp "github.com/agustin-y2k/sgrc/internal/sugerencias/interfaces/http"
)

// zonaHorariaDeLaEscuela resuelve la zona en la que el sistema interpreta
// "ahora".
func proxiesConfiables() []string {
	crudo := os.Getenv("TRUSTED_PROXIES")
	if strings.TrimSpace(crudo) == "" {
		log.Print("TRUSTED_PROXIES vacío: se ignora CF-Connecting-IP y se usa la IP del socket " +
			"(el rate limiting por IP y audit_log.ip_origen van a ver el proxy, no al cliente)")
		return nil
	}
	var redes []string
	for _, p := range strings.Split(crudo, ",") {
		if p = strings.TrimSpace(p); p != "" {
			redes = append(redes, p)
		}
	}
	return redes
}

// minLongitudJWTSecret es el piso para HS256. RFC 8725 §3.5 pide que la clave
// sea al menos tan larga como la salida del hash (32 bytes para SHA-256); por
// debajo de eso el secreto es atacable por fuerza bruta offline con cualquier
// token que el servidor haya emitido.
const minLongitudJWTSecret = 32

// configDeFiber está aparte de main para poder testearla: los tres timeouts se
// agregaron a raíz de una auditoría y sin un test que los mire, quitarlos no
// rompe nada visible.
func configDeFiber() fiber.Config {
	return fiber.Config{
		AppName:                 "sgrc-app",
		ProxyHeader:             "CF-Connecting-IP",
		EnableTrustedProxyCheck: true,
		TrustedProxies:          proxiesConfiables(),
		ReadTimeout:             timeoutDeLectura,
		WriteTimeout:            timeoutDeEscritura,
		IdleTimeout:             timeoutDeInactividad,
	}
}

// origenDelFrontend valida FRONTEND_ORIGIN antes de dárselo al middleware de
// CORS. Fiber valida lo mismo, pero con un panic: con el valor vacío lo
// reemplaza por "*", ve que AllowCredentials está en true, y tira "[CORS]
// Insecure setup" con un stack trace de Go; con un origen sin esquema tira
// "[CORS] Invalid origin format".
func origenDelFrontend() string {
	origen := strings.TrimSpace(os.Getenv("FRONTEND_ORIGIN"))
	if origen == "" {
		log.Fatal("FRONTEND_ORIGIN está vacío. Es el dominio público desde el que se sirve la SPA " +
			"(ej. https://sgrc.example.org) y el CORS del backend lo necesita para no " +
			"quedar abierto a cualquier origen. Ponelo en el .env (ver .env.example).")
	}
	if !strings.HasPrefix(origen, "http://") && !strings.HasPrefix(origen, "https://") {
		log.Fatalf("FRONTEND_ORIGIN (%q) tiene que incluir el esquema: https://%s", origen, origen)
	}
	// Fiber compara el header Origin del navegador contra este valor tal cual, y
	// el navegador nunca manda la barra final.
	if strings.HasSuffix(origen, "/") {
		log.Fatalf("FRONTEND_ORIGIN (%q) no lleva barra al final: el navegador manda el Origin sin ella "+
			"y ningún request pasaría el chequeo. Usá %q.", origen, strings.TrimRight(origen, "/"))
	}
	return origen
}

// remitenteDeCorreo es la dirección desde la que salen los avisos, para
// publicarla en la configuración pública (GET /api/auth/config).
func remitenteDeCorreo() string {
	if strings.TrimSpace(os.Getenv("SMTP_HOST")) == "" {
		return ""
	}
	if desde := strings.TrimSpace(os.Getenv("SMTP_FROM")); desde != "" {
		return desde
	}
	return strings.TrimSpace(os.Getenv("SMTP_USER"))
}

// timeoutHealth acota el ping a Postgres.
const timeoutHealth = 2 * time.Second

// handlerHealth responde si el proceso puede hacer su trabajo, no solo si
// está vivo.
func handlerHealth(pool *pgxpool.Pool, ahora func() time.Time) fiber.Handler {
	return func(c *fiber.Ctx) error {
		ctx, cancelar := context.WithTimeout(c.UserContext(), timeoutHealth)
		defer cancelar()

		if err := pool.Ping(ctx); err != nil {
			log.Printf("health: postgres no responde: %v", err)
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"status": "degradado",
				"error":  "la base de datos no responde",
				"time":   ahora(),
			})
		}
		return c.JSON(fiber.Map{"status": "ok", "time": ahora()})
	}
}

// tiempoDeApagado es lo que se le da a los requests en vuelo para terminar
// antes de cerrar.
const tiempoDeApagado = 15 * time.Second

// Los tres timeouts del servidor. Fiber, sin estos, usa los de fasthttp, que
// son "sin límite": una conexión que manda un byte cada tanto se queda
// abierta para siempre.
//
// En esta topología eso no lo puede hacer nadie de afuera: la cadena es
// cloudflared → nginx → sgrc-app, así que el binario solo habla con nginx y es
// nginx quien termina las conexiones de internet. Están igual, por dos razones.
// Una es que "el borde nos cubre" es una propiedad de la topología, no del
// programa, y el programa se despliega también sin ese borde —el overlay de
// desarrollo publica el 8080 al host—. La otra es que un límite explícito es
// una decisión escrita, y su ausencia no se distingue de un olvido.
//
// Los valores son holgados a propósito: lo más grande que entra es una foto de
// perfil de 200 KB o el JSON de una importación de estructura, y lo más grande
// que sale es una página de un listado. Nada de eso se acerca a 30 segundos, ni
// con una conexión mala. Un timeout que corta algo legítimo es peor que no
// tener ninguno.
const (
	timeoutDeLectura   = 30 * time.Second
	timeoutDeEscritura = 30 * time.Second
	// La inactividad entre pedidos de una misma conexión. Hoy casi no aplica,
	// porque nginx no reusa las conexiones hacia arriba —manda Connection:
	// close— pero es el límite que evita que queden conexiones colgadas si eso
	// cambia.
	timeoutDeInactividad = 75 * time.Second
)

func zonaHorariaDeLaEscuela() *time.Location {
	nombre := os.Getenv("APP_TIMEZONE")
	if nombre == "" {
		nombre = "America/Argentina/Buenos_Aires"
	}
	loc, err := time.LoadLocation(nombre)
	if err != nil {
		log.Fatalf("APP_TIMEZONE inválida (%q): %v", nombre, err)
	}
	return loc
}

// horaAvisoLicenciasPorDefecto son las 7 de la mañana: el aviso está en la
// casilla antes de que alguien llegue a la escuela, y no en mitad de la
// noche.
const horaAvisoLicenciasPorDefecto = 7

// horaAvisoLicencias es la hora (0-23, hora de la escuela) a partir de la
// cual el job de licencias puede mandar el aviso del día.
func horaAvisoLicencias() int {
	crudo := strings.TrimSpace(os.Getenv("LICENCIAS_HORA_AVISO"))
	if crudo == "" {
		return horaAvisoLicenciasPorDefecto
	}
	hora, err := strconv.Atoi(crudo)
	if err != nil || hora < 0 || hora > 23 {
		log.Fatalf("LICENCIAS_HORA_AVISO (%q) tiene que ser un número entero de 0 a 23 "+
			"(la hora, en la zona de la escuela, a partir de la cual sale el aviso de licencias por vencer)", crudo)
	}
	return hora
}

// intervaloDeLicenciasPorDefecto: una hora. El job es barato —una consulta
// acotada por índice— y correrlo seguido no cuesta nada; lo que decide cuándo
// sale el aviso no es este intervalo sino LICENCIAS_HORA_AVISO.
const intervaloDeLicenciasPorDefecto = time.Hour

// intervaloDeLicencias es cada cuánto se revisa si hay licencias por vencer.
//
// Es configurable por una razón práctica: con una hora fija, ver el aviso
// aparecer —al probar el sistema, al preparar una capacitación— obliga a
// esperar hasta una hora sin nada que mirar. Bajarlo a un minuto en el .env
// local muestra el ciclo entero en el momento. En producción no hay motivo
// para tocarlo.
func intervaloDeLicencias() time.Duration {
	crudo := strings.TrimSpace(os.Getenv("LICENCIAS_INTERVALO_MINUTOS"))
	if crudo == "" {
		return intervaloDeLicenciasPorDefecto
	}
	minutos, err := strconv.Atoi(crudo)
	if err != nil || minutos < 1 || minutos > 1440 {
		log.Fatalf("LICENCIAS_INTERVALO_MINUTOS (%q) tiene que ser un número entero de 1 a 1440 "+
			"(cada cuántos minutos se revisa si hay licencias por vencer)", crudo)
	}
	return time.Duration(minutos) * time.Minute
}

// sufijoMostrador agrega al log del barrido la razón por la que pudo no haber
// hecho nada. Un barrido callado porque no había nadie operando y uno callado
// porque se rompió se ven idénticos en el log, y esa es justo la diferencia
// que alguien va a querer saber a las nueve de la mañana.
func sufijoMostrador(sinAtender bool) string {
	if !sinAtender {
		return ""
	}
	return " (el mostrador no estaba atendido: no se liberó ni se avisó nada)"
}

// configDeVigilancia lee los valores iniciales del barrido de reservas y entregas
// (RF-08.10, RF-08.13).
func configDeVigilancia() reservationapp.ConfigDeVigilancia {
	cfg := reservationapp.ConfigDeVigilanciaPorDefecto()

	if v := minutosDeEntorno("RETIRO_GRACIA_MINUTOS"); v > 0 {
		cfg.GraciaDeRetiro = v
	}

	// RETIRO_AVISO_MINUTOS y DEVOLUCION_DEMORA_MINUTOS ya no se leen: el aviso
	// de no retiro y el reclamo de devolución dejaron de existir en la 1.18.0.
	// RETIRO_PARCIAL_GRACIA_MINUTOS tampoco: lo que el docente no se llevó lo
	// libera el Admin con el botón de entrega parcial, no un reloj.
	// Se avisa en vez de ignorarlas en silencio, porque un .env que las trae
	// viene de un despliegue anterior y quien lo mantiene tiene que enterarse
	// de que ya no hacen nada.
	for _, obsoleta := range []string{"RETIRO_AVISO_MINUTOS", "DEVOLUCION_DEMORA_MINUTOS"} {
		if strings.TrimSpace(os.Getenv(obsoleta)) != "" {
			log.Printf("aviso: %s ya no se usa y se ignora — el aviso de no retiro y el "+
				"reclamo de devolución se retiraron; se puede sacar del .env", obsoleta)
		}
	}

	if crudo := strings.TrimSpace(os.Getenv("CIERRE_JORNADA")); crudo != "" {
		hora, err := strconv.Atoi(crudo)
		if err != nil || hora < 0 || hora > 23 {
			log.Fatalf("CIERRE_JORNADA (%q) tiene que ser un número entero de 0 a 23 "+
				"(la hora, en la zona de la escuela, a partir de la cual se avisa qué "+
				"computadoras quedaron afuera)", crudo)
		}
		cfg.HoraDeCierre = hora
	}
	return cfg
}

// minutosDeEntorno devuelve 0 si la variable no está.
func minutosDeEntorno(clave string) time.Duration {
	crudo := strings.TrimSpace(os.Getenv(clave))
	if crudo == "" {
		return 0
	}
	n, err := strconv.Atoi(crudo)
	if err != nil || n <= 0 {
		log.Fatalf("%s (%q) tiene que ser un número entero de minutos mayor que cero", clave, crudo)
	}
	return time.Duration(n) * time.Minute
}

// puertoHTTP es el puerto en el que escucha la API. Lo comparten el servidor
// y el autochequeo del contenedor, que necesita saber a dónde pegar (ver
// healthcheck.go).
func puertoHTTP() string {
	if p := os.Getenv("APP_PORT"); p != "" {
		return p
	}
	return "8080"
}

func main() {
	// Modo autochequeo del contenedor: no arranca nada, solo consulta el /health
	// del proceso que ya está corriendo y sale con 0 o 1. Va primero porque no
	// necesita ni zona horaria ni base de datos.
	if esInvocacionDeHealthcheck(os.Args) {
		os.Exit(ejecutarHealthcheck(puertoHTTP()))
	}
	if len(os.Args) == 2 && os.Args[1] == "audit-worker" {
		os.Exit(ejecutarExportadorAuditoria())
	}

	// Operación del esquema a mano: `sgrc-app migrate status` para ver en qué
	// versión está la base. Tampoco arranca la aplicación.
	if esInvocacionDeMigrate(os.Args) {
		os.Exit(ejecutarMigrate(os.Args, buildDSN()))
	}
	if len(os.Args) == 2 && os.Args[1] == "bootstrap-admin" {
		os.Exit(ejecutarBootstrap(buildDSN()))
	}
	if len(os.Args) > 1 && os.Args[1] == "db" {
		os.Exit(ejecutarDB(os.Args, buildDSN()))
	}
	if len(os.Args) == 3 && os.Args[1] == "secretos" && os.Args[2] == "recifrar" {
		os.Exit(ejecutarRecifrado(buildDSN()))
	}

	// El contexto se cancela con SIGTERM (lo que manda `docker compose down` /
	// un redeploy) o Ctrl-C. De él cuelgan el job de vencimiento y el apagado
	// del servidor.
	ctx, detenerSeñales := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer detenerSeñales()

	// ── Zona horaria de la escuela ─────────────────────────────────
	tz := zonaHorariaDeLaEscuela()
	ahora := func() time.Time { return time.Now().In(tz) }
	log.Printf("zona horaria de la escuela: %s (ahora: %s)", tz, ahora().Format(time.RFC3339))

	// El origen del frontend se valida ACÁ, antes de conectar a Postgres y de
	// sembrar nada: es config, y si está mal el proceso no va a poder atender un
	// solo request útil.
	frontendOrigin := origenDelFrontend()

	// ── Correo saliente (opcional) ───────────────────────────────── Se
	// resuelve junto al origen del frontend y por lo mismo: es config, y una
	// config de correo a medias no se detecta más tarde.
	enviadorDeEmail, err := email.DesdeEntorno(os.Getenv, ahora)
	if err != nil {
		log.Fatalf("configuración de correo inválida: %v (ver SMTP_* en .env.example)", err)
	}
	_, correoHabilitado := enviadorDeEmail.(*email.EnviadorSMTP)
	if correoHabilitado {
		log.Printf("correo saliente habilitado vía %s", os.Getenv("SMTP_HOST"))
	} else {
		log.Print("correo saliente deshabilitado: no hay SMTP_HOST configurado (ver .env.example). " +
			"La recuperación de contraseña por autoservicio queda fuera de servicio; " +
			"un Admin puede resetear contraseñas igual que antes")
	}

	// ── Aviso de vida de los barridos (ver internal/shared/monitoreo) ──
	// Opcional: sin las variables configuradas el sistema arranca igual y no
	// avisa a nadie.
	avisadorDeVida, err := monitoreo.DesdeEntorno(os.Getenv)
	if err != nil {
		log.Fatalf("configuración de monitoreo inválida: %v (ver PING_URL_* en .env.example)", err)
	}
	if jobs := avisadorDeVida.JobsConAviso(); len(jobs) > 0 {
		log.Printf("aviso de vida configurado para: %s", strings.Join(jobs, ", "))
	} else {
		log.Print("aviso de vida de los barridos deshabilitado: no hay PING_URL_* configuradas (ver .env.example). " +
			"Si una goroutine de fondo muere, el sistema sigue respondiendo y nada lo avisa")
	}

	// ── Métricas del proceso (ver internal/shared/metricas) ──────── Siempre
	// activas: recolectar cuesta microsegundos y no sirven de nada el día que
	// hacen falta si hubo que acordarse de encenderlas antes.
	metricasDelProceso := metricas.Nuevo()

	// ── Base de datos ──────────────────────────────────────────────
	dsn := buildDSN()
	pool, err := abrirPool(ctx, dsn)
	if err != nil {
		log.Fatalf("no se pudo conectar a postgres: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("postgres no responde: %v", err)
	}
	log.Println("conectado a sgrc_db")

	// El estado del pool se lee en cada consulta de Prometheus, así que hay
	// que enseñárselo recién cuando el pool existe.
	metricasDelProceso.ObservarPool(pool)

	// La API sólo comprueba el esquema y sus privilegios. El despliegue
	// debe haber ejecutado migrate con otra identidad antes de iniciar.
	if err := verificarEsquema(ctx, pool); err != nil {
		log.Fatalf("esquema de base incompatible: %v", err)
	}
	if err := verificarRolDeEjecucion(ctx, pool); err != nil {
		log.Fatalf("configuración insegura de base: %v", err)
	}

	// ── Eventos durables (ver internal/shared/eventbus) ────────
	secretoEventos := os.Getenv("OUTBOX_SECRET")
	if secretoEventos == "" {
		secretoEventos = "eventos:" + os.Getenv("JWT_SECRET")
	}
	cifradorEventos, err := secretos.NuevoConAnteriores(secretoEventos, os.Getenv("OUTBOX_SECRET_ANTERIORES_JSON"))
	if err != nil {
		log.Fatalf("OUTBOX_SECRET: %v", err)
	}
	bus := eventbus.NewDurableBus(pool, cifradorEventos)

	// ── Auditoría (docs/09-seguridad-rbac.md §5) ────────────────────
	auditor := audit.NewPostgresAuditor(pool)
	claveCorrelacion := os.Getenv("AUDIT_CORRELATION_SECRET")
	privacidadAuditoria, err := trazabilidad.NuevaPrivacidad([]byte(claveCorrelacion))
	if err != nil {
		log.Fatal(err)
	}
	for _, nombre := range []string{"JWT_SECRET", "OUTBOX_SECRET", "CUENTAS_SECRET"} {
		if claveCorrelacion == os.Getenv(nombre) {
			log.Fatal("AUDIT_CORRELATION_SECRET debe ser una clave independiente")
		}
	}
	seguridadHTTP := middleware.NuevaAuditoriaSeguridad(auditor, privacidadAuditoria)

	// ── availability ───────────────────────────────────────────── RF-07
	// (disponibilidad de los Admin, informativa) más la jornada de la
	// institución, que es normativa: dice qué días y en qué horas abre la
	// escuela, y reservation valida contra ella.
	availabilityRepo := availabilityinfra.NewPostgresRepo(pool)
	availabilityListadorAdmins := availabilityinfra.NewListadorAdminsPostgres(pool)

	// Las dos flechas entre availability y reservation se cruzan: reservation
	// pregunta si un horario entra en la jornada, y availability pregunta qué
	// reservas quedarían afuera si la jornada cambiara. Como los dos Service
	// no pueden construirse a la vez, el adaptador se crea vacío acá y se
	// completa unas líneas más abajo, apenas existe reservationSvc.
	//
	// Queda a la vista y no escondido detrás de un contenedor de dependencias
	// a propósito: es el único lugar del programa donde hay que leer con
	// cuidado el orden, y esconderlo no lo haría menos cierto.
	availabilityReservas := &availabilityReservasAdapter{}

	availabilitySvc := availabilityapp.NewService(
		availabilityRepo,
		availabilityListadorAdmins,
		availabilityReservas,
		availabilityinfra.NuevoID,
		ahora,
	)
	availabilityHandler := availabilityhttp.NewHandler(availabilitySvc, auditor)

	// ── reservation ─────────────────────────────────────────────── Se arma
	// temprano a propósito: tanto auth (cascada de DarDeBaja, RF-02.8) como
	// inventory (cascada de cambio de estado/baja de PC, RF-03.8/03.9) necesitan
	// envolver reservationSvc en un adaptador para sus respectivos puertos — Go
	// exige que la dependencia exista antes de poder referenciarla al construir
	// esos otros Service.
	reservationRepo := reservationinfra.NewPostgresRepo(pool)
	validadorMateria := reservationinfra.NewValidadorMateriaPostgres(pool)
	validadorEquipo := reservationinfra.NewValidadorEquipoPostgres(pool)
	obtenedorNombre := reservationinfra.NewObtenedorNombrePostgres(pool)

	reservationSvc := reservationapp.NewService(
		reservationRepo,
		validadorMateria,
		validadorEquipo,
		&reservationValidadorJornadaAdapter{availabilitySvc: availabilitySvc},
		obtenedorNombre,
		reservationinfra.NuevoID,
		ahora,
		bus,
	)
	// La punta que faltaba del cruce de arriba. Antes de esta línea,
	// availabilitySvc existe pero no puede preguntar por reservas; después,
	// sí. Nada se atiende en el medio: el servidor todavía no levantó.
	availabilityReservas.reservationSvc = reservationSvc

	reservationHandler := reservationhttp.NewHandler(reservationSvc, auditor)

	// ── auth ───────────────────────────────────────────────────── El secreto
	// se valida ACÁ y no en el primer request: middleware.jwtAuth tiene su
	// propio guard, pero para cuando dispara el proceso ya arrancó, el
	// HEALTHCHECK del contenedor lo da por sano —solo mira que /health conteste,
	// y /health no sabe nada del secreto— y toda la API responde 500 sin que
	// nada apunte a la causa.
	jwtSecret := []byte(os.Getenv("JWT_SECRET"))
	if len(jwtSecret) < minLongitudJWTSecret {
		log.Fatalf("JWT_SECRET tiene %d bytes: hacen falta al menos %d. "+
			"Generá uno con `openssl rand -base64 48` y ponelo en el .env (ver .env.example).",
			len(jwtSecret), minLongitudJWTSecret)
	}
	jwtTTL, err := time.ParseDuration(os.Getenv("JWT_ACCESS_TTL"))
	if err != nil {
		// Una jornada escolar: quien entra a la mañana no vuelve a tipear la
		// contraseña antes de irse.
		jwtTTL = 24 * time.Hour
	}
	// Vigencia de las sesiones con "mantener la sesión iniciada" tildado
	// (RF-01.13). Un mes: cubre las vacaciones de invierno sin que el docente
	// que solo usa el sistema desde su teléfono tenga que volver a entrar.
	jwtRecordarmeTTL, err := time.ParseDuration(os.Getenv("JWT_REMEMBER_TTL"))
	if err != nil {
		jwtRecordarmeTTL = 30 * 24 * time.Hour
	}
	// Una vigencia "larga" más corta que la normal no es una configuración, es
	// un error de tipeo en el .env: la casilla prometería lo contrario de lo
	// que hace. Se corrige acá en vez de arrancar mintiéndole a la gente.
	if jwtRecordarmeTTL < jwtTTL {
		log.Printf("JWT_REMEMBER_TTL (%s) es menor que JWT_ACCESS_TTL (%s): se usa el mayor para las dos",
			jwtRecordarmeTTL, jwtTTL)
		jwtRecordarmeTTL = jwtTTL
	}

	authRepo := authinfra.NewPostgresRepo(pool)
	firmador := authinfra.NewJWTFirmador(jwtSecret, jwtTTL, jwtRecordarmeTTL)
	gestorSesiones, err := authinfra.NuevaGestionSesiones(pool, jwtSecret, frontendOrigin)
	if err != nil {
		log.Fatal(err)
	}
	gestorMFA, err := authinfra.NuevaGestionMFA(pool, gestorSesiones, frontendOrigin)
	if err != nil {
		log.Fatal(err)
	}
	gestorSesiones.ConSeguridad(auditor)

	gestorMaterias := authinfra.NewGestorMateriasDocentePostgres(pool)

	// autenticacion es lo que cada RegisterRoutes usa para proteger sus rutas.
	autenticacion := middleware.Autenticacion{
		OperacionAuditada: func(ctx context.Context, fn func(context.Context) error) error {
			ctx, cancelar := context.WithTimeout(ctx, 30*time.Second)
			defer cancelar()
			return pgtransaccion.EjecutarUnaVez(ctx, pool, fn)
		},
		RegistrarOperacion: seguridadHTTP.ConfirmarOperacion,
		ExigirMFA:          true,
		Secret:             jwtSecret,
		Vigente:            authinfra.NewVerificadorCuentaVigente(pool).Vigente,
		Sesiones:           gestorSesiones, CookieNombre: gestorSesiones.NombreCookie,
	}
	// authCanceladorReservasAdapter envuelve reservationSvc para satisfacer
	// auth/application.CanceladorReservasDeMateria — auth/ nunca importa
	// reservation directamente (ver cmd/wiring_adapters.go).
	canceladorReservas := &authCanceladorReservasAdapter{reservationSvc: reservationSvc}

	// Ingreso con Google (opcional).
	googleClientID := strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID"))
	var verificadorGoogle authapp.VerificadorGoogle
	if googleClientID != "" {
		dominios := authinfra.DominiosPermitidos(os.Getenv("GOOGLE_DOMINIOS_PERMITIDOS"))
		verificadorGoogle = authinfra.NewVerificadorGoogle(googleClientID, dominios, ahora)
		if len(dominios) > 0 {
			log.Printf("ingreso con Google habilitado, restringido a los dominios: %s", strings.Join(dominios, ", "))
		} else {
			log.Print("ingreso con Google habilitado para cualquier cuenta de Google " +
				"(las cuentas quedan PENDIENTE hasta que un Admin las apruebe; " +
				"para limitar quién puede pedirlo, ver GOOGLE_DOMINIOS_PERMITIDOS en .env.example)")
		}
	} else {
		log.Print("ingreso con Google deshabilitado: no hay GOOGLE_CLIENT_ID configurado (ver .env.example)")
	}

	// correoHabilitado (resuelto arriba, con el resto de la config) es lo que
	// hace que los dos endpoints de recuperación respondan 503 en vez de aceptar
	// un pedido cuyo mail no va a salir nunca.
	authSvc := authapp.NewService(
		authRepo,
		bus,
		security.HashPassword,
		security.VerifyPassword,
		firmador.Firmar,
		authinfra.NuevoID,
		authinfra.GenerarPasswordTemporal,
		authinfra.GenerarCodigoRecuperacion,
		ahora,
		gestorMaterias,
		canceladorReservas,
		verificadorGoogle,
		correoHabilitado,
	)
	authSvc.ConAuditor(auditor)
	// La dirección del remitente sale de la misma variable que usa el enviador,
	// no de una copia: si la instalación cambia de casilla, las pantallas que la
	// nombran cambian con ella.
	authHandler := authhttp.NewHandler(authSvc, auditor, googleClientID, remitenteDeCorreo()).ConSesiones(gestorSesiones, gestorSesiones.NombreCookie, gestorSesiones.Segura).ConMFA(gestorMFA)

	// ── reporting ───────────────────────────────────────────────── Se arma
	// ANTES que academic a propósito: academic necesita envolver reportingSvc
	// (junto con reservationSvc, ya armado más arriba) en un adaptador para su
	// puerto ArchivadorHistorico — ver más abajo.
	reportingRepo := reportinginfra.NewPostgresRepo(pool, tz)
	infoEquipo := reportinginfra.NewInfoEquipoPostgres(pool)
	infoUsuario := reportinginfra.NewInfoUsuarioPostgres(pool)

	reportingSvc := reportingapp.NewService(
		reportingRepo,
		infoEquipo,
		infoUsuario,
		reportinginfra.NuevoID,
	)
	reportingHandler := reportinghttp.NewHandler(reportingSvc).ConActividad(reportingRepo)

	// ── academic ─────────────────────────────────────────────────
	academicRepo := academicinfra.NewPostgresRepo(pool)
	validadorUsuario := academicinfra.NewValidadorUsuarioPostgres(pool)
	validadorReservas := academicinfra.NewValidadorReservasPostgres(pool)
	// academicArchivadorHistoricoAdapter envuelve reportingSvc + reservationSvc
	// para satisfacer academic/application.ArchivadorHistorico — academic/ nunca
	// importa reporting ni reservation directamente (ver
	// cmd/wiring_adapters.go).
	archivadorHistorico := &academicArchivadorHistoricoAdapter{reportingSvc: reportingSvc, reservationSvc: reservationSvc}

	// Inventory se arma ANTES que academic: academic le pregunta cuántas marcas
	// de preferencia de equipo deja huérfanas un renombre de materia
	// (RF-03.21). La dependencia va en un solo sentido, así que no hay ciclo.
	inventoryRepo := inventoryinfra.NewPostgresRepo(pool)
	// inventoryValidadorReservasAdapter envuelve reservationSvc para satisfacer
	// inventory/application.ValidadorReservas — inventory/ nunca importa
	// reservation directamente (ver cmd/wiring_adapters.go).
	inventoryValidadorReservas := &inventoryValidadorReservasAdapter{reservationSvc: reservationSvc}

	// El cifrador de las contraseñas de las cuentas de cada equipo (RF-03.22).
	// Sin CUENTAS_SECRET queda en nil y el sistema arranca igual: se pueden
	// registrar cuentas, no guardar sus contraseñas. Es el mismo criterio que
	// SMTP y que el ingreso con Google — una función de menos, no un arranque
	// roto — a diferencia de JWT_SECRET, que sí es obligatorio. Lo que no se
	// perdona es configurarlo corto: vacío arranca, corto no (ver
	// secretos.MinLongitudSecreto).
	cifradorDeCuentas, err := secretos.NuevoConAnteriores(os.Getenv("CUENTAS_SECRET"), os.Getenv("CUENTAS_SECRET_ANTERIORES_JSON"))
	if err != nil {
		log.Fatalf("CUENTAS_SECRET: %v. Dejalo vacío si este despliegue no guarda "+
			"contraseñas de equipos (ver .env.example).", err)
	}
	if !cifradorDeCuentas.Disponible() {
		log.Println("CUENTAS_SECRET no configurado: se pueden registrar cuentas de equipos, " +
			"pero no guardar sus contraseñas (ver .env.example)")
	}

	inventorySvc := inventoryapp.NewService(
		inventoryRepo,
		inventoryValidadorReservas,
		inventoryinfra.NuevoID,
		ahora,
		cifradorDeCuentas,
		bus,
	)
	inventoryHandler := inventoryhttp.NewHandler(inventorySvc, auditor)

	academicSvc := academicapp.NewService(
		academicRepo,
		validadorUsuario,
		validadorReservas,
		archivadorHistorico,
		// El MISMO adaptador que usa auth: quitar la asignación y dar de baja al
		// docente son dos caminos al mismo estado (RF-02.8), y los dos tienen que
		// cancelar las reservas de la materia que queda sin nadie.
		&authCanceladorReservasAdapter{reservationSvc: reservationSvc},
		// Nombre y correo de quien pide una materia, y de quienes ya la
		// dictan: los necesitan los avisos de un pedido (service_pedidos.go).
		academicinfra.NewDatosDeUsuarioPostgres(pool),
		// Cuántas marcas de preferencia de equipo dejan de aplicar al renombrar
		// una materia (RF-03.21): el vínculo es por nombre, así que un renombre
		// las deja huérfanas. Sirve para avisar, no para arreglar.
		&academicMarcasAdapter{inventorySvc: inventorySvc},
		academicinfra.NuevoID,
		ahora,
		bus,
	)
	academicHandler := academichttp.NewHandler(academicSvc, auditor)

	// ── inventory ─────────────────────────────────────────────────

	// El barrido de reservas y entregas (RF-08.10 a RF-08.13).
	vigilante := reservationapp.NewVigilante(
		reservationRepo, bus,
		&reservationValidadorJornadaAdapter{availabilitySvc: availabilitySvc},
		&reservationValidadorMostradorAdapter{availabilitySvc: availabilitySvc},
		ahora, reservationapp.ConfigDeVigilanciaPorDefecto(),
	)

	// Los valores de entorno se importan sólo al crear la configuración institucional.
	configuracionRepo := configuracioninfra.NewRepo(pool)
	if err := configuracionRepo.InicializarSiFalta(ctx, func() configuraciondomain.Operacion {
		cfgInicial := configDeVigilancia()
		return configuraciondomain.Operacion{RetiroGraciaMinutos: int(cfgInicial.GraciaDeRetiro.Minutes()), RecordatorioAntelacionMinutos: int(cfgInicial.AntelacionRecordatorio.Minutes()), CierreGraciaMinutos: int(cfgInicial.GraciaCierre.Minutes()), CierreHoraSinJornada: cfgInicial.HoraDeCierre, LicenciasHoraAviso: horaAvisoLicencias(), Version: 1}
	}); err != nil {
		log.Fatalf("inicializar configuración operativa: %v", err)
	}
	configuracionSvc := configuracionapp.NewService(configuracionRepo)
	vigilante.ConConfiguracion(func(ctx context.Context) (reservationapp.ConfigDeVigilancia, error) {
		o, err := configuracionSvc.Leer(ctx)
		return reservationapp.ConfigDeVigilancia{GraciaDeRetiro: time.Duration(o.RetiroGraciaMinutos) * time.Minute,
			AntelacionRecordatorio: time.Duration(o.RecordatorioAntelacionMinutos) * time.Minute,
			GraciaCierre:           time.Duration(o.CierreGraciaMinutos) * time.Minute, HoraDeCierre: o.CierreHoraSinJornada}, err
	})

	// El avisador de licencias es un tipo aparte del Service porque no lo
	// dispara un request sino un reloj (ver el job más abajo).
	avisadorDeLicencias := inventoryapp.NewAvisadorDeLicencias(inventoryRepo, bus, ahora)

	// ── notification ───────────────────────────────────────────── Se arma
	// DESPUÉS de auth y reservation a propósito: sus suscriptores
	// (RegisterEventHandlers) necesitan estar registrados en el bus antes de que
	// el servidor HTTP empiece a aceptar pedidos, para no perderse ningún evento
	// que auth/reservation ya venían publicando sin que nadie los escuchara.
	notificationRepo := notificationinfra.NewPostgresRepo(pool)
	listadorAdmins := notificationinfra.NewListadorAdminsPostgres(pool)
	preferenciasDeEmail := notificationinfra.NewPreferenciasEmailPostgres(pool)

	notificationSvc := notificationapp.NewService(
		notificationRepo,
		listadorAdmins,
		preferenciasDeEmail,
		notificationinfra.NuevoID,
		ahora,
	)
	// Con espera: la entrega de notificaciones es asincrónica (una goroutine por
	// evento, ver subscribers.go), así que sin este WaitGroup un apagado se
	// llevaba puestos los avisos de las cancelaciones que acababa de disparar el
	// último request atendido.
	var notificacionesPendientes sync.WaitGroup
	notificationapp.RegisterEventHandlersConEspera(bus, notificationSvc, &notificacionesPendientes)

	// Las copias por correo son suscriptores APARTE de los avisos internos,
	// aunque escuchen algunos de los mismos eventos: el aviso interno es la
	// fuente de verdad y el mail una cortesía, así que si el envío falla o
	// tarda, el aviso ya se escribió.
	mensajero := notificationapp.NewMensajero(enviadorDeEmail, listadorAdmins, preferenciasDeEmail, frontendOrigin)
	notificationapp.RegisterEmailHandlersConEspera(bus, mensajero, &notificacionesPendientes)

	notificationHandler := notificationhttp.NewHandler(notificationSvc)

	// ── Soporte: pedir ayuda, contar que algo no anda, sugerir ────── Va
	// después de notification a propósito: publica eventos que aquellos
	// suscriptores ya tienen que estar escuchando cuando llegue el primero.
	sugerenciasSvc := sugerenciasapp.NewService(
		sugerenciasinfra.NewPostgresRepo(pool),
		sugerenciasinfra.NewUsuarioPostgres(pool),
		sugerenciasinfra.NuevoID,
		ahora,
		bus,
	)
	sugerenciasHandler := sugerenciashttp.NewHandler(sugerenciasSvc)

	// La LECTURA del registro de auditoría. La escritura es `auditor`, de
	// internal/shared/audit, que usa cada módulo: son dos paquetes a propósito
	// —ver internal/auditoria/domain— y este de acá no sabe escribir.
	auditoriaHandler := auditoriahttp.NewHandler(
		auditoriaapp.NewService(auditoriainfra.NewPostgresRepo(pool, tz)),
	).ConSalida(evidenciainfra.NuevoPostgresRepo(pool))

	// ── Job de vencimiento de reservas (RF-04.9) ──────────────────── Corre
	// como goroutine desde el arranque, sin infraestructura extra (ver
	// internal/shared/eventbus/eventbus.go para el mismo criterio de "sin piezas
	// de más mientras sea un monolito").
	for _, barrido := range []string{
		monitoreo.JobReservasVencidas,
		monitoreo.JobBarridoEntregas,
		monitoreo.JobAvisoLicencias,
	} {
		metricasDelProceso.InicializarBarrido(barrido)
	}

	var jobTerminado sync.WaitGroup
	jobTerminado.Add(1)
	go func() {
		defer jobTerminado.Done()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				entregaCtx, cancelar := context.WithTimeout(ctx, 20*time.Second)
				_, err := bus.Despachar(entregaCtx, 50)
				cancelar()
				if err != nil && ctx.Err() == nil {
					log.Printf("outbox: no se pudo entregar el evento: %v", err)
				}
			}
		}
	}()

	jobTerminado.Add(1)
	go func() {
		defer jobTerminado.Done()
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				var n int
				err := metricasDelProceso.MedirBarrido(monitoreo.JobReservasVencidas, func() error {
					var err error
					n, err = reservationSvc.FinalizarVencidas(ctx)
					return err
				})
				if err != nil {
					log.Printf("job de vencimiento de reservas: %v", err)
					continue
				}
				if n > 0 {
					log.Printf("job de vencimiento: %d reservas finalizadas", n)
				}
				avisadorDeVida.Vive(ctx, monitoreo.JobReservasVencidas)
			}
		}
	}()

	// ── Barrido de reservas y entregas (RF-08.10 a RF-08.13) ──────── Cada
	// cinco minutos, como el de vencimiento de reservas.
	jobTerminado.Add(1)
	go func() {
		defer jobTerminado.Done()
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				var resumen reservationapp.ResumenDelBarrido
				err := metricasDelProceso.MedirBarrido(monitoreo.JobBarridoEntregas, func() error {
					var err error
					resumen, err = vigilante.Barrer(ctx)
					return err
				})
				if err != nil {
					log.Printf("barrido de reservas y entregas: %v", err)
					continue
				}
				if resumen.HizoAlgo() {
					log.Printf("barrido: %d recordatorios, %d reservas liberadas, %d avisos de cierre%s",
						resumen.Recordatorios, resumen.Liberadas, resumen.AvisosDeCierre,
						sufijoMostrador(resumen.MostradorSinAtender))
				}
				avisadorDeVida.Vive(ctx, monitoreo.JobBarridoEntregas)
			}
		}
	}()

	// ── Job de aviso de licencias de software (RF-03.14) ──────────── Cada
	// hora, pero solo actúa a partir de horaAvisoLicencias: un mail a las 00:05
	// se lee a la mañana igual, pero llega con cara de que algo se rompió de
	// madrugada.
	jobTerminado.Add(1)
	go func() {
		defer jobTerminado.Done()
		ticker := time.NewTicker(intervaloDeLicencias())
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				// El aviso de vida va ANTES de la guarda de horario, y por eso llega
				// también en las horas en que este job no hace nada.
				avisadorDeVida.Vive(ctx, monitoreo.JobAvisoLicencias)

				configuracionActual, err := configuracionSvc.Leer(ctx)
				if err != nil {
					log.Printf("aviso de licencias: no se pudo leer la configuración: %v", err)
					continue
				}
				if ahora().Hour() < configuracionActual.LicenciasHoraAviso {
					continue
				}
				var n int
				err = metricasDelProceso.MedirBarrido(monitoreo.JobAvisoLicencias, func() error {
					var err error
					n, err = avisadorDeLicencias.Barrer(ctx)
					return err
				})
				if err != nil {
					log.Printf("job de aviso de licencias: %v", err)
					continue
				}
				if n > 0 {
					log.Printf("job de aviso de licencias: %d licencias por vencer o vencidas", n)
				}
			}
		}
	}()

	// ── HTTP ─────────────────────────────────────────────────────
	// ProxyHeader/TrustedProxies: sin esto c.IP() devuelve la IP del salto
	// anterior —nginx— en todos los requests, porque el tráfico entra Cloudflare
	// → cloudflared → nginx → acá.
	app := fiber.New(configDeFiber())

	// ── Seguridad de borde (RNF-04, ver docs/09-seguridad-rbac.md §4) ── CORS
	// restringido al dominio del frontend (sin wildcard) y headers de seguridad
	// en toda respuesta.
	app.Use(middleware.SecurityHeaders())
	app.Use(seguridadHTTP.Observar())
	app.Use(middleware.CORS(frontendOrigin))
	app.Use(middleware.CSRF(frontendOrigin, gestorSesiones.NombreCookie, gestorSesiones))

	// Va después de los de seguridad y antes de las rutas, para medir todo
	// lo que efectivamente se atiende (ver internal/shared/metricas).
	app.Use(metricasDelProceso.MiddlewareHTTP())
	if err := iniciarControlDeAuditoria(ctx, auditor, seguridadHTTP.Omitidos); err != nil {
		log.Fatal("no se pudo inicializar el control durable de auditoría")
	}

	app.Get("/health", handlerHealth(pool, ahora))

	// /metrics no se publica hacia internet: nginx solo proxea /api y /health, y
	// el resto cae en la SPA (ver frontend/nginx.conf).
	app.Get("/metrics", adaptor.HTTPHandler(promhttp.HandlerFor(
		metricasDelProceso.Coleccionador(),
		promhttp.HandlerOpts{},
	)))

	authhttp.RegisterRoutes(app, authHandler, autenticacion)
	academichttp.RegisterRoutes(app, academicHandler, autenticacion)
	inventoryhttp.RegisterRoutes(app, inventoryHandler, autenticacion)
	reservationhttp.RegisterRoutes(app, reservationHandler, autenticacion)
	notificationhttp.RegisterRoutes(app, notificationHandler, autenticacion)
	configuracionhttp.RegisterRoutes(app, configuracionSvc, autenticacion)
	reportinghttp.RegisterRoutes(app, reportingHandler, autenticacion)
	availabilityhttp.RegisterRoutes(app, availabilityHandler, autenticacion)
	sugerenciashttp.RegisterRoutes(app, sugerenciasHandler, autenticacion)
	auditoriahttp.RegisterRoutes(app, auditoriaHandler, autenticacion)

	port := puertoHTTP()

	// ── Apagado ordenado ─────────────────────────────────────────── Listen
	// bloquea, así que va a su propia goroutine y main se queda esperando la
	// señal.
	erroresDelServidor := make(chan error, 1)
	go func() {
		// ErrServerClosed es la salida normal de Shutdown, no una falla.
		if err := app.Listen(":" + port); err != nil && !errors.Is(err, http.ErrServerClosed) {
			erroresDelServidor <- err
		}
		close(erroresDelServidor)
	}()

	select {
	case err, abierto := <-erroresDelServidor:
		if abierto && err != nil {
			log.Fatalf("el servidor HTTP no pudo levantar: %v", err)
		}
	case <-ctx.Done():
		log.Printf("señal de apagado recibida, cerrando en hasta %s", tiempoDeApagado)
	}

	// El orden importa: primero dejar de aceptar y terminar lo que está en
	// vuelo, después esperar los efectos que ese trabajo dejó colgando
	// (notificaciones), y recién ahí cerrar el pool que todos usan.
	if err := app.ShutdownWithTimeout(tiempoDeApagado); err != nil {
		log.Printf("apagado del servidor HTTP: %v", err)
	}
	jobTerminado.Wait()
	notificacionesPendientes.Wait()
	log.Println("apagado ordenado completo")
}

// buildDSN arma la URL de conexión con net/url en vez de concatenar.
// Topes del pool y de las consultas. No son afinados para una carga medida:
// son barandas para que una consulta que se va de las manos no se lleve puesto
// al resto.
const (
	// maxConexiones es el techo del pool. El default de pgx es
	// max(4, núcleos), que en un servidor de ocho núcleos son ocho conexiones
	// —suficiente— pero depende del hardware donde toque correr, y una cifra
	// que cambia sola según la máquina es difícil de razonar cuando algo anda
	// lento. Postgres viene con 100 de límite: 20 deja lugar de sobra para
	// psql, el proceso de migraciones y una segunda instancia durante un
	// despliegue.
	maxConexiones = 20

	// conexionesMinimas mantiene unas pocas abiertas. Abrir una conexión a
	// Postgres cuesta decenas de milisegundos, y los barridos de fondo corren
	// cada pocos minutos sobre un pool que si no quedaría en cero.
	conexionesMinimas = 2

	// vidaMaximaDeConexion recicla las conexiones cada tanto. Es lo que hace
	// que una caída del otro lado —un reinicio de Postgres, un cortafuegos que
	// olvida la sesión— se note y se reponga en vez de quedar como una conexión
	// muerta que falla recién cuando alguien la usa.
	vidaMaximaDeConexion = 30 * time.Minute
	inactividadMaxima    = 5 * time.Minute

	// timeoutDeConsulta es el tope que Postgres le pone a CUALQUIER sentencia.
	//
	// Es la baranda que faltaba: sin él, una consulta que se va de las manos
	// —un rango de fechas enorme, un plan que eligió mal, una tabla que creció
	// más de lo previsto— se queda con una conexión del pool indefinidamente, y
	// con veinte conexiones alcanzan veinte de esas para que el sistema entero
	// deje de responder aunque Postgres esté perfecto.
	//
	// Treinta segundos es holgado para todo lo que hace este sistema en el
	// camino de un pedido HTTP. Lo único que se le acerca es cerrar el año, que
	// NO corre por acá: corre en su propia transacción y puede subirlo.
	timeoutDeConsulta = "30s"
)

// abrirPool arma el pool con los topes de arriba.
//
// `statement_timeout` va en la configuración de la conexión y no en un `SET`
// suelto a propósito: así lo hereda toda conexión que el pool abra, incluidas
// las que reponga más tarde. Un `SET` después de conectar se aplica a una sola.
func abrirPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("leyendo la configuración de conexión: %w", err)
	}

	config.MaxConns = maxConexiones
	config.MinConns = conexionesMinimas
	config.MaxConnLifetime = vidaMaximaDeConexion
	config.MaxConnIdleTime = inactividadMaxima

	if config.ConnConfig.RuntimeParams == nil {
		config.ConnConfig.RuntimeParams = map[string]string{}
	}
	config.ConnConfig.RuntimeParams["statement_timeout"] = timeoutDeConsulta
	config.ConnConfig.RuntimeParams["search_path"] = "pg_catalog,public"
	// Una transacción abierta y quieta es peor que una consulta lenta: retiene
	// su conexión Y bloquea la limpieza de filas viejas en toda la base. El
	// tope va más alto que el de consulta porque una transacción legítima
	// encadena varias.
	config.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "60s"

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("abriendo el pool: %w", err)
	}
	return pool, nil
}

func buildDSN() string {
	if dsn := strings.TrimSpace(os.Getenv("DATABASE_URL")); dsn != "" {
		u, err := url.Parse(dsn)
		if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" {
			log.Fatal("DATABASE_URL debe ser una URL PostgreSQL válida; valor omitido por seguridad")
		}
		opciones := u.Query()
		if opciones.Get("sslmode") == "" {
			opciones.Set("sslmode", "verify-full")
		}
		u.RawQuery = opciones.Encode()
		return u.String()
	}
	sslmode := strings.TrimSpace(os.Getenv("POSTGRES_SSLMODE"))
	if sslmode == "" {
		sslmode = "verify-full"
	}
	opciones := url.Values{"sslmode": {sslmode}}
	if ca := os.Getenv("POSTGRES_SSLROOTCERT"); ca != "" {
		opciones.Set("sslrootcert", ca)
	}
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(os.Getenv("POSTGRES_USER"), os.Getenv("POSTGRES_PASSWORD")),
		Host:     net.JoinHostPort(os.Getenv("POSTGRES_HOST"), os.Getenv("POSTGRES_PORT")),
		Path:     "/" + os.Getenv("POSTGRES_DB"),
		RawQuery: opciones.Encode(),
	}
	return u.String()
}
