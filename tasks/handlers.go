package main

import (
	"cmp"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/goichi-dev/goichi"
	orm "github.com/goichi-dev/goichi-orm"
)

const perPage = 20

type tasks struct{ db *orm.DB }

type newTask struct {
	Title    string    `json:"title" validate:"required,max=200"`
	List     string    `json:"list" validate:"required,max=50"`
	Priority int       `json:"priority" validate:"omitempty,oneof=1 2 3"`
	DueOn    *orm.Date `json:"due_on"`
}

type taskChange struct {
	Title    *string   `json:"title" validate:"omitempty,min=1,max=200"`
	Priority *int      `json:"priority" validate:"omitempty,oneof=1 2 3"`
	Done     *bool     `json:"done"`
	DueOn    *orm.Date `json:"due_on"`
}

// dbErrors turns what the ORM says into an answer, in one place.
func dbErrors(next goichi.Handler) goichi.Handler {
	return func(c *goichi.Context) error {
		err := next(c)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return c.NotFound("not found")
		case errors.Is(err, orm.ErrSort):
			return c.BadRequest("cannot sort by that")
		}
		return err
	}
}

func id(c *goichi.Context) int64 {
	n, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	return n
}

// list searches by what the client asks for:
// GET /tasks?list=home&q=milk&open=1&late=1&sort=-due_on&page=2
func (t *tasks) list(c *goichi.Context) error {
	q := t.db.From[Task]()
	if list := c.Query("list"); list != "" {
		q = q.Eq("list", list)
	}
	if text := c.Query("q"); text != "" {
		q = q.Contains("title", text)
	}
	if c.Query("open") == "1" {
		q = q.Eq("done", false)
	}
	if c.Query("late") == "1" {
		q = q.Eq("done", false).Lt("due_on", orm.DateOf(time.Now()))
	}
	page := max(c.QueryInt("page", 1), 1)
	rows, total, err := q.
		Sort(orm.Sort(cmp.Or(c.Query("sort"), "id"), "id", "title", "priority", "due_on")).
		Page(c.Context(), page, perPage)
	if err != nil {
		return err
	}
	return goichi.SendPage(c, rows, page, perPage, int(total))
}

func (t *tasks) add(c *goichi.Context) error {
	var req newTask
	if err := c.Bind(&req); err != nil {
		return err
	}
	task := Task{Title: req.Title, List: req.List, Priority: cmp.Or(req.Priority, 2), DueOn: req.DueOn}
	if err := t.db.Insert(c.Context(), &task); err != nil {
		return err
	}
	return c.Created(task)
}

// next is the open task to do first: the most urgent, then the oldest.
func (t *tasks) next(c *goichi.Context) error {
	task, err := t.db.From[Task]().Eq("done", false).OrderBy("priority, id").First(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(task)
}

func (t *tasks) get(c *goichi.Context) error {
	task, err := t.db.Find[Task](c.Context(), id(c))
	if err != nil {
		return err
	}
	return c.JSON(task)
}

// change writes only the fields the client sent.
func (t *tasks) change(c *goichi.Context) error {
	var req taskChange
	if err := c.Bind(&req); err != nil {
		return err
	}
	set := map[string]any{}
	if req.Title != nil {
		set["title"] = *req.Title
	}
	if req.Priority != nil {
		set["priority"] = *req.Priority
	}
	if req.Done != nil {
		set["done"] = *req.Done
	}
	if req.DueOn != nil {
		set["due_on"] = *req.DueOn
	}
	if len(set) == 0 {
		return c.BadRequest("nothing to change")
	}
	var task Task
	err := t.db.Tx(c.Context(), func(tx *orm.DB) error {
		if _, err := tx.From[Task]().Eq("id", id(c)).Update(c.Context(), set); err != nil {
			return err
		}
		var err error
		task, err = tx.Find[Task](c.Context(), id(c))
		return err
	})
	if err != nil {
		return err
	}
	return c.JSON(task)
}

func (t *tasks) remove(c *goichi.Context) error {
	n, err := t.db.From[Task]().Eq("id", id(c)).Delete(c.Context())
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return c.NoContent()
}

// finish marks every open task of a list as done.
func (t *tasks) finish(c *goichi.Context) error {
	n, err := t.db.From[Task]().Eq("list", c.Param("list")).Eq("done", false).
		Update(c.Context(), map[string]any{"done": true})
	if err != nil {
		return err
	}
	return c.JSON(map[string]int64{"finished": n})
}

// clear removes the done tasks of a list.
func (t *tasks) clear(c *goichi.Context) error {
	n, err := t.db.From[Task]().Eq("list", c.Param("list")).Eq("done", true).Delete(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(map[string]int64{"removed": n})
}
