# Goichi examples

Runnable examples for [Goichi](https://github.com/goichi-dev/goichi) — one per protocol,
plus a combined server that starts all of them on a single multiplexed port.

## Layout

```
goichi-examples/
├── internal/     shared DTOs and the demo token issuer
├── rest/         routing, binding, validation, OpenAPI docs, JWT groups
├── typed/        typed handlers and an OpenAPI 3.1 document built from their types
├── websocket/    echo + broadcast over ws://
├── graphql/      GraphQL endpoint and playground
├── grpc/         classic gRPC and ConnectRPC on one port
├── mqtt/         embedded MQTT broker, publish from REST
├── mcp/          MCP tools, resources and prompts for AI agents
├── proxy/        reverse proxy: HTTP load balancing, WebSocket and TCP/database
├── nethttp/      net/http handlers on goichi routes, behind goichi middleware
├── autotls/      HTTPS with certificates from Let's Encrypt, renewed by themselves
├── pubsub/       chat rooms over SSE with pubsub, across instances with Redis
├── orders/       Idempotency-Key retries, a shared cache and signed webhooks
├── requestlog/   a record of every request in MongoDB, with secrets masked
├── shop/         a REST API on Postgres with goichi-orm (its own module)
├── tasks/        a to-do API on SQLite with goichi-orm, no server needed (its own module)
├── worker/       a small API as a Cloudflare Worker (its own module)
├── worker-d1/    a Worker with a database: stock and orders on Cloudflare D1 (its own module)
├── web/          a browser app: cookies, forms and uploads, SSE, metrics, CSRF
├── full/         every protocol above in one process
├── rust-worker/  a small shop on Cloudflare in Rust: D1, R2, a queue, a live board and Web Push
└── rust/         the same ideas in goichi-rs, the Rust framework (see [Rust](#rust))
```

## Requirements

Go 1.27.5 or later. The examples build against a published version of the
framework, so cloning this repo is enough:

```bash
git clone https://github.com/goichi-dev/goichi-examples
cd goichi-examples
go run ./rest
```

To try the examples against unreleased framework changes, add a `replace`
pointing at a local checkout:

```
replace github.com/goichi-dev/goichi => ../goichi
```

Keep that local: CI rejects a committed `replace`, because the examples have to
compile for anyone who just runs `go get`.

## Running

```bash
go run ./rest
go run ./typed
go run ./websocket
go run ./graphql
go run ./grpc
go run ./mqtt
go run ./mcp
go run ./proxy
go run ./pubsub
go run ./orders
go run ./requestlog
go run ./web
go run ./full
```

`requestlog` needs a MongoDB: see [Request log: MongoDB](#request-log-mongodb).
`shop` needs a database: see [Shop: Postgres with goichi-orm](#shop-postgres-with-goichi-orm).
`tasks` is a module of its own and needs none: `cd tasks && go run .`.
`worker` and `worker-d1` run in wrangler: see [Worker: goichi on Cloudflare](#worker-goichi-on-cloudflare)
and [Worker with D1](#worker-with-d1-goichi-orm-on-cloudflare), and `rust-worker`, the one to start from:
[Shop: goichi-rs on Cloudflare](#shop-goichi-rs-on-cloudflare).

Every example listens on `127.0.0.1:8080`, so run one at a time.

## What each example serves

| Example | Endpoints | Try it |
|---|---|---|
| `rest` | `/docs`, `/health`, `/login`, `/api/v1/todos` | `curl -X POST 127.0.0.1:8080/login -H 'Content-Type: application/json' -d '{"username":"admin","password":"password"}'` |
| `typed` | `/docs`, `/swagger`, `/books`, `/books/:id`, `/books/:id/citation`, `/authors/*` | `curl -X POST 127.0.0.1:8080/books -H 'Content-Type: application/json' -d '{"title":"Go","author":"Ann","year":2020}'` |
| `websocket` | `ws://127.0.0.1:8080/ws`, `ws://127.0.0.1:8080/rooms/:room`, `POST /broadcast`, `GET /clients` | connect a WS client, then `curl -X POST 127.0.0.1:8080/broadcast -d 'hi'` |
| `graphql` | `/graphql`, `/graphql/playground` | `curl -X POST 127.0.0.1:8080/graphql -H 'Content-Type: application/json' -d '{"query":"{ping}"}'` |
| `grpc` | gRPC + ConnectRPC on `:8080` | `grpcurl -plaintext 127.0.0.1:8080 list` |
| `mqtt` | broker on `:1883`, `POST /publish`, `GET /mqtt/stats` | `mosquitto_sub -h 127.0.0.1 -t 'sensors/#' -v` |
| `mcp` | Streamable HTTP at `/mcp`, JSON-RPC on `tcp://127.0.0.1:8085`, `GET /mcp/tools` | `claude mcp add --transport http goichi http://127.0.0.1:8080/mcp` |
| `proxy` | `/single`, `/balanced`, `/failover`, `/tenant`, `/ws`, `/proxy/stats`; TCP on `:9300` | `curl 127.0.0.1:8080/balanced/x` twice and watch the backend change |
| `nethttp` | `/hello/:name`, `/files/*`, `POST /login`, `POST /reports` (JWT) | `curl 127.0.0.1:8080/hello/world` |
| `autotls` | `https://<your name>/` on `:443`, redirects on `:80` | see [HTTPS from Let's Encrypt](#https-from-lets-encrypt) |
| `pubsub` | `/`, `/rooms/:room/events` (SSE), `POST /rooms/:room` | open `http://127.0.0.1:8080/` in two tabs; see [Pub/sub across instances](#pubsub-across-instances) |
| `orders` | `GET /products` (cached), `POST /orders` (Idempotency-Key), `GET /orders/:id`, `POST /webhooks/payments` (signed) | see [Orders: retries, cache and webhooks](#orders-retries-cache-and-webhooks) |
| `requestlog` | `POST /login`, `GET /calls` (the last records, `?path=`), `/readyz` | see [Request log: MongoDB](#request-log-mongodb) |
| `shop` | `GET /products`, `/members` (search, sort, `POST`, `PATCH`, `DELETE`), `POST /orders`, `GET /members/:id/orders`, `/reports/sales`, `/reports/members` | see [Shop: Postgres with goichi-orm](#shop-postgres-with-goichi-orm) |
| `tasks` | `/tasks` (search, sort, `POST`, `PATCH`, `DELETE`), `GET /tasks/next`, `GET /lists`, `POST /lists/:list/finish`, `DELETE /lists/:list/done` | see [Tasks: SQLite with goichi-orm](#tasks-sqlite-with-goichi-orm) |
| `web` | `/`, `POST /login`, `/me`, `POST /logout`, `POST /upload`, `/files/:id`, `/events`, `/slow`, `/whoami`, `/metrics`, `/admin/stats`, `/debug/pprof/` | open `http://127.0.0.1:8080/` in a browser |
| `full` | all of the above; MCP on `:8085` | `curl 127.0.0.1:8080/docs` |

## HTTPS from Let's Encrypt

The `autotls` example needs a machine the internet reaches on port 443, and DNS
names that point at it. It does not listen on `127.0.0.1:8080`:

```bash
AUTOTLS_HOSTS=example.com,www.example.com AUTOTLS_EMAIL=ops@example.com go run ./autotls
curl https://example.com/ --insecure    # staging certificates are not trusted
AUTOTLS_PRODUCTION=1 AUTOTLS_HOSTS=example.com go run ./autotls
```

It uses Let's Encrypt's staging CA until `AUTOTLS_PRODUCTION=1`, keeps the
account and certificates in `./certs` (`AUTOTLS_CACHE`), and answers on port 80
too, for the HTTP-01 challenge and a redirect to https. Running it accepts the
CA's terms of service.

## Pub/sub across instances

The `pubsub` example is a chat page: each room is a topic, the page reads it
over SSE and posts to it. Alone it delivers within one process. With Redis,
every instance sees the messages of the others:

```bash
REDIS_ADDR=127.0.0.1:6379 go run ./pubsub
REDIS_ADDR=127.0.0.1:6379 ADDR=127.0.0.1:8081 go run ./pubsub
curl -N 127.0.0.1:8081/rooms/lobby/events &
curl 127.0.0.1:8080/rooms/lobby -H 'Content-Type: application/json' -d '{"name":"ann","text":"hi"}'
```

Each message names the instance it was posted to. A client that falls 64
messages behind is ended and reconnects; room names are checked before they
become topics.

## Orders: retries, cache and webhooks

The `orders` example puts `Idempotency`, `Cache` and `Webhook` on a small shop:

```bash
go run ./orders

# the menu comes from the cache for 30 s: generated_at stays, X-Cache: HIT
curl -i 127.0.0.1:8080/products

# an order needs an Idempotency-Key; the same request again replays the answer
curl -i 127.0.0.1:8080/orders -H 'Idempotency-Key: "order-1"' -H 'Content-Type: application/json' -d '{"product":"tea","quantity":2}'
curl -i 127.0.0.1:8080/orders -H 'Idempotency-Key: "order-1"' -H 'Content-Type: application/json' -d '{"product":"tea","quantity":2}'

# the payment webhook needs a Standard Webhooks signature; -sign prints one
eval curl -i 127.0.0.1:8080/webhooks/payments $(go run ./orders -sign '{"type":"payment.succeeded","order_id":1}')
```

The key replays the first answer (`Idempotent-Replayed: true`); the same key on
another request gets 422. An unsigned or changed webhook gets 401, and a
delivery sent twice is processed once. With `REDIS_ADDR` set, the cache and the
keys live in Redis, so instances started with different `ADDR` share them.
`WEBHOOK_SECRET` replaces the development secret.

## Request log: MongoDB

The `requestlog` example keeps a record of every request in MongoDB 4.4 or later, behind the answers:

```bash
docker run --rm -p 127.0.0.1:27017:27017 mongo:8
MONGO_URI=mongodb://127.0.0.1:27017 go run ./requestlog

curl 127.0.0.1:8080/login -H 'Content-Type: application/json' -d '{"user":"ann","password":"hunter2"}'
curl '127.0.0.1:8080/nothing?token=abc'
curl 127.0.0.1:8080/calls          # a second later: the password and the token are "***"
```

Stop MongoDB and go on calling: the answers do not wait, and the records go in once it is back. `/calls` shows how many wait
or were dropped in `stats`. MongoDB deletes records after a week (`KeepFor`). Bodies are personal data: leave `Bodies` off
unless you need them. The Rust example `request_log` writes the same documents.

## Shop: Postgres with goichi-orm

The `shop` example is a small REST API that keeps its data in Postgres through
[goichi-orm](https://github.com/goichi-dev/goichi-orm). It is a module of its own
because goichi-orm needs Go 1.27. Give it an empty database:

```bash
docker run -d --name shop-db -p 127.0.0.1:5432:5432 -e POSTGRES_PASSWORD=dev postgres:17-alpine
cd shop
DATABASE_URL='postgres://postgres:dev@127.0.0.1:5432/postgres?sslmode=disable' go run .

api() { curl -s -u ann:password -H 'Content-Type: application/json' "$@"; }
api 127.0.0.1:8080/members -d '{"email":"dao@example.com","name":"Dao"}'
api '127.0.0.1:8080/members?name=da&sort=-created_at'

# the version read comes back with the change; the second of these gets 409
api -X PATCH 127.0.0.1:8080/members/1 -d '{"name":"Dao D.","version":1}'
api -X PATCH 127.0.0.1:8080/members/1 -d '{"name":"Dao X.","version":1}'

# an order takes the stock, or changes nothing
api 127.0.0.1:8080/orders -d '{"member_id":1,"items":[{"product":"tea","quantity":2},{"product":"cake","quantity":1}]}'
api 127.0.0.1:8080/members/1/orders

# stock added in the database itself, products by a tag kept as JSON, a report
api 127.0.0.1:8080/products/coffee/restock -d '{"add":5}'
curl -s '127.0.0.1:8080/products?tag=drink'
api 127.0.0.1:8080/reports/sales
api '127.0.0.1:8080/reports/members?orders=2'               # who spent the most
```

| File | Shows |
|---|---|
| `main.go` | migrations from `embed.FS` and a check of the structs against the tables at startup, slow queries and queries in a loop in the log |
| `models.go` | `orm.Model`, a version column, an index on `LOWER(email)`, a plain index, a field kept as JSON |
| `handlers.go` | search, sort and pages from a request with `db.From`, who changed a row, database errors as 400, 404 and 409 in one place, rows locked with `ForUpdate` before the stock is taken, a transaction that is run again after a deadlock, orders and their items in two queries, `orm.Expr` to add to the stock in SQL, totals per member with `GroupBy`, `Having` and `Select`, a report with a `JOIN` written in SQL and read into maps, both through a handle made with `orm.ReadOnly()` |
| `shop_test.go` | the API tested against a real database with `app.Test` |

The user and password are for the demo. The test drops the example's tables, so
it runs only with a database of its own in `SHOP_TEST_DATABASE_URL`.

## Tasks: SQLite with goichi-orm

The `tasks` example is the smallest way into
[goichi-orm](https://github.com/goichi-dev/goichi-orm): a to-do API in a SQLite file,
with every query written in Go through `db.From` and no database to start.

```bash
cd tasks
go run .

api() { curl -s -H 'Content-Type: application/json' "$@"; }
api 127.0.0.1:8080/tasks -d '{"title":"Buy milk","list":"home","due_on":"2026-01-31"}'
api 127.0.0.1:8080/tasks -d '{"title":"Pay rent","list":"home","priority":1}'
api '127.0.0.1:8080/tasks?list=home&q=milk&sort=-due_on'   # any of these, or none
api 127.0.0.1:8080/tasks/next                              # the most urgent
api -X PATCH 127.0.0.1:8080/tasks/1 -d '{"done":true}'     # this field only
api 127.0.0.1:8080/lists                                   # open and done, for every list
api -X POST 127.0.0.1:8080/lists/home/finish               # all of a list
api -X DELETE 127.0.0.1:8080/lists/home/done
```

| File | Shows |
|---|---|
| `main.go` | the DSN SQLite needs, `orm.AutoMigrate` for a table that grows with its struct |
| `models.go` | a struct with a size, an index and a list of allowed values |
| `handlers.go` | conditions added only when the client asks for them, a sort from a list of allowed columns, a page and its total, `First`, `Find`, `Insert`, counts per list with `GroupBy`, and changing or deleting many rows |
| `tasks_test.go` | the API tested against a file of its own with `app.Test` |

The data is in `tasks.db`; `DB_FILE` names another file. `q = q.Eq(...)` returns a new
query, and `go tool ormvet ./...` finds the places where the result was not kept.

## Shop: goichi-rs on Cloudflare

The `rust-worker` example is a small shop that runs on Cloudflare alone. Visitors order, the staff see each order at once on
a live board, and their browsers get a notification while the board is closed. It uses D1 for the orders, R2 for the photos,
a Durable Object for the board, a queue for the notifications, a cron run that forgets old orders and rate limits. All of it
runs on your machine too, without an account:

```bash
rustup target add wasm32-unknown-unknown
cargo install worker-build --version 0.10.0 --locked
cd rust-worker
cat > .dev.vars <<END
STAFF_KEY=dev-key
JWT_SECRET=$(openssl rand -hex 32)
VAPID_PRIVATE_KEY=$(openssl rand -base64 32 | tr '+/' '-_')
END
npx wrangler d1 migrations apply DB --local
npx wrangler dev
```

Open `http://localhost:8787/board`, sign in with `dev-key`, and order at `http://localhost:8787/` in another window. The button
on the board turns on notifications, which come through the push service of your browser. A photo for a dish:

```bash
curl -c jar -X POST localhost:8787/api/login -H 'X-API-Key: dev-key'
curl -b jar -X PUT localhost:8787/api/staff/dishes/padthai/photo -H 'Content-Type: image/jpeg' --data-binary @padthai.jpg
```

| File | Shows |
|---|---|
| `src/lib.rs` | the routes, and the events of a Worker: requests, queue and cron |
| `src/shop.rs` | queries to D1, a photo from R2, an order that goes to the board and into the queue |
| `src/staff.rs` | a login with a token in a cookie, the WebSocket of the board, an upload to R2 |
| `src/push.rs` | Web Push from a queue, and subscriptions that have ended |
| `public/` | the pages, plain HTML and JavaScript |

To put it on your account: `npx wrangler d1 create goichi-shop` and write the id it prints into `wrangler.toml`,
`npx wrangler r2 bucket create goichi-shop-photos`, `npx wrangler queues create goichi-shop-news`,
`npx wrangler d1 migrations apply DB --remote`, `npx wrangler secret put` for each of the three keys with keys of its own, then
`npx wrangler deploy`. The program is about 360 KB gzipped, where the free plan takes 3 MB.

## Worker: goichi on Cloudflare

The `worker` example is a price list and a quote behind an API key, compiled to
WebAssembly and run as a Cloudflare Worker. It needs Node 22 or later for wrangler, and
no account to try it: `wrangler dev` runs everything on your machine.

Starting a Go program takes more CPU than the free plan of Cloudflare allows for a request. For a new Worker look at
[goichi-rs](https://github.com/goichi-dev/goichi-rs/blob/master/docs/workers.md) first, which stays within it.

```bash
cd worker
echo 'API_KEY=dev-key' > .dev.vars
npx wrangler dev            # builds with `go run ./pack`; start it again after a change

curl 127.0.0.1:8787/
curl -N 127.0.0.1:8787/countdown
curl 127.0.0.1:8787/quotes -H 'X-API-Key: dev-key' -H 'Content-Type: application/json' \
  -d '{"lines":[{"item":"tea","count":2}]}'
```

`npx wrangler secret put API_KEY` and `npx wrangler deploy` put it on your account.

| File | Shows |
|---|---|
| `main.go` | a setting read with `workers.Env`, a router without a server, `workers.Serve` |
| `routes.go` | the routes, which are those of any goichi app: `Bind`, `KeyAuth`, events with `SSE` |
| `routes_test.go` | the same routes tested with `app.Test`, without wrangler |
| `pack/main.go` | the build: the program, `worker.mjs` and the `wasm_exec.js` of your Go version |

Requests that overlap run in programs of their own, so nothing in memory is sure to last and
a rate limit or a session needs a store outside. Starting a program took 12 to 42 ms of CPU on
Cloudflare and an answer from one that runs already 1 to 3, where the free plan allows 10 per request. The program is about 2.6 MB gzipped; the free plan takes 3.

## Worker with D1: goichi-orm on Cloudflare

The `worker-d1` example keeps a stock and its orders in D1, the SQLite database of
Cloudflare. An order takes the items off the shelf and is written, or neither happens, however many
arrive at once. Nothing here needs an account: wrangler has a D1 of its own on your machine.

```bash
cd worker-d1
echo 'API_KEY=dev-key' > .dev.vars
npx wrangler d1 migrations apply DB --local
npx wrangler dev

api() { curl -H 'X-API-Key: dev-key' -H 'Content-Type: application/json' "$@"; }
api 127.0.0.1:8787/items -d '{"code":"tea","name":"Tea","price":4000,"left":5}'
api 127.0.0.1:8787/orders -d '{"item":"tea","count":3}'    # 201
api 127.0.0.1:8787/orders -d '{"item":"tea","count":3}'    # 409, only 2 are left
curl '127.0.0.1:8787/items?q=tea&sort=-price'
api 127.0.0.1:8787/orders
```

To put it on your account: `npx wrangler d1 create goichi-stock`, write the id it prints into
`wrangler.toml`, then `npx wrangler d1 migrations apply DB --remote`, `npx wrangler deploy` and
`npx wrangler secret put API_KEY`. The Worker answers with an error until the key is set.

| File | Shows |
|---|---|
| `main.go` | `orm.Open` on the binding `DB`, once for each program |
| `routes.go` | a search with `From`, `Batch` and `RequireChange` in place of a transaction, the errors of the database as 404 and 409 |
| `migrations/` | the tables, as `orm.Draft` writes them from `models.go` |
| `routes_test.go` | the API on a SQLite file that keeps to the rules of D1, without wrangler, and that no order oversells |
| `d1.mjs`, `entry.mjs` | what the D1 driver needs before the program starts |

The program is about 2.8 MB gzipped, so there is not much room for more libraries on the free plan. Reading 50 rows took
3 to 10 ms of CPU on Cloudflare, and 16 to 79 where a program had to start first.

## MCP

The `mcp` example serves its tools over MCP's Streamable HTTP at
`http://127.0.0.1:8080/mcp`, so any MCP client can use them. Add it to Claude Code:

```bash
claude mcp add --transport http goichi http://127.0.0.1:8080/mcp
```

Then ask Claude to call the `echo` or `get_status` tool. `curl` works too; the
body must be JSON:

```bash
curl -X POST 127.0.0.1:8080/mcp -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"message":"hi"}}}'
```

Without auth the endpoint answers only this machine, and a browser page is let in
only from a local `Origin`. The same tools are also served as newline-delimited
JSON-RPC over raw TCP on `:8085`, for clients that speak that:

```bash
printf '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}\n' | nc 127.0.0.1 8085
```

## Reverse proxy

The `proxy` example starts the upstreams it proxies to, so it runs on its own:
two HTTP backends (`:9201`, `:9202`), a WebSocket echo server (`:9203`) and a
line-based TCP service (`:9301`) standing in for a database. In a real
deployment those live elsewhere and only the proxy configuration is yours.

```bash
# 1. one upstream, prefix stripped: /single/info arrives upstream as /info
curl 127.0.0.1:8080/single/info

# 2. load balanced - run it twice, the "backend" field alternates
curl 127.0.0.1:8080/balanced/x

# 3. one target is deliberately dead; health checks route around it
curl 127.0.0.1:8080/failover/x

# 4. ModifyRequest/ModifyResponse inject headers each way
curl -i "127.0.0.1:8080/tenant/x?tenant=acme"   # X-Served-Via, x_tenant_id

# 6. the TCP proxy in front of the stand-in database
printf 'select 1
' | nc 127.0.0.1 9300           # -> OK: SELECT 1
printf 'DROP TABLE users
' | nc 127.0.0.1 9300   # blocked by the hook

curl 127.0.0.1:8080/proxy/stats
```

The backends echo the forwarding headers they received, so you can see that
`X-Forwarded-For` chains and `X-Forwarded-Proto` reports the real scheme.

`/ws` (5) is a WebSocket passthrough: connect any WS client to
`ws://127.0.0.1:8080/ws` and the upstream echoes each message back.

The TCP proxy is a layer-4 byte pipe, which is why the same code fronts
Postgres, MySQL, Redis or SMTP without the framework parsing any of them. Its
hooks work on **byte chunks, not messages** — a chunk boundary is not a protocol
boundary, so a hook that needs whole packets must buffer them itself. It also
performs **no authentication**: the upstream service authenticates, and
`OnConnect` is where connection-level policy such as an IP allow-list belongs.

## Web

The `web` example is a small browser app built from what goichi v0.8 to v0.17
added, behind `Logger` (JSON lines through `slog`), `NewPrometheus`,
`RequestID`, `CSRF` and `ETag`. Open `http://127.0.0.1:8080/` to sign in, upload
a file and watch the server-sent events, or use curl:

```bash
# sign in with a form: Bind fills and validates it, the session stays on the
# server with only its ID in a cookie, and ?next= is followed only to a path on
# this site
curl -c jar -X POST -d 'username=alice&password=password1' '127.0.0.1:8080/login?next=/me'
curl -b jar 127.0.0.1:8080/me

# SaveUpload judges the type from the content and picks the stored name itself;
# the file comes back as an attachment
curl -b jar -F title=notes -F file=@README.md 127.0.0.1:8080/upload
curl -OJ 127.0.0.1:8080/files/<id>

# HTML is refused, whatever the client calls it
echo '<html>' | curl -i -b jar -F title=x -F 'file=@-;filename=a.png;type=image/png' 127.0.0.1:8080/upload

# a cross-site POST is refused by CSRF
curl -i -b jar -X POST -H 'Sec-Fetch-Site: cross-site' 127.0.0.1:8080/logout

# server-sent events, one tick a second
curl -N 127.0.0.1:8080/events

# Timeout answers 503 after a second and cancels the handler's context
curl -i '127.0.0.1:8080/slow?ms=3000'

# 127.0.0.1 is a trusted proxy here, so ClientIP takes X-Forwarded-For
curl -H 'X-Forwarded-For: 203.0.113.9' 127.0.0.1:8080/whoami

# metrics need an API key, the admin page Basic auth
curl -H 'X-API-Key: dev-metrics-key' 127.0.0.1:8080/metrics
curl -u admin:dev-admin-password 127.0.0.1:8080/admin/stats
```

`METRICS_KEY` and `ADMIN_PASSWORD` replace the dev-only defaults. The profiles
at `/debug/pprof/` answer only requests from this machine. Uploads go to a
temporary directory that is removed when the server stops. Sessions are kept in
memory; set `REDIS_ADDR=127.0.0.1:6379` to keep them in Redis, where they survive
a restart.

## Auth

`rest` and `full` sign real HS256 tokens. The signing key comes from `JWT_SECRET`
and falls back to an obvious dev-only value so the examples run out of the box:

```bash
export JWT_SECRET=your-own-secret
```

Demo credentials are `admin` / `password`. Send the token as
`Authorization: Bearer <token>`.

## Notes

- **GraphQL** ships without a schema on purpose, so there is no codegen step. The
  server answers every query with `{"data":{"ping":"pong"}}`. Generate a real
  schema with gqlgen and assign it to `srv.Schema` — see the comment in
  `graphql/main.go`. The playground is enabled there for convenience; it implies
  schema introspection, so turn both off in production.
- **gRPC** registers only the health and reflection services. Swap in your own
  generated `pb.RegisterYourServiceServer` call inside `RegisterFunc`.
- **MQTT** runs on its own TCP port rather than the multiplexed one, so any
  standard MQTT client can connect. The other HTTP-based protocols share `:8080`
  via cmux. `MQTTBroker.Subscribe` lets the broker observe its own traffic
  server-side (with `+` and `#` wildcards); a real client such as
  `mosquitto_sub` is still the easiest way to watch topics by hand. With no auth
  configured the broker accepts clients only from this machine; set
  `AllowAnonymous: true` to let others in without a token.
- **MCP over raw TCP** always opens its own listener, which is why it sits on
  `:8085` even in the multiplexed `full` example; MCP over HTTP (`mcp` example)
  shares the main port. Without auth it, too, serves only clients on
  this machine.
- **gRPC in `full`** registers no services on purpose, so a call there answers
  `Unimplemented`. The `grpc` example registers health and reflection, which is
  what makes `grpcurl` and health checks work.

## License

MIT — see [LICENSE](LICENSE). Same as the framework.

## Rust

[`rust/`](rust) holds examples for [goichi-rs](https://github.com/goichi-dev/goichi-rs),
the experimental Rust framework built on hyper and tokio. It is one Cargo package
that depends on the published crate ([`goichi` on crates.io](https://crates.io/crates/goichi),
reference on [docs.rs](https://docs.rs/goichi)), one binary per example. Rust 1.89
or later:

```bash
cd rust
cargo run --bin hello
```

| Example | Endpoints | Try it |
|---|---|---|
| `hello` | `/hello/:name`, `POST /users`, `/files/*path`, `/boom` | `curl 127.0.0.1:8080/hello/world` |
| `middleware` | `/api/me`, `/api/health`, `/api/v2/me` | `curl 127.0.0.1:8080/api/health` |
| `auth` | `POST /login`, `/me` (JWT) | `curl -X POST 127.0.0.1:8080/login -H 'content-type: application/json' -d '{"user":"ann"}'` |
| `docs` | `/users/:id`, `POST /users`, `/health`, OpenAPI at `/docs` (Scalar) and `/swagger` (Swagger UI) | open `http://127.0.0.1:8080/docs` |
| `web` | cookies (`POST /login`, `/me`, `POST /logout`), files (`/static/*path`, `/download`), uploads (`POST /upload`, `/uploads/:name`), redirects (`/continue?next=`, `/docs`), server-sent events (`/events`, page at `/`), behind `RateLimit`, `Timeout` and `Compress` | `curl -F title=notes -F file=@Cargo.toml 127.0.0.1:8080/upload` |
| `httpclient` | `/fetch?url=` calls a URL the user supplied (private and reserved addresses refused), `/zen` calls `https://api.github.com/zen` | `curl '127.0.0.1:8080/fetch?url=https://api.github.com/zen'`, then `url=http://169.254.169.254/` for a `403` |
| `orders` | `/products` behind `Cache` (`X-Cache: HIT` for 10 s), `POST /orders` behind `Idempotency` (an `Idempotency-Key` is required; a retry gets the first answer) | `curl -i -X POST 127.0.0.1:8080/orders -H 'Idempotency-Key: k-1' -H 'content-type: application/json' -d '{"product":"tea","qty":2}'`, twice |
| `session` | `POST /login`, `/me`, `POST /cart/:item`, `POST /logout`, state kept on the server in a `MemoryStore` session | `curl -c jar -X POST 127.0.0.1:8080/login -H 'content-type: application/json' -d '{"user":"ann"}'`, then `curl -b jar 127.0.0.1:8080/me` |
| `redis` | the same shop on Redis through [`goichi-redis`](https://crates.io/crates/goichi-redis): `POST /login` and `/me` (sessions), `/products` (`Cache`), `POST /orders` (`Idempotency`), `/rooms/:room` (pub/sub), all behind one shared `RateLimit`. Run two with `PORT=8080` and `PORT=8081` against one Redis (`REDIS_URL`, default `redis://127.0.0.1:6379/`): a session, a cached answer, an order and a message made on one are seen on the other (send the same `Host` header, as a load balancer does) | `curl -c jar -X POST 127.0.0.1:8080/login -H 'content-type: application/json' -d '{"user":"ann"}'`, then `curl -b jar 127.0.0.1:8081/me` |
| `request_log` | a record of every request in MongoDB 4.4 or later (`MONGO_URI`) through [`goichi-mongo`](https://crates.io/crates/goichi-mongo): `POST /login`, whose password is stored as `***`, and `/calls` (`?path=`) with the last records | `curl -X POST 127.0.0.1:8080/login -H 'content-type: application/json' -d '{"user":"ann","password":"hunter2"}'`, a second later `curl 127.0.0.1:8080/calls` |
| `pubsub` | `/rooms/:room` streams a room's messages as server-sent events, `POST /rooms/:room` publishes one | `curl -N 127.0.0.1:8080/rooms/kitchen`, then `curl -X POST 127.0.0.1:8080/rooms/kitchen -d hello` |
| `ws` | `/token`, WebSocket at `/echo` | get a token, then connect to `ws://127.0.0.1:8080/echo` |
| `graphql` | `/graphql` | `curl -X POST 127.0.0.1:8080/graphql -H "Authorization: Bearer $TOKEN" -H 'content-type: application/json' -d '{"query":"{ hello(name: \"ann\") }"}'` |
| `grpc` | gRPC `Echo` service on `:8080` | `grpcurl -plaintext -proto rust/src/bin/grpc/echo.proto 127.0.0.1:8080 list` |
| `connect` | ConnectRPC `Echo` service at `/echo.Echo/Say` (Connect, gRPC, gRPC-Web) | `curl -X POST 127.0.0.1:8080/echo.Echo/Say -H "Authorization: Bearer $TOKEN" -H 'content-type: application/json' -d '{"text":"hi"}'` |
| `mcp` | MCP over streamable HTTP at `/mcp` | point an MCP client at `http://127.0.0.1:8080/mcp` |
| `proxy` | `/github/*` proxied to the HTTPS upstream `https://api.github.com` | `curl 127.0.0.1:8080/github/zen` |
| `mqtt` | broker on `127.0.0.1:1883` (MQTT 3.1.1 and 5), `POST /alerts/:room` | connect with a JWT as the MQTT password, subscribe to `alerts/#`, then `POST /alerts/kitchen` with `Authorization: Bearer <JWT>` |
| `autotls` | `https://<your name>/` on `:443`, redirects on `:80`, certificates from Let's Encrypt | same settings as the Go one, see [HTTPS from Let's Encrypt](#https-from-lets-encrypt): `AUTOTLS_HOSTS=example.com cargo run --bin autotls` |

Every example but `autotls` listens on `127.0.0.1:8080`, like the Go ones. `graphql`, `grpc`,
`connect`, `mcp` and `mqtt` require a JWT signed with the demo secret; every example uses
the same one, so take a token from `ws` (`curl 127.0.0.1:8080/token`) or `auth`
and keep it in `$TOKEN` for the others. The demo secret in the source is a
placeholder: use your own key in a real service.

As with `replace` in `go.mod`, CI rejects a `path` or `git` dependency in
`rust/Cargo.toml`, so the examples always build against a version on crates.io.
