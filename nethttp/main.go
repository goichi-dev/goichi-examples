package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"

	"github.com/goccy/go-json"
	"github.com/goichi-dev/goichi"
	"github.com/goichi-dev/goichi-examples/internal"
	"github.com/goichi-dev/goichi/middleware"
)

//go:embed static
var static embed.FS

func main() {
	app := goichi.New(goichi.Config{Server: goichi.ServerConfig{AppName: "NetHTTPExample"}})
	app.Use(middleware.Logger())
	app.Use(middleware.Recover())

	// A plain net/http handler on a goichi route: the route parameter arrives
	// as r.PathValue, and r.URL.Path is the cleaned path goichi routed on.
	hello := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"hello": r.PathValue("name"), "path": r.URL.Path})
	})
	app.GET("/hello/:name", goichi.WrapHTTP(hello))

	// A handler from the standard library, unchanged.
	files, _ := fs.Sub(static, "static")
	app.GET("/files/*", goichi.WrapHTTP(http.StripPrefix("/files", http.FileServerFS(files))))

	// goichi's middleware runs first: without a token the net/http handler is
	// never reached. Get one with POST /login (admin / password).
	app.POST("/login", func(c goichi.Context) error {
		var req internal.LoginRequest
		if err := c.Bind(&req); err != nil {
			return c.BadRequest(err.Error())
		}
		token, ok := internal.IssueToken(req.Username, req.Password)
		if !ok {
			return c.Unauthorized("invalid credentials")
		}
		return c.Ok(internal.LoginResponse{Token: token})
	})
	report := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"report": r.FormValue("name"), "status": "queued"})
	})
	app.POST("/reports", goichi.WrapHTTP(report),
		middleware.JWT(middleware.JWTConfig{Secret: internal.Secret}),
	)

	if err := app.Listen(":8080"); err != nil {
		log.Fatal(err)
	}
}
