//go:build !js

package main

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/goichi-dev/goichi"
	orm "github.com/goichi-dev/goichi-orm"
	_ "modernc.org/sqlite"
)

// likeD1 is SQLite with the errors of D1, which arrive as text.
type likeD1 struct{ *sql.DB }

func (d likeD1) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	res, err := d.DB.ExecContext(ctx, query, args...)
	return res, d1Error(err)
}

func (d likeD1) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	rows, err := d.DB.QueryContext(ctx, query, args...)
	return rows, d1Error(err)
}

func d1Error(err error) error {
	if err == nil {
		return nil
	}
	text := strings.TrimPrefix(err.Error(), "constraint failed: ")
	if i := strings.LastIndex(text, " ("); i > 0 {
		text = text[:i]
	}
	return errors.New("D1_ERROR: " + text + ": SQLITE_ERROR")
}

// open gives the ORM a SQLite file with the tables of migrations/ and the option
// orm.D1, which keeps it to what D1 can do. The tests need no wrangler that way.
func open(t *testing.T) *orm.DB {
	t.Helper()
	file := filepath.ToSlash(filepath.Join(t.TempDir(), "d1.db"))
	pool, err := sql.Open("sqlite", "file:"+file+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	files, err := filepath.Glob("migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatal("no migrations", err)
	}
	for _, name := range files {
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(string(text)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	return orm.New(likeD1{pool}, orm.D1, orm.D1Batch(func(ctx context.Context, list []orm.BatchStatement) error {
		tx, err := pool.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		for _, s := range list {
			if _, err := tx.ExecContext(ctx, s.SQL, s.Args...); err != nil {
				return d1Error(err)
			}
		}
		return tx.Commit()
	}))
}

func TestMigrationsFitTheModels(t *testing.T) {
	if err := orm.Check(context.Background(), open(t), Item{}, Order{}); err != nil {
		t.Error(err)
	}
}

func ask(t *testing.T, app *goichi.App, key, method, path, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", key)
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	got, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(got)
}

func TestStock(t *testing.T) {
	app := goichi.New()
	routes(app.Router, open(t), "secret")
	for _, c := range []struct {
		key, method, path, body string
		code                    int
		want                    string
	}{
		{"", "GET", "/items", "", 200, `"total":0`},
		{"", "POST", "/items", `{"code":"tea","name":"Tea","price":4000,"left":5}`, 401, ""},
		{"wrong", "GET", "/orders", "", 401, ""},
		{"secret", "POST", "/items", `{"code":"tea","name":"Tea","price":4000,"left":5}`, 201, `"left":5`},
		{"secret", "POST", "/items", `{"code":"coffee","name":"กาแฟ 100%","price":5500,"left":2}`, 201, ""},
		{"secret", "POST", "/items", `{"code":"tea","name":"Tea","price":1,"left":1}`, 409, "already"},
		{"secret", "POST", "/items", `{"code":"a b","name":"x","price":1}`, 422, "code"},
		{"secret", "POST", "/items", `{"code":"x","name":"x","price":0}`, 422, "price"},
		{"", "GET", "/items?q=100%25", "", 200, `"total":1`},
		{"", "GET", "/items?q=%E0%B8%81%E0%B8%B2", "", 200, `"code":"coffee"`},
		{"", "GET", "/items?sort=-price", "", 200, `[{"code":"coffee"`},
		{"", "GET", "/items?sort=left;drop", "", 400, "cannot sort"},
		{"secret", "POST", "/orders", `{"item":"tea","count":3}`, 201, `"total":12000`},
		{"secret", "POST", "/orders", `{"item":"tea","count":3}`, 409, "not enough"},
		{"secret", "POST", "/orders", `{"item":"gold","count":1}`, 404, ""},
		{"secret", "POST", "/orders", `{"item":"tea","count":-3}`, 422, "count"},
		{"", "GET", "/items?q=Tea", "", 200, `"left":2`},
	} {
		code, body := ask(t, app, c.key, c.method, c.path, c.body)
		if code != c.code || !strings.Contains(body, c.want) {
			t.Errorf("%s %s %s with key %q: %d %s, want %d %s", c.method, c.path, c.body, c.key, code, body, c.code, c.want)
		}
	}
	if _, body := ask(t, app, "secret", "GET", "/orders", ""); strings.Count(body, `"id"`) != 1 {
		t.Errorf("an order that was refused is written: %s", body)
	}
}

// TestOrdersDoNotOversell sends more orders at once than there are items.
func TestOrdersDoNotOversell(t *testing.T) {
	app := goichi.New()
	routes(app.Router, open(t), "secret")
	if code, body := ask(t, app, "secret", "POST", "/items", `{"code":"cake","name":"Cake","price":8500,"left":7}`); code != 201 {
		t.Fatal(code, body)
	}
	var all sync.WaitGroup
	var mu sync.Mutex
	codes := map[int]int{}
	for range 20 {
		all.Go(func() {
			code, _ := ask(t, app, "secret", "POST", "/orders", `{"item":"cake","count":1}`)
			mu.Lock()
			codes[code]++
			mu.Unlock()
		})
	}
	all.Wait()
	if codes[201] != 7 || codes[409] != 13 {
		t.Errorf("answers %v, want 7 times 201 and 13 times 409", codes)
	}
	if _, body := ask(t, app, "", "GET", "/items?q=Cake", ""); !strings.Contains(body, `"left":0`) {
		t.Error(body)
	}
}
