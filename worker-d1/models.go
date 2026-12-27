package main

import (
	"time"
	"uuid"
)

type Item struct {
	Code  string `json:"code" orm:"pk" validate:"required,alphanum,max=20"`
	Name  string `json:"name" validate:"required,max=100"`
	Price int64  `json:"price" validate:"min=1,max=100000000"` // satang
	Left  int64  `json:"left" validate:"min=0,max=1000000"`
}

func (Item) TableName() string { return "items" }

// Order has a UUID as its key: D1 sends a batch in one piece, so a number from
// the database would not be known while it is written.
type Order struct {
	ID        uuid.UUID `json:"id" orm:"pk"`
	Item      string    `json:"item" orm:"index,references=items.code"`
	Count     int64     `json:"count"`
	Total     int64     `json:"total"`
	CreatedAt time.Time `json:"created_at" orm:"index"`
}

func (Order) TableName() string { return "orders" }
