package main

import (
	"context"
	"io"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/goichi-dev/goichi"
)

func TestTasks(t *testing.T) {
	db, err := open(context.Background(), filepath.ToSlash(filepath.Join(t.TempDir(), "tasks.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app, err := newApp(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}

	steps := []struct {
		method, path, body string
		status             int
		contains           string
	}{
		{"GET", "/tasks", "", 200, `"total":0`},
		{"GET", "/tasks/next", "", 404, ""},
		{"POST", "/tasks", `{"title":"Buy milk","list":"home","due_on":"2020-01-31"}`, 201, `"priority":2,"done":false,"due_on":"2020-01-31"`},
		{"POST", "/tasks", `{"title":"ซื้อไข่ 100%","list":"home","priority":1}`, 201, `"id":2`},
		{"POST", "/tasks", `{"title":"Write report","list":"work","priority":3,"due_on":"2999-12-31"}`, 201, `"id":3`},
		{"POST", "/tasks", `{"title":"x","list":"home","priority":9}`, 422, "priority"},
		{"POST", "/tasks", `{"list":"home"}`, 422, "title"},
		{"POST", "/tasks", `{"title":"x","list":"home","due_on":"2026-02-30"}`, 400, ""},
		{"GET", "/tasks/next", "", 200, `"id":2`},
		{"GET", "/tasks?list=home", "", 200, `"total":2`},
		{"GET", "/tasks?q=%25", "", 200, `"total":1`},
		{"GET", "/tasks?q=%E0%B9%84%E0%B8%82%E0%B9%88", "", 200, `"total":1`},
		{"GET", "/tasks?late=1", "", 200, `"total":1`},
		{"GET", "/tasks?sort=-priority", "", 200, `[{"id":3,`},
		{"GET", "/tasks?sort=title;drop", "", 400, "cannot sort"},
		{"GET", "/tasks?list=home'%20OR%201=1--", "", 200, `"total":0`},
		{"GET", "/tasks?page=9223372036854775807", "", 200, `"items":[]`},
		{"GET", "/tasks?q=%00", "", 400, "cannot take"},
		{"GET", "/tasks?list=%FF", "", 200, `"total":0`},
		{"GET", "/tasks?page=9", "", 200, `"total":3`},
		{"PATCH", "/tasks/1", `{"done":true}`, 200, `"title":"Buy milk","list":"home","priority":2,"done":true`},
		{"PATCH", "/tasks/1", `{"done":false,"title":"Buy oat milk"}`, 200, `"title":"Buy oat milk","list":"home","priority":2,"done":false`},
		{"PATCH", "/tasks/1", `{"title":""}`, 422, "title"},
		{"PATCH", "/tasks/1", `{}`, 400, "nothing to change"},
		{"PATCH", "/tasks/99", `{"done":true}`, 404, ""},
		{"GET", "/tasks/abc", "", 404, ""},
		{"GET", "/lists", "", 200, `[{"list":"home","open":2,"done":0,"due_on":"2020-01-31"},{"list":"work","open":1,"done":0,"due_on":"2999-12-31"}]`},
		{"POST", "/lists/home/finish", "", 200, `"finished":2`},
		{"GET", "/lists", "", 200, `{"list":"home","open":0,"done":2,"due_on":null}`},
		{"POST", "/lists/home/finish", "", 200, `"finished":0`},
		{"GET", "/tasks?open=1", "", 200, `"total":1`},
		{"DELETE", "/lists/home/done", "", 200, `"removed":2`},
		{"DELETE", "/lists/work/done", "", 200, `"removed":0`},
		{"DELETE", "/tasks/3", "", 204, ""},
		{"DELETE", "/tasks/3", "", 404, ""},
	}
	for _, s := range steps {
		status, body := call(t, app, s.method, s.path, s.body)
		if status != s.status || !strings.Contains(body, s.contains) {
			t.Errorf("%s %s %s: %d %s, want %d with %q", s.method, s.path, s.body, status, body, s.status, s.contains)
		}
	}

	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if status, body := call(t, app, "POST", "/tasks", `{"title":"t","list":"many"}`); status != 201 {
				t.Errorf("%d %s", status, body)
			}
		})
	}
	wg.Wait()
	if _, body := call(t, app, "GET", "/tasks?list=many", ""); !strings.Contains(body, `"total":20`) {
		t.Errorf("20 clients added: %s", body)
	}
	if _, err := newApp(context.Background(), db); err != nil {
		t.Errorf("a second start: %v", err)
	}
}

func call(t *testing.T, app *goichi.App, method, path, body string) (int, string) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := app.Test(req)
	if err != nil {
		t.Error(err)
		return 0, ""
	}
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}
