//go:build js && wasm

// A price API as a Cloudflare Worker. main runs once for each program and a
// Worker starts many, so keep it short: read the settings, add the routes, serve.
package main

import "github.com/goichi-dev/goichi/workers"

func main() {
	key := workers.Env("API_KEY")
	if !key.Truthy() {
		panic("set API_KEY: in .dev.vars for wrangler dev, with wrangler secret put for the real one")
	}
	r := workers.NewRouter()
	routes(r, key.String())
	workers.Serve(r)
}
