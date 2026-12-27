package main

import (
	"fmt"
	"time"

	"github.com/goichi-dev/goichi"
	"github.com/goichi-dev/goichi/core"
	"github.com/goichi-dev/goichi/middleware"
)

// The prices are part of the program: a Worker has no disk, and its memory
// may be gone at the next request.
var prices = map[string]int{"coffee": 55, "tea": 40, "cake": 85}

type orderLine struct {
	Item  string `json:"item" validate:"required,max=20"`
	Count int    `json:"count" validate:"min=1,max=100"`
}

type orderRequest struct {
	Lines []orderLine `json:"lines" validate:"required,min=1,max=20"`
}

func routes(r *goichi.Router, apiKey string) {
	r.GET("/", func(c goichi.Context) error {
		return c.JSON(goichi.Map{"prices": prices})
	})
	r.GET("/countdown", countdown)

	key := middleware.KeyAuth(middleware.KeyAuthConfig{Keys: []string{apiKey}})
	r.POST("/quotes", quote, key)
}

func quote(c goichi.Context) error {
	var req orderRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	total := 0
	for _, line := range req.Lines {
		price, ok := prices[line.Item]
		if !ok {
			return c.NotFound("no such item: " + line.Item)
		}
		total += price * line.Count
	}
	return c.JSON(goichi.Map{"total": total})
}

// countdown streams: each event reaches the client when it is sent.
func countdown(c goichi.Context) error {
	return c.SSE(func(s *core.SSEStream) error {
		for i := 3; i >= 0; i-- {
			if err := s.Send(core.SSEEvent{Data: fmt.Sprint(i)}); err != nil {
				return err
			}
			time.Sleep(500 * time.Millisecond)
		}
		return nil
	})
}
