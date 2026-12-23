package main

import (
	"time"

	orm "github.com/goichi-dev/goichi-orm"
)

// Task is a row of tasks. AutoMigrate makes the table from it.
type Task struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title" orm:"size=200"`
	List      string    `json:"list" orm:"size=50,index"`
	Priority  int       `json:"priority" orm:"oneof=1 2 3"`
	Done      bool      `json:"done"`
	DueOn     *orm.Date `json:"due_on"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Task) TableName() string { return "tasks" }
