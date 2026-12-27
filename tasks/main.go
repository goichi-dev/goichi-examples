// The tasks example is a to-do API on goichi and goichi-orm that keeps its
// data in a SQLite file, so it runs without a database server.
package main

import (
	"cmp"
	"context"
	"log"
	"os"

	"github.com/goichi-dev/goichi"
	orm "github.com/goichi-dev/goichi-orm"
	"github.com/goichi-dev/goichi/middleware"
	_ "modernc.org/sqlite"
)

func main() {
	ctx := context.Background()
	db, err := open(ctx, cmp.Or(os.Getenv("DB_FILE"), "tasks.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	app, err := newApp(ctx, db)
	if err != nil {
		log.Fatal(err)
	}
	addr := cmp.Or(os.Getenv("ADDR"), "127.0.0.1:8080")
	log.Printf("tasks example -> http://%s/tasks", addr)
	if err := app.ListenGraceful(addr); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}

func open(ctx context.Context, file string) (*orm.DB, error) {
	return orm.Open(
		ctx,
		"sqlite",
		"file:"+file+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		orm.SQLite,
	)
}

// newApp makes the table when it is missing and returns the app that serves it.
func newApp(ctx context.Context, db *orm.DB) (*goichi.App, error) {
	if err := orm.AutoMigrate(ctx, db, Task{}); err != nil {
		return nil, err
	}

	app := goichi.New(goichi.Config{Server: goichi.ServerConfig{AppName: "TasksExample"}})
	app.Use(middleware.Logger())
	app.Use(middleware.Recover())
	app.Use(dbErrors)

	t := &tasks{db: db}
	app.GET("/tasks", t.list)
	app.POST("/tasks", t.add)
	app.GET("/tasks/next", t.next)
	app.GET("/tasks/:id", t.get)
	app.PATCH("/tasks/:id", t.change)
	app.DELETE("/tasks/:id", t.remove)
	app.GET("/lists", t.lists)
	app.POST("/lists/:list/finish", t.finish)
	app.DELETE("/lists/:list/done", t.clear)
	return app, nil
}
