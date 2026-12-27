//go:build !js

package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/goichi-dev/goichi"
)

// The routes do not know that they run in a Worker, so a plain test covers them.
func TestQuotes(t *testing.T) {
	app := goichi.New()
	routes(app.Router, "secret")
	for _, c := range []struct {
		key, body string
		code      int
		want      string
	}{
		{"secret", `{"lines":[{"item":"tea","count":2},{"item":"cake","count":1}]}`, 200, `"total":165`},
		{"wrong", `{"lines":[{"item":"tea","count":2}]}`, 401, ""},
		{"secret", `{"lines":[{"item":"tea","count":-2}]}`, 422, ""},
		{"secret", `{"lines":[]}`, 422, ""},
		{"secret", `{"lines":[{"item":"gold","count":1}]}`, 404, "gold"},
	} {
		req := httptest.NewRequest(http.MethodPost, "/quotes", strings.NewReader(c.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-API-Key", c.key)
		res, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != c.code || !strings.Contains(string(body), c.want) {
			t.Errorf("%s with key %s: %d %s, want %d %s", c.body, c.key, res.StatusCode, body, c.code, c.want)
		}
	}
}
