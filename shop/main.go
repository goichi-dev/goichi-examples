// The shop example is a REST API on goichi and goichi-orm with Postgres.
package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"os"
	"time"

	"github.com/goichi-dev/goichi"
	orm "github.com/goichi-dev/goichi-orm"
	"github.com/goichi-dev/goichi/middleware"
	_ "github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations/*.sql
var files embed.FS

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("set DATABASE_URL, such as postgres://postgres:dev@127.0.0.1:5432/postgres?sslmode=disable")
	}
	ctx := context.Background()
	db, err := open(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	app, err := newApp(ctx, db)
	if err != nil {
		log.Fatal(err)
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	log.Printf("shop example -> http://%s/products", addr)
	if err := app.ListenGraceful(addr); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}

func open(ctx context.Context, dsn string) (*orm.DB, error) {
	return orm.Open(
		ctx,
		"pgx",
		dsn,
		orm.Postgres,
		orm.Pool(orm.PoolConfig{
			MaxOpen:     20,
			MaxIdleTime: 5 * time.Minute,
		}),
		orm.OnQuery(func(q orm.Query) {
			if q.Duration > 200*time.Millisecond {
				log.Printf("slow query, %s: %s", q.Duration, q.SQL)
			}
		}),
		orm.OnRepeat(10, func(r orm.Repeat) {
			log.Printf("ran %d times in one request: %s", r.Count, r.SQL)
		}),
	)
}

// newApp brings the database up to date and returns the app that serves it.
func newApp(ctx context.Context, db *orm.DB) (*goichi.App, error) {
	migrations, err := fs.Sub(files, "migrations")
	if err != nil {
		return nil, err
	}
	applied, err := orm.Migrate(ctx, db, migrations)
	if err != nil {
		return nil, err
	}
	for _, m := range applied {
		log.Printf("applied migration %d %s", m.Version, m.Name)
	}
	if err := orm.Check(ctx, db, Member{}, Product{}, Order{}, OrderItem{}); err != nil {
		return nil, err
	}

	app := goichi.New(goichi.Config{Server: goichi.ServerConfig{AppName: "ShopExample"}})
	app.Use(middleware.Logger())
	app.Use(middleware.Recover())

	s := &shop{db: db, reports: orm.New(db.Querier(), orm.Postgres, orm.ReadOnly())}
	app.GET("/products", s.listProducts, dbErrors)

	// Two demo users; a real app checks a JWT or a session here.
	api := app.Group("", middleware.BasicAuth(middleware.BasicAuthConfig{
		Users: map[string]string{"ann": "password", "bob": "password"},
	}), asUser, dbErrors)
	api.GET("/members", s.listMembers)
	api.POST("/members", s.addMember)
	api.GET("/members/:id", s.getMember)
	api.PATCH("/members/:id", s.changeMember)
	api.DELETE("/members/:id", s.deleteMember)
	api.GET("/members/:id/orders", s.memberOrders)
	api.POST("/orders", s.addOrder)
	api.POST("/products/:code/restock", s.restockProduct)
	api.GET("/reports/sales", s.salesReport)
	api.GET("/reports/members", s.bestMembers)
	return app, nil
}
