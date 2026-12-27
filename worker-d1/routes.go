package main

import (
	"errors"

	"github.com/goichi-dev/goichi"
	orm "github.com/goichi-dev/goichi-orm"
	"github.com/goichi-dev/goichi/middleware"
)

const perPage = 20

type stock struct{ db *orm.DB }

type newOrder struct {
	Item  string `json:"item" validate:"required,max=20"`
	Count int64  `json:"count" validate:"min=1,max=1000"`
}

func routes(r *goichi.Router, db *orm.DB, apiKey string) {
	s := &stock{db}
	key := middleware.KeyAuth(middleware.KeyAuthConfig{Keys: []string{apiKey}})

	r.GET("/items", s.items, dbErrors)
	r.POST("/items", s.addItem, key, dbErrors)
	r.GET("/orders", s.orders, key, dbErrors)
	r.POST("/orders", s.order, key, dbErrors)
}

// dbErrors turns what the ORM says into an answer, in one place.
func dbErrors(next goichi.Handler) goichi.Handler {
	return func(c goichi.Context) error {
		err := next(c)
		switch {
		case errors.Is(err, orm.ErrNoRows):
			return c.NotFound("not found")
		case errors.Is(err, orm.ErrDuplicate):
			return c.Status(goichi.StatusConflict).JSON(goichi.Map{"error": "it is there already"})
		case errors.Is(err, orm.ErrUnchanged):
			return c.Status(goichi.StatusConflict).JSON(goichi.Map{"error": "not enough left"})
		case errors.Is(err, orm.ErrSort):
			return c.BadRequest("cannot sort by that")
		case errors.Is(err, orm.ErrValue):
			return c.BadRequest("the database cannot take that value")
		}
		return err
	}
}

// items searches: GET /items?q=tea&sort=-price&page=2
func (s *stock) items(c goichi.Context) error {
	q := s.db.From[Item]()
	if text := c.Query("q"); text != "" {
		q = q.Contains("name", text)
	}
	page := min(max(c.QueryInt("page", 1), 1), 1000)
	rows, total, err := q.SortBy(c.Query("sort"), "code", "name", "price").Page(c.Context(), page, perPage)
	if err != nil {
		return err
	}
	return goichi.SendPage(c, rows, page, perPage, int(total))
}

func (s *stock) addItem(c goichi.Context) error {
	var item Item
	if err := c.Bind(&item); err != nil {
		return err
	}
	if err := s.db.Insert(c.Context(), &item); err != nil {
		return err
	}
	return c.Created(item)
}

func (s *stock) orders(c goichi.Context) error {
	rows, err := s.db.From[Order]().OrderBy("created_at DESC, id").Limit(perPage).All(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(goichi.Map{"orders": rows})
}

// order takes the items off the shelf and writes the order, or neither. D1 has
// no transactions: Batch sends the two statements together, and MustChange undoes
// both when nothing matched because too few were left.
func (s *stock) order(c goichi.Context) error {
	var req newOrder
	if err := c.Bind(&req); err != nil {
		return err
	}
	ctx := c.Context()
	item, err := s.db.Find[Item](ctx, req.Item)
	if err != nil {
		return err
	}
	order := Order{Item: item.Code, Count: req.Count, Total: item.Price * req.Count}
	err = s.db.Batch(ctx, func(b *orm.DB) error {
		_, err := b.MustChange().From[Item]().Eq("code", item.Code).Gte("left", req.Count).
			Update(ctx, map[string]any{"left": orm.Expr("`left` - ?", req.Count)})
		if err != nil {
			return err
		}
		return b.Insert(ctx, &order)
	})
	if err != nil {
		return err
	}
	return c.Created(order)
}
