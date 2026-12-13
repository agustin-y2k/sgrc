package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	evidencia "github.com/agustin-y2k/sgrc/internal/evidencia/application"
	infra "github.com/agustin-y2k/sgrc/internal/evidencia/infrastructure"
)

func secretoDelExportador(nombre string) (string, error) {
	if archivo := os.Getenv(nombre + "_FILE"); archivo != "" {
		info, err := os.Stat(archivo)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return "", errors.New("el archivo de " + nombre + " debe ser privado y legible por el exportador")
		}
		contenido, err := os.ReadFile(archivo)
		if err != nil || len(contenido) > 4096 {
			return "", errors.New("no se pudo leer " + nombre)
		}
		return strings.TrimSpace(string(contenido)), nil
	}
	return os.Getenv(nombre), nil
}

func politicaDeAuditoria() (evidencia.Politica, error) {
	p := evidencia.PoliticaInicial()
	for nombre, destino := range map[string]*int64{
		"AUDIT_FAILURES_PER_ORIGIN":  &p.FallosPorOrigen,
		"AUDIT_FAILURES_PER_SUBJECT": &p.FallosPorSujeto,
		"AUDIT_SECRET_REVEALS":       &p.Revelaciones,
	} {
		if valor := os.Getenv(nombre); valor != "" {
			n, err := strconv.ParseInt(valor, 10, 64)
			if err != nil || n < 2 || n > 100000 {
				return p, errors.New("umbral de auditoría inválido: " + nombre)
			}
			*destino = n
		}
	}
	return p, p.Validar()
}

// Este proceso recibe únicamente su identidad de lectura/entrega. No obtiene
// las claves de sesiones, contraseñas de notebooks ni credenciales del migrador.
func ejecutarExportadorAuditoria() int {
	ctx, detener := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer detener()
	// Sin destinos no hay tráfico externo ni dependencia de un proveedor.
	var receptor evidencia.Receptor
	tipos := []evidencia.Tipo{}
	destinos := make(map[evidencia.Tipo]infra.DestinoHTTP)
	for tipo, prefijo := range map[evidencia.Tipo]string{evidencia.Evidencia: "AUDIT_EXPORT", evidencia.Alerta: "AUDIT_ALERT"} {
		clave, err := secretoDelExportador(prefijo + "_TOKEN")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		url := os.Getenv(prefijo + "_URL")
		if url != "" || clave != "" {
			destinos[tipo] = infra.DestinoHTTP{URL: url, Token: clave}
			tipos = append(tipos, tipo)
		}
	}
	if len(tipos) > 0 {
		r, err := infra.NuevoReceptorHTTP(os.Getenv("AUDIT_INSTANCE_ID"), destinos, nil)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		receptor = r
	}
	politica, err := politicaDeAuditoria()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	pool, err := abrirPool(ctx, buildDSN())
	if err != nil {
		fmt.Fprintln(os.Stderr, "no se pudo conectar el exportador a su base")
		return 1
	}
	defer pool.Close()
	if err := verificarEsquema(ctx, pool); err != nil {
		fmt.Fprintln(os.Stderr, "el exportador requiere ejecutar migrate con esta versión")
		return 1
	}
	if err := verificarRolDeAuditoria(ctx, pool); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	repo := infra.NuevoPostgresRepo(pool)
	servicio, err := evidencia.NuevoServicio(repo, receptor, politica, time.Now)
	if err != nil {
		fmt.Fprintln(os.Stderr, "no se pudo configurar la entrega de auditoría")
		return 2
	}
	var tareas sync.WaitGroup
	iniciar := func(intervalo, limite time.Duration, fn func(context.Context)) {
		tareas.Add(1)
		go func() {
			defer tareas.Done()
			reloj := time.NewTicker(intervalo)
			defer reloj.Stop()
			for {
				operacion, cancelar := context.WithTimeout(ctx, limite)
				fn(operacion)
				cancelar()
				select {
				case <-ctx.Done():
					return
				case <-reloj.C:
				}
			}
		}()
	}
	iniciar(15*time.Second, 5*time.Second, func(ctx context.Context) {
		if err := servicio.ComprobarSalud(ctx, len(destinos) > 0 && destinos[evidencia.Evidencia].URL != ""); err != nil {
			fmt.Fprintln(os.Stderr, "auditoría: no se pudo comprobar el estado de la evidencia")
		}
	})
	iniciar(5*time.Second, 10*time.Second, func(ctx context.Context) {
		if err := servicio.ProcesarAlertas(ctx, 100); err != nil {
			fmt.Fprintln(os.Stderr, "auditoría: quedan eventos por evaluar")
		}
	})
	for _, tipo := range tipos {
		iniciar(5*time.Second, 15*time.Second, func(operacion context.Context) {
			n, err := servicio.EntregarLote(operacion, tipo, 25)
			if n > 0 {
				fmt.Fprintf(os.Stdout, "auditoría: %s, entregas confirmadas=%d\n", tipo, n)
			}
			if err != nil && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "auditoría: %s conserva entregas pendientes de reintento\n", tipo)
			}
		})
	}
	<-ctx.Done()
	tareas.Wait()
	return 0
}
