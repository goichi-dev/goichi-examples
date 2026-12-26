package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/goccy/go-json"
	"github.com/goichi-dev/goichi"
	"github.com/goichi-dev/goichi/middleware"
	"github.com/goichi-dev/goichi/middleware/rediscache"
	"github.com/goichi-dev/goichi/middleware/redisidempotency"
	"github.com/redis/go-redis/v9"
)

type Product struct {
	ID    string `json:"id" desc:"Product identifier"`
	Name  string `json:"name" desc:"Product name"`
	Price int    `json:"price" desc:"Price in satang"`
}

type OrderRequest struct {
	Product  string `json:"product" validate:"required,oneof=tea coffee cake"`
	Quantity int    `json:"quantity" validate:"gt=0,lte=20"`
}

type Order struct {
	ID       int    `json:"id"`
	Product  string `json:"product"`
	Quantity int    `json:"quantity"`
	Total    int    `json:"total"`
	Status   string `json:"status"`
}

type PaymentEvent struct {
	Type    string `json:"type" validate:"required"`
	OrderID int    `json:"order_id" validate:"gt=0"`
}

var products = map[string]Product{
	"tea":    {ID: "tea", Name: "Thai tea", Price: 4500},
	"coffee": {ID: "coffee", Name: "Iced coffee", Price: 5500},
	"cake":   {ID: "cake", Name: "Coconut cake", Price: 6500},
}

// A development secret in the Standard Webhooks form "whsec_<base64>"; set
// WEBHOOK_SECRET to the one your payment provider gives you.
const devSecret = "whsec_ZGV2LXdlYmhvb2stc2VjcmV0LWNoYW5nZS1tZQ=="

func main() {
	sign := flag.String("sign", "", "print curl headers that sign this webhook body, then exit")
	flag.Parse()
	secret := envOr("WEBHOOK_SECRET", devSecret)
	if *sign != "" {
		printSigned(secret, *sign)
		return
	}

	// Without REDIS_ADDR the cache and the idempotency keys live in memory.
	// With it, every instance shares them: a retry that lands on another
	// instance still gets the first answer.
	cache := middleware.CacheConfig{TTL: 30 * time.Second}
	idem := middleware.IdempotencyConfig{Required: true}
	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		rdb := redis.NewClient(&redis.Options{Addr: addr})
		cache.Store = rediscache.New(rdb, rediscache.WithPrefix("orders-example:"))
		idem.Store = redisidempotency.New(rdb, redisidempotency.WithPrefix("orders-example:"))
	}

	var (
		mu     sync.Mutex
		orders = map[int]*Order{}
		nextID = 1
		seen   = map[string]bool{}
	)

	app := goichi.New(goichi.Config{Server: goichi.ServerConfig{AppName: "OrdersExample"}})
	app.Use(middleware.Logger())
	app.Use(middleware.Recover())

	// The menu changes rarely: every instance answers it from the cache for
	// 30 seconds. generated_at shows when the answer was made.
	app.GET("/products", func(c goichi.Context) error {
		list := make([]Product, 0, len(products))
		for _, id := range []string{"tea", "coffee", "cake"} {
			list = append(list, products[id])
		}
		return c.Ok(map[string]any{"products": list, "generated_at": time.Now().Format(time.RFC3339Nano)})
	}, middleware.Cache(cache))

	// An order runs once per Idempotency-Key: a client that lost the answer
	// sends the same request again and gets the same order, not a second one.
	app.POST("/orders", func(c goichi.Context) error {
		var req OrderRequest
		if err := c.Bind(&req); err != nil {
			return err
		}
		mu.Lock()
		o := &Order{
			ID:       nextID,
			Product:  req.Product,
			Quantity: req.Quantity,
			Total:    products[req.Product].Price * req.Quantity,
			Status:   "awaiting_payment",
		}
		orders[o.ID] = o
		nextID++
		mu.Unlock()
		c.RequestCtx.Response.Header.Set("Location", "/orders/"+strconv.Itoa(o.ID))
		return c.Created(o)
	}, middleware.Idempotency(idem))

	app.GET("/orders/:id", func(c goichi.Context) error {
		id, _ := strconv.Atoi(c.Param("id"))
		mu.Lock()
		defer mu.Unlock()
		o, ok := orders[id]
		if !ok {
			return c.NotFound("order not found")
		}
		return c.Ok(o)
	})

	// The payment provider calls this. Webhook answers 401 unless the body is
	// signed with the secret and its timestamp is within five minutes; a
	// provider may deliver the same event twice, so repeats are dropped by
	// their webhook-id.
	app.POST("/webhooks/payments", func(c goichi.Context) error {
		var ev PaymentEvent
		if err := c.Bind(&ev); err != nil {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		id := string(c.RequestCtx.Request.Header.Peek("webhook-id"))
		if seen[id] {
			return c.Ok(map[string]string{"status": "already processed"})
		}
		o, ok := orders[ev.OrderID]
		if !ok {
			return c.NotFound("order not found")
		}
		seen[id] = true
		if ev.Type == "payment.succeeded" {
			o.Status = "paid"
		}
		return c.Ok(o)
	}, middleware.Webhook(middleware.WebhookConfig{Secrets: []string{secret}}))

	addr := envOr("ADDR", "127.0.0.1:8080")
	log.Printf("orders example -> http://%s/products", addr)
	if err := app.ListenGraceful(addr); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}

// printSigned writes the headers a Standard Webhooks sender puts on body, so
// the webhook route can be tried with curl.
func printSigned(secret, body string) {
	key := []byte(secret)
	if rest, ok := strings.CutPrefix(secret, "whsec_"); ok {
		k, err := base64.StdEncoding.DecodeString(rest)
		if err != nil {
			log.Fatalf("WEBHOOK_SECRET: %v", err)
		}
		key = k
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	id := "msg_" + hex.EncodeToString(b)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	m := hmac.New(sha256.New, key)
	m.Write([]byte(id + "." + ts + "." + body))
	sig := base64.StdEncoding.EncodeToString(m.Sum(nil))
	quoted, _ := json.Marshal(body)
	fmt.Printf("-H 'webhook-id: %s' -H 'webhook-timestamp: %s' -H 'webhook-signature: v1,%s' -H 'Content-Type: application/json' --data-raw %s\n", id, ts, sig, quoted)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
