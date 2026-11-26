// API REST y WebSocket de Community 360.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/canuljesus/community360/internal/api"
	"github.com/canuljesus/community360/internal/capella"
	"github.com/canuljesus/community360/internal/entorno"
)

func main() {
	entorno.Cargar(".env")
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := correr(log); err != nil {
		log.Error("salida", "error", err.Error())
		os.Exit(1)
	}
}

func correr(log *slog.Logger) error {
	cert, llave := os.Getenv("TLS_CERT"), os.Getenv("TLS_KEY")
	tls := cert != "" && llave != ""
	// En Render (o con API_PROXY=1) el balanceador termina HTTPS y reenvía por HTTP al puerto $PORT.
	proxy := os.Getenv("RENDER") == "true" || os.Getenv("API_PROXY") == "1"
	dir := entorno.Valor("API_DIR", "127.0.0.1:3360")
	if proxy {
		dir = "0.0.0.0:" + entorno.Valor("PORT", "10000")
	}
	host, puerto, err := net.SplitHostPort(dir)
	if err != nil {
		return err
	}
	if i := net.ParseIP(host); !tls && !proxy && (i == nil || !i.IsLoopback()) {
		return errors.New("sin TLS la API solo escucha en loopback (127.0.0.1); detrás de un proxy HTTPS usa API_PROXY=1")
	}
	esq := "http"
	if tls || proxy {
		esq = "https"
	}
	defHosts := "localhost:" + puerto + ",127.0.0.1:" + puerto
	if proxy {
		defHosts = os.Getenv("RENDER_EXTERNAL_HOSTNAME")
	}
	hosts := lista("API_HOSTS", defHosts)
	if len(hosts) == 0 {
		return errors.New("define API_HOSTS con el dominio público")
	}
	origenes := lista("API_ORIGENES", "")
	for _, h := range hosts {
		origenes = append(origenes, esq+"://"+h)
	}
	saltos := 0
	if proxy {
		saltos, err = strconv.Atoi(entorno.Valor("API_XFF_SALTOS", "1"))
		if err != nil || saltos < 0 || saltos > 5 {
			return errors.New("API_XFF_SALTOS debe ser un entero de 0 a 5")
		}
	}
	cfg, err := capella.ConfigDesdeEntorno()
	if err != nil {
		return err
	}
	cl, err := capella.Conectar(cfg)
	if err != nil {
		return err
	}
	defer cl.Cerrar()
	web := entorno.Valor("API_WEB", "web/dist")
	if _, err := os.Stat(web); err != nil {
		log.Warn("sin frontend compilado; solo API", "carpeta", web)
		web = ""
	}
	s, err := api.Nuevo(cl, api.Config{TLS: tls || proxy, SaltosIP: saltos, Hosts: hosts, Origenes: origenes, Web: web}, log)
	if err != nil {
		return err
	}
	h, err := s.Handler()
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: dir, Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	ctx, fin := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer fin()
	errc := make(chan error, 1)
	go func() {
		if tls {
			errc <- srv.ListenAndServeTLS(cert, llave)
		} else {
			errc <- srv.ListenAndServe()
		}
	}()
	log.Info("listo", "url", esq+"://"+hosts[0], "escucha", dir, "proxy", proxy)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		c, f := context.WithTimeout(context.Background(), 5*time.Second)
		defer f()
		return srv.Shutdown(c)
	}
}

func lista(k, def string) []string {
	var out []string
	for _, x := range strings.Split(entorno.Valor(k, def), ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}
