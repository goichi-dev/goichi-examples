package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"io/fs"
	"log"
	"log/slog"
	"mime/multipart"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/goichi-dev/goichi"
	"github.com/goichi-dev/goichi/middleware"
	"github.com/goichi-dev/goichi/middleware/pprof"
)

//go:embed static
var staticFiles embed.FS

var (
	mu       sync.RWMutex
	sessions = map[string]string{}
	uploads  = map[string]storedFile{}
)

type storedFile struct {
	StoredName   string
	OriginalName string
	Title        string
}

type LoginForm struct {
	Username string `form:"username" validate:"required,min=3,max=32,alphanum"`
	Password string `form:"password" validate:"required,min=8"`
}

type UploadForm struct {
	Title string                `form:"title" validate:"required,max=100"`
	File  *multipart.FileHeader `form:"file" validate:"required"`
}

func main() {
	static, err := fs.Sub(staticFiles, "static")
	if err != nil {
		log.Fatal(err)
	}
	uploadDir, err := os.MkdirTemp("", "goichi-web-uploads-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(uploadDir)

	app := goichi.New(goichi.Config{
		Server: goichi.ServerConfig{
			AppName:            "WebExample",
			TrustedProxies:     []string{"127.0.0.1/32", "::1/128"},
			MaxConnsPerIP:      100,
			MaxRequestsPerConn: 1000,
			MaxRequestBodySize: 10 << 20,
		},
	})

	prom := middleware.NewPrometheus()
	app.Use(middleware.Logger(middleware.LoggerConfig{
		Logger:    slog.New(slog.NewJSONHandler(os.Stdout, nil)),
		SkipPaths: []string{"/health", "/metrics"},
	}))
	app.Use(prom.Middleware())
	app.Use(middleware.RequestID())
	app.Use(middleware.CSRF())
	app.Use(middleware.ETag())
	app.EnableHealthCheck("/health")

	app.GET("/", func(c *goichi.Context) error {
		return c.SendFS(static, "index.html")
	})

	app.POST("/login", func(c *goichi.Context) error {
		var form LoginForm
		if err := c.Bind(&form); err != nil {
			return c.BadRequest(err.Error())
		}
		token := randomID()
		mu.Lock()
		sessions[token] = form.Username
		mu.Unlock()
		if err := c.SetCookie(goichi.Cookie{Name: "session", Value: token, MaxAge: 3600}); err != nil {
			return err
		}
		if err := c.Redirect(c.Query("next"), goichi.StatusSeeOther); err != nil {
			return c.Redirect("/", goichi.StatusSeeOther)
		}
		return nil
	})

	app.GET("/me", func(c *goichi.Context) error {
		user, ok := currentUser(c)
		if !ok {
			return c.Unauthorized("not signed in")
		}
		return c.Ok(map[string]string{"user": user})
	})

	app.POST("/logout", func(c *goichi.Context) error {
		mu.Lock()
		delete(sessions, c.Cookie("session"))
		mu.Unlock()
		c.ClearCookie("session")
		return c.Redirect("/", goichi.StatusSeeOther)
	})

	app.POST("/upload", func(c *goichi.Context) error {
		if _, ok := currentUser(c); !ok {
			return c.Unauthorized("not signed in")
		}
		var form UploadForm
		if err := c.Bind(&form); err != nil {
			return c.BadRequest(err.Error())
		}
		id := randomID()
		stored := id + filepath.Ext(form.File.Filename)
		if err := c.SaveFile(form.File, filepath.Join(uploadDir, stored)); err != nil {
			return err
		}
		mu.Lock()
		uploads[id] = storedFile{StoredName: stored, OriginalName: form.File.Filename, Title: form.Title}
		mu.Unlock()
		return c.Created(map[string]string{"id": id, "download": "/files/" + id})
	})

	app.GET("/files/:id", func(c *goichi.Context) error {
		mu.RLock()
		f, ok := uploads[c.Param("id")]
		mu.RUnlock()
		if !ok {
			return c.NotFound("file not found")
		}
		return c.Download(uploadDir, f.StoredName, f.OriginalName)
	})

	app.GET("/events", func(c *goichi.Context) error {
		return c.SSE(func(s *goichi.SSEStream) error {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case t := <-ticker.C:
					if err := s.SendJSON("tick", map[string]string{"time": t.Format(time.RFC3339)}); err != nil {
						return err
					}
				case <-s.Done():
					return nil
				}
			}
		})
	})

	app.GET("/slow", func(c *goichi.Context) error {
		select {
		case <-time.After(time.Duration(c.QueryInt("ms", 100)) * time.Millisecond):
			return c.Ok(map[string]string{"status": "done"})
		case <-c.Context().Done():
			return c.Context().Err()
		}
	}, middleware.Timeout(time.Second))

	app.GET("/whoami", func(c *goichi.Context) error {
		return c.Ok(map[string]string{"ip": c.ClientIP().String()})
	})

	app.GET("/metrics", prom.Handler(), middleware.KeyAuth(middleware.KeyAuthConfig{
		Keys: []string{envOr("METRICS_KEY", "dev-metrics-key")},
	}))

	admin := app.Group("/admin", middleware.BasicAuth(middleware.BasicAuthConfig{
		Users: map[string]string{"admin": envOr("ADMIN_PASSWORD", "dev-admin-password")},
	}))
	admin.GET("/stats", func(c *goichi.Context) error {
		mu.RLock()
		defer mu.RUnlock()
		return c.Ok(map[string]any{
			"admin":    c.Get(middleware.BasicAuthUserKey),
			"sessions": len(sessions),
			"uploads":  len(uploads),
		})
	})

	profiles := pprof.Handler()
	app.GET("/debug/pprof", profiles)
	app.GET("/debug/pprof/*", profiles)

	log.Println("web example -> http://127.0.0.1:8080/")
	if err := app.ListenGraceful("127.0.0.1:8080"); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}

func currentUser(c *goichi.Context) (string, bool) {
	mu.RLock()
	defer mu.RUnlock()
	user, ok := sessions[c.Cookie("session")]
	return user, ok
}

func randomID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
