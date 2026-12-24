package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/goichi-dev/goichi"
	orm "github.com/goichi-dev/goichi-orm"
	"github.com/goichi-dev/goichi/middleware"
)

const (
	perPage = 20
	maxPage = 1_000_000
)

// reports is a handle that only reads: a report cannot change a row, even by
// mistake.
type shop struct{ db, reports *orm.DB }

type newMember struct {
	Email    string    `json:"email" validate:"required,email"`
	Name     string    `json:"name" validate:"required"`
	Birthday *orm.Date `json:"birthday"`
}

type memberChange struct {
	Name     *string   `json:"name"`
	Birthday *orm.Date `json:"birthday"`
	Version  int64     `json:"version" validate:"required"`
}

type restock struct {
	Add int64 `json:"add" validate:"gt=0,lte=10000"`
}

type newOrder struct {
	MemberID int64 `json:"member_id" validate:"required"`
	Items    []struct {
		Product  string `json:"product" validate:"required"`
		Quantity int64  `json:"quantity" validate:"gt=0,lte=100"`
	} `json:"items" validate:"required,max=20"`
}

// outOfStock rolls the order back and tells the client what is missing.
type outOfStock struct {
	product string
	left    int64
}

func (e outOfStock) Error() string { return fmt.Sprintf("only %d of %s left", e.left, e.product) }

// asUser gives every query of the request the signed-in user, which the ORM
// writes to created_by and updated_by, and counts its queries for OnRepeat.
func asUser(next goichi.Handler) goichi.Handler {
	return func(c *goichi.Context) error {
		user, _ := c.Get(middleware.BasicAuthUserKey).(string)
		c.SetContext(orm.WithUser(orm.WatchRepeats(c.Context()), user))
		return next(c)
	}
}

// dbErrors turns what the database refused into an answer, in one place. Other
// errors go on to goichi: 400 and 422 from Bind, 500 for the rest.
func dbErrors(next goichi.Handler) goichi.Handler {
	return func(c *goichi.Context) error {
		err := next(c)
		var short outOfStock
		var state interface{ SQLState() string }
		switch {
		case err == nil:
			return nil
		case errors.Is(err, sql.ErrNoRows):
			return c.NotFound("not found")
		case errors.Is(err, orm.ErrSort):
			return c.BadRequest("cannot sort by that")
		case errors.Is(err, orm.ErrStale):
			return conflict(c, "someone changed it after you read it; read it again")
		case errors.Is(err, orm.ErrDuplicate) && orm.Constraint(err) == "members_email_idx":
			return conflict(c, "this e-mail is registered already")
		case errors.Is(err, orm.ErrForeignKey) && c.Method() == "DELETE":
			return conflict(c, "it has orders")
		case errors.Is(err, orm.ErrForeignKey):
			return conflict(c, "there is no such member")
		case errors.As(err, &short):
			return conflict(c, short.Error())
		case errors.As(err, &state) && strings.HasPrefix(state.SQLState(), "22"):
			// Such as text with a zero byte, or that is not UTF-8.
			return c.BadRequest("the database cannot take that value")
		}
		return err
	}
}

func conflict(c *goichi.Context, msg string) error {
	return c.Status(goichi.StatusConflict).JSON(map[string]string{"error": msg})
}

func id(c *goichi.Context) int64 {
	n, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	return n
}

// listMembers searches and sorts by what the client asks for without joining
// strings into SQL: GET /members?name=an&sort=-created_at&page=2
func (s *shop) listMembers(c *goichi.Context) error {
	q := s.db.From[Member]()
	if name := c.Query("name"); name != "" {
		q = q.Where("name ILIKE ?", orm.EscapeLike(name)+"%")
	}
	if email := c.Query("email"); email != "" {
		q = q.Where("LOWER(email) = LOWER(?)", email)
	}
	page := min(max(c.QueryInt("page", 1), 1), maxPage)
	members, total, err := q.SortBy(c.Query("sort"), "name", "created_at").Page(c.Context(), page, perPage)
	if err != nil {
		return err
	}
	return goichi.SendPage(c, members, page, perPage, int(total))
}

func (s *shop) addMember(c *goichi.Context) error {
	var req newMember
	if err := c.Bind(&req); err != nil {
		return err
	}
	m := Member{Email: req.Email, Name: req.Name, Birthday: req.Birthday}
	if err := s.db.Insert(c.Context(), &m); err != nil {
		return err
	}
	return c.Created(m)
}

func (s *shop) getMember(c *goichi.Context) error {
	m, err := s.db.Find[Member](c.Context(), id(c))
	if err != nil {
		return err
	}
	return c.Ok(m)
}

// changeMember writes only the fields the client sent. The version it read
// comes back with them, so a change made in between is a 409, not lost.
func (s *shop) changeMember(c *goichi.Context) error {
	var req memberChange
	if err := c.Bind(&req); err != nil {
		return err
	}
	m, err := s.db.Find[Member](c.Context(), id(c))
	if err != nil {
		return err
	}
	m.Version = req.Version
	var columns []string
	if req.Name != nil {
		m.Name = *req.Name
		columns = append(columns, "name")
	}
	if req.Birthday != nil {
		m.Birthday = req.Birthday
		columns = append(columns, "birthday")
	}
	if len(columns) == 0 {
		return c.UnprocessableEntity("nothing to change")
	}
	if _, err := s.db.Update(c.Context(), &m, columns...); err != nil {
		return err
	}
	return c.Ok(m)
}

// deleteMember needs the version too: DELETE /members/7?version=3
func (s *shop) deleteMember(c *goichi.Context) error {
	m, err := s.db.Find[Member](c.Context(), id(c))
	if err != nil {
		return err
	}
	m.Version = int64(c.QueryInt("version", 0))
	if _, err := s.db.Delete(c.Context(), &m); err != nil {
		return err
	}
	return c.NoContent()
}

// listProducts lists them all, or those with a tag: GET /products?tag=drink.
// ?? is Postgres's ? operator, written twice so it is not a placeholder.
func (s *shop) listProducts(c *goichi.Context) error {
	q := s.db.From[Product]()
	if tag := c.Query("tag"); tag != "" {
		q = q.Where("tags ?? ?", tag)
	}
	products, err := q.OrderBy("name").All(c.Context())
	if err != nil {
		return err
	}
	return c.Ok(products)
}

// restockProduct adds to the stock in the database itself, so two deliveries
// booked at once both count: POST /products/cake/restock {"add":5}
func (s *shop) restockProduct(c *goichi.Context) error {
	var req restock
	if err := c.Bind(&req); err != nil {
		return err
	}
	n, err := s.db.From[Product]().Eq("code", c.Param("code")).
		Update(c.Context(), map[string]any{"stock": orm.Expr("stock + ?", req.Add)})
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	p, err := s.db.Find[Product](c.Context(), c.Param("code"))
	if err != nil {
		return err
	}
	return c.Ok(p)
}

// salesReport joins two tables, so it is written in SQL, and reads rows into
// maps. SUM of a BIGINT is a NUMERIC in Postgres, which comes back as a string
// so that no digit is lost; the cast makes it a number.
func (s *shop) salesReport(c *goichi.Context) error {
	rows, err := s.reports.Select[map[string]any](c.Context(), `SELECT p.code, p.name,
		COALESCE(SUM(i.quantity), 0)::bigint AS sold, COALESCE(SUM(i.quantity * i.price), 0)::bigint AS revenue
		FROM products p LEFT JOIN order_items i ON i.product_code = p.code
		GROUP BY p.code, p.name ORDER BY revenue DESC, p.code`)
	if err != nil {
		return err
	}
	return c.Ok(rows)
}

type memberTotal struct {
	MemberID int64    `json:"member_id"`
	Orders   int64    `json:"orders"`
	Spent    int64    `json:"spent"`
	Last     orm.Date `json:"last"`
}

// bestMembers is one row for each member with orders, those who spent the most
// first: GET /reports/members?orders=2 leaves out those with fewer than 2.
func (s *shop) bestMembers(c *goichi.Context) error {
	totals, err := s.reports.From[Order]().
		GroupBy("member_id").Having("COUNT(*) >= ?", c.QueryInt("orders", 1)).
		OrderBy("spent DESC").Limit(10).
		Into[memberTotal](c.Context(), "COUNT(*) AS orders, SUM(total) AS spent, MAX(created_at)::date AS last")
	if err != nil {
		return err
	}
	return c.Ok(totals)
}

// addOrder takes the stock and writes the order and its items together, or
// nothing at all. Two orders for the last cake wait for each other on
// ForUpdate; a deadlock runs the function again.
func (s *shop) addOrder(c *goichi.Context) error {
	var req newOrder
	if err := c.Bind(&req); err != nil {
		return err
	}
	ctx := c.Context()
	quantity := map[string]int64{}
	var codes []string
	for _, it := range req.Items {
		if quantity[it.Product] > 0 {
			return c.UnprocessableEntity("a product is listed twice")
		}
		quantity[it.Product] = it.Quantity
		codes = append(codes, it.Product)
	}

	var o Order
	err := s.db.TxRetry(ctx, 3, func(tx *orm.DB) error {
		o = Order{MemberID: req.MemberID}
		products, err := tx.From[Product]().In("code", codes).OrderBy("code").ForUpdate().All(ctx)
		if err != nil {
			return err
		}
		if len(products) < len(codes) {
			return sql.ErrNoRows
		}
		for i := range products {
			p := &products[i]
			n := quantity[p.Code]
			if p.Stock < n {
				return outOfStock{p.Name, p.Stock}
			}
			p.Stock -= n
			o.Total += n * p.Price
			o.Items = append(o.Items, OrderItem{ProductCode: p.Code, Quantity: n, Price: p.Price})
		}
		if err := tx.UpsertAll(ctx, products, orm.OnConflict("code").DoUpdate("stock")); err != nil {
			return err
		}
		if err := tx.Insert(ctx, &o); err != nil {
			return err
		}
		for i := range o.Items {
			o.Items[i].OrderID = o.ID
		}
		return tx.InsertAll(ctx, o.Items)
	})
	if err != nil {
		return err
	}
	return c.Created(o)
}

// memberOrders reads the orders and then the items of all of them with one
// more query, not one for every order.
func (s *shop) memberOrders(c *goichi.Context) error {
	orders, err := s.db.From[Order]().Eq("member_id", id(c)).OrderBy("id DESC").Limit(perPage).All(c.Context())
	if err != nil {
		return err
	}
	items, err := orm.Related(c.Context(), s.db, orders,
		func(o Order) int64 { return o.ID },
		func(it OrderItem) int64 { return it.OrderID },
		"SELECT * FROM order_items WHERE order_id IN (?) ORDER BY product_code")
	if err != nil {
		return err
	}
	for i := range orders {
		orders[i].Items = items[orders[i].ID]
	}
	return c.Ok(orders)
}
