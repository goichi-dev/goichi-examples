//go:build js && wasm

// A small shop on Cloudflare D1. main runs once for each program and a Worker
// starts many, so it only opens the database, adds the routes and serves.
package main

import (
	"context"

	orm "github.com/goichi-dev/goichi-orm"
	"github.com/goichi-dev/goichi-orm/d1js"
	"github.com/goichi-dev/goichi/workers"
	_ "github.com/syumai/workers-go/cloudflare/d1"
)

func main() {
	key := workers.Env("API_KEY")
	if !key.Truthy() {
		panic("set API_KEY: in .dev.vars for wrangler dev, with wrangler secret put for the real one")
	}
	db, err := orm.Open(context.Background(), "d1", "DB", orm.D1, orm.D1Batch(d1js.Batch(workers.Env("DB"))))
	if err != nil {
		panic(err)
	}
	r := workers.NewRouter()
	routes(r, db, key.String())
	workers.Serve(r)
}
