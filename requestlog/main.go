package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/goichi-dev/goichi"
	"github.com/goichi-dev/goichi/middleware"
	"github.com/goichi-dev/goichi/middleware/mongolog"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

type LoginRequest struct {
	User     string `json:"user" validate:"required"`
	Password string `json:"password" validate:"required"`
}

type Call struct {
	Time       time.Time         `bson:"time" json:"time"`
	Method     string            `bson:"method" json:"method"`
	Path       string            `bson:"path" json:"path"`
	Query      string            `bson:"query" json:"query"`
	Status     int               `bson:"status" json:"status"`
	DurationMS float64           `bson:"duration_ms" json:"duration_ms"`
	Request    string            `bson:"request_body" json:"request"`
	Response   string            `bson:"response_body" json:"response"`
	Fields     map[string]string `bson:"fields" json:"fields"`
}

func main() {
	uri := os.Getenv("MONGO_URI")
	if uri == "" {
		uri = "mongodb://127.0.0.1:27017"
	}
	// Without a timeout a query waits 30 seconds for a server that is gone. Majority is the
	// default from MongoDB 5.0 on; on 4.4 it has to be asked for.
	client, err := mongo.Connect(options.Client().
		ApplyURI(uri).
		SetTimeout(5 * time.Second).
		SetWriteConcern(writeconcern.Majority()))
	if err != nil {
		log.Fatal(err)
	}
	calls := client.Database("goichi_example").Collection("requests")

	// MongoDB deletes records older than a week by itself.
	w := mongolog.New(calls)
	if err := w.KeepFor(context.Background(), 7*24*time.Hour); err != nil {
		log.Fatal(err)
	}
	requests := middleware.NewRequestLog(middleware.RequestLogConfig{
		Writer:    w,
		Bodies:    true,
		Secrets:   []string{"national_id"},
		SkipPaths: []string{"/readyz", "/calls"},
		Fields: func(c goichi.Context) map[string]string {
			if user, ok := c.Get("user").(string); ok {
				return map[string]string{"user": user}
			}
			return nil
		},
	})

	app := goichi.New(goichi.Config{Server: goichi.ServerConfig{AppName: "RequestLogExample"}})
	app.Use(requests.Middleware())
	app.Use(middleware.Recover())
	// In this order: the last records are written before the client goes.
	app.OnShutdown(requests.Close, func() {
		_ = client.Disconnect(context.Background())
	})

	// The password is stored as "***".
	app.POST("/login", func(c goichi.Context) error {
		var req LoginRequest
		if err := c.Bind(&req); err != nil {
			return err
		}
		c.Set("user", req.User)
		return c.Ok(map[string]string{"user": req.User})
	})

	// The last calls, of one path when asked. A value of the client goes into the filter as a
	// string, never as a document, so it cannot bring an operator such as $ne.
	app.GET("/calls", func(c goichi.Context) error {
		filter := bson.D{}
		if path := c.Query("path"); path != "" {
			filter = append(filter, bson.E{Key: "path", Value: path})
		}
		found, err := calls.Find(c.Context(), filter, options.Find().
			SetSort(bson.D{{Key: "time", Value: -1}}).
			SetLimit(20))
		if err != nil {
			return err
		}
		list := []Call{}
		if err := found.All(c.Context(), &list); err != nil {
			return err
		}
		return c.Ok(map[string]any{"calls": list, "stats": requests.Stats()})
	})

	app.GET("/readyz", func(c goichi.Context) error {
		if err := client.Ping(c.Context(), nil); err != nil {
			return &goichi.HTTPError{Status: 503, Message: "not ready"}
		}
		return c.Text("ok")
	})

	if err := app.Listen("127.0.0.1:8080"); err != nil {
		log.Fatal(err)
	}
}
