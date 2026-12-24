package main

import (
	"context"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/goichi-dev/goichi"
)

// TestShop needs an empty database of its own in SHOP_TEST_DATABASE_URL: it
// drops the tables of the example before it starts.
func TestShop(t *testing.T) {
	dsn := os.Getenv("SHOP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SHOP_TEST_DATABASE_URL is not set")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("DROP TABLE IF EXISTS order_items, orders, products, members, goichi_orm_migrations"); err != nil {
		t.Fatal(err)
	}
	app, err := newApp(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}

	steps := []struct {
		user, method, path, body string
		status                   int
		contains                 string
	}{
		{"", "GET", "/products", "", 200, `"code":"cake"`},
		{"", "GET", "/members", "", 401, ""},
		{"ann", "POST", "/members", `{"email":"dao@example.com","name":"Dao","birthday":"1990-02-28"}`, 201, `"created_by":"ann"`},
		{"ann", "POST", "/members", `{"email":"DAO@example.com","name":"Dao 2"}`, 409, "registered already"},
		{"ann", "POST", "/members", `{"email":"nan@example.com","name":"น่าน ใจดี","created_by":"admin"}`, 201, `"created_by":"ann","updated_by":"ann","email":"nan@example.com","name":"น่าน ใจดี"`},
		{"ann", "POST", "/members", `{"email":"x@example.com","name":"X","birthday":"1990-02-30"}`, 400, ""},
		{"ann", "POST", "/members", `{"email":"x"}`, 422, ""},
		{"ann", "GET", "/members?name=da&sort=-created_at", "", 200, `"total":1`},
		{"ann", "GET", "/members?name=%25", "", 200, `"total":0`},
		{"ann", "GET", "/members?sort=password", "", 400, "cannot sort"},
		{"ann", "GET", "/members/1", "", 200, `"birthday":"1990-02-28"`},
		{"ann", "GET", "/members/99", "", 404, ""},
		{"ann", "GET", "/members/0", "", 404, ""},
		{"ann", "GET", "/members/abc", "", 404, ""},
		{"bob", "PATCH", "/members/1", `{"name":"Dao D.","version":1}`, 200, `"updated_by":"bob"`},
		{"ann", "PATCH", "/members/1", `{"name":"Dao X.","version":1}`, 409, "someone changed it"},
		{"ann", "PATCH", "/members/1", `{"name":"Dao"}`, 422, "version"},
		{"ann", "POST", "/orders", `{"member_id":1,"items":[{"product":"tea","quantity":2},{"product":"cake","quantity":1}]}`, 201, `"total":15500`},
		{"ann", "POST", "/orders", `{"member_id":1,"items":[{"product":"tea","quantity":1},{"product":"cake","quantity":9}]}`, 409, "only 2 of Coconut cake left"},
		{"ann", "POST", "/orders", `{"member_id":99,"items":[{"product":"tea","quantity":1}]}`, 409, "no such member"},
		{"ann", "POST", "/orders", `{"member_id":1,"items":[{"product":"gold","quantity":1}]}`, 404, ""},
		{"", "GET", "/products", "", 200, `"price":4500,"stock":98`},
		{"ann", "GET", "/members/1/orders", "", 200, `"product":"cake","quantity":1`},
		{"ann", "GET", "/members/3/orders", "", 200, "[]"},
		{"", "GET", "/products?tag=dessert", "", 200, `[{"code":"cake","name":"Coconut cake","price":6500,"stock":2,"tags":["dessert"]}]`},
		{"", "GET", "/products?tag=drink", "", 200, `"tags":["drink"]`},
		{"", "GET", "/products?tag=none", "", 200, "[]"},
		{"ann", "GET", "/reports/sales", "", 200, `[{"code":"tea","name":"Thai tea","revenue":9000,"sold":2},{"code":"cake","name":"Coconut cake","revenue":6500,"sold":1},{"code":"coffee","name":"Iced coffee","revenue":0,"sold":0}]`},
		{"ann", "GET", "/reports/members", "", 200, `[{"member_id":1,"orders":1,"spent":15500,"last":"`},
		{"ann", "GET", "/reports/members?orders=2", "", 200, "[]"},
		{"ann", "GET", "/members?page=9223372036854775807", "", 200, `"items":[]`},
		{"ann", "GET", "/members?name=%00", "", 400, "cannot take"},
		{"ann", "GET", "/members?name=%FF", "", 400, "cannot take"},
		{"", "GET", "/products?tag=%00", "", 400, "cannot take"},
		{"ann", "GET", "/members?page=9", "", 200, `"total":2`},
		{"ann", "GET", "/members?email=DAO@example.com", "", 200, `"total":1`},
		{"ann", "POST", "/products/coffee/restock", `{"add":5}`, 200, `"stock":105`},
		{"ann", "POST", "/products/coffee/restock", `{"add":0}`, 422, ""},
		{"ann", "POST", "/products/gold/restock", `{"add":5}`, 404, ""},
		{"ann", "DELETE", "/members/1?version=2", "", 409, "has orders"},
		{"ann", "PATCH", "/members/1", `{"version":2}`, 422, "nothing to change"},
		{"ann", "DELETE", "/members/3", "", 409, "someone changed it"},
		{"ann", "DELETE", "/members/3?version=9", "", 409, "someone changed it"},
		{"ann", "DELETE", "/members/3?version=1", "", 204, ""},
	}
	for _, s := range steps {
		status, body := call(t, app, s.user, s.method, s.path, s.body)
		if status != s.status || !strings.Contains(body, s.contains) {
			t.Errorf("%s %s %s: %d %s, want %d with %q", s.method, s.path, s.body, status, body, s.status, s.contains)
		}
	}

	var sold atomic.Int64
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			status, _ := call(t, app, "bob", "POST", "/orders", `{"member_id":1,"items":[{"product":"cake","quantity":1}]}`)
			if status == 201 {
				sold.Add(1)
			}
		})
	}
	wg.Wait()
	if sold.Load() != 2 {
		t.Errorf("10 clients bought %d of the last 2 cakes", sold.Load())
	}
}

func call(t *testing.T, app *goichi.App, user, method, path, body string) (int, string) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if user != "" {
		req.SetBasicAuth(user, "password")
	}
	res, err := app.Test(req)
	if err != nil {
		t.Error(err)
		return 0, ""
	}
	if res.StatusCode == http.StatusInternalServerError {
		t.Errorf("%s %s answered 500", method, path)
	}
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}
