package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/goichi-dev/goichi"
	"github.com/goichi-dev/goichi/autotls"
	"github.com/goichi-dev/goichi/middleware"
)

func main() {
	hosts := strings.Fields(strings.ReplaceAll(os.Getenv("AUTOTLS_HOSTS"), ",", " "))
	if len(hosts) == 0 {
		log.Fatal("set AUTOTLS_HOSTS to the names that point at this machine, e.g. AUTOTLS_HOSTS=example.com,www.example.com")
	}
	cacheDir := os.Getenv("AUTOTLS_CACHE")
	if cacheDir == "" {
		cacheDir = "certs"
	}

	// Let's Encrypt's staging CA until AUTOTLS_PRODUCTION=1: its certificates
	// are not trusted by browsers, but its rate limits are far higher, so a
	// wrong setup cannot lock the names out for a week.
	directory := autotls.LetsEncryptStaging
	if os.Getenv("AUTOTLS_PRODUCTION") == "1" {
		directory = autotls.LetsEncrypt
	}

	m, err := autotls.New(autotls.Config{
		Hosts:        hosts,
		CacheDir:     cacheDir,
		Email:        os.Getenv("AUTOTLS_EMAIL"),
		AcceptTOS:    true,
		DirectoryURL: directory,
	})
	if err != nil {
		log.Fatal(err)
	}

	app := goichi.New(goichi.Config{Server: goichi.ServerConfig{
		AppName:   "AutoTLSExample",
		TLSConfig: m.TLSConfig(),
	}})
	app.Use(middleware.Logger())
	app.Use(middleware.Recover())
	app.GET("/", func(c *goichi.Context) error {
		return c.Ok(map[string]any{"host": string(c.RequestCtx.Host()), "tls": c.RequestCtx.IsTLS()})
	})

	// Port 80 answers the HTTP-01 challenge and sends everything else for the
	// listed names to https. It is optional: the CA can prove the names on
	// port 443 alone.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		if err := m.ListenHTTP(ctx, ":80"); err != nil {
			log.Printf("port 80: %v", err)
		}
	}()

	// Get the certificates now rather than on the first visit, once port 443
	// is about to listen, so a wrong DNS record shows up in the log at once.
	go func() {
		if err := m.Obtain(ctx); err != nil {
			log.Printf("certificates: %v", err)
			return
		}
		log.Printf("certificates ready for %s", strings.Join(hosts, ", "))
	}()

	if err := app.Listen(":443"); err != nil {
		log.Fatal(err)
	}
}
