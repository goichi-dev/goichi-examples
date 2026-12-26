package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"io/fs"
	"log"
	"os"
	"regexp"
	"time"

	"github.com/goccy/go-json"
	"github.com/goichi-dev/goichi"
	"github.com/goichi-dev/goichi/middleware"
	"github.com/goichi-dev/goichi/pubsub"
	"github.com/goichi-dev/goichi/pubsub/redisbroker"
	"github.com/redis/go-redis/v9"
)

//go:embed static
var static embed.FS

var roomName = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

type ChatMessage struct {
	Name string `json:"name" validate:"required,max=32" desc:"Who is writing"`
	Text string `json:"text" validate:"required,max=500" desc:"The message"`
}

type ChatEvent struct {
	Name     string `json:"name"`
	Text     string `json:"text"`
	Time     string `json:"time"`
	Instance string `json:"instance"`
}

func main() {
	instance := randomID()

	// Without REDIS_ADDR the hub delivers within this process. With it, every
	// instance sharing the Redis server sees the messages of the others: start
	// a second one with ADDR=127.0.0.1:8081 and post to either.
	cfg := pubsub.Config{OnError: func(err error) { log.Printf("pubsub broker: %v", err) }}
	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		cfg.Broker = redisbroker.New(
			redis.NewClient(&redis.Options{Addr: addr}),
			redisbroker.WithPrefix("pubsub-example:"),
		)
	}
	hub := pubsub.New(cfg)
	defer hub.Close()

	app := goichi.New(goichi.Config{Server: goichi.ServerConfig{AppName: "PubSubExample"}})
	app.Use(middleware.Logger())
	app.Use(middleware.Recover())

	page, _ := fs.Sub(static, "static")
	app.GET("/", func(c goichi.Context) error {
		return c.SendFS(page, "index.html")
	})

	// The room comes from the URL, so it is checked before it becomes a topic:
	// an app with private rooms checks here that the client may read it.
	room := func(c goichi.Context) (string, bool) {
		r := c.Param("room")
		return "room:" + r, roomName.MatchString(r)
	}

	app.GET("/rooms/:room/events", func(c goichi.Context) error {
		topic, ok := room(c)
		if !ok {
			return c.BadRequest("room names are 1-32 of a-z, 0-9 and -")
		}
		sub, err := hub.Subscribe(topic)
		if err != nil {
			return err
		}
		return c.SSE(func(s *goichi.SSEStream) error {
			defer sub.Close()
			for {
				select {
				case m, ok := <-sub.C():
					if !ok {
						// ErrSlow: this client fell 64 messages behind and must
						// reconnect, which EventSource does by itself.
						return sub.Err()
					}
					if err := s.Send(goichi.SSEEvent{Event: "message", Data: string(m.Data)}); err != nil {
						return err
					}
				case <-s.Done():
					return nil
				}
			}
		})
	})

	app.POST("/rooms/:room", func(c goichi.Context) error {
		topic, ok := room(c)
		if !ok {
			return c.BadRequest("room names are 1-32 of a-z, 0-9 and -")
		}
		var msg ChatMessage
		if err := c.Bind(&msg); err != nil {
			return err
		}
		data, err := json.Marshal(ChatEvent{
			Name:     msg.Name,
			Text:     msg.Text,
			Time:     time.Now().Format(time.RFC3339),
			Instance: instance,
		})
		if err != nil {
			return err
		}
		// Publish never waits for the subscribers. With Redis down it still
		// delivers here and returns the broker's error.
		if err := hub.Publish(c.Context(), topic, data); err != nil {
			log.Printf("publish: %v", err)
		}
		return c.Created(map[string]int{"subscribers_here": hub.Subscribers(topic)})
	})

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	log.Printf("pubsub example -> http://%s/ (instance %s)", addr, instance)
	if err := app.ListenGraceful(addr); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}

func randomID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
