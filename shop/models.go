package main

import orm "github.com/goichi-dev/goichi-orm"

type Member struct {
	orm.Model
	Email    string    `json:"email"`
	Name     string    `json:"name"`
	Birthday *orm.Date `json:"birthday"`
	Version  int64     `json:"version" orm:"version"`
}

func (Member) TableName() string { return "members" }

// Indexes declares what a tag cannot say: Ann@x.com and ann@x.com are one
// member. orm.Check fails at startup when the table lacks this index.
func (Member) Indexes() []orm.Index {
	return []orm.Index{orm.UniqueIndex("members_email_idx", orm.Lower("email"))}
}

type Product struct {
	Code  string `json:"code" orm:"pk"`
	Name  string `json:"name"`
	Price int64  `json:"price"` // satang
	Stock int64  `json:"stock"`
	// Tags are kept as JSON in one column.
	Tags []string `json:"tags" orm:"json"`
}

func (Product) TableName() string { return "products" }

type Order struct {
	orm.Model
	MemberID int64       `json:"member_id" orm:"index"`
	Total    int64       `json:"total"`
	Items    []OrderItem `json:"items" orm:"-"`
}

func (Order) TableName() string { return "orders" }

type OrderItem struct {
	OrderID     int64  `json:"-" orm:"pk"`
	ProductCode string `json:"product" orm:"pk"`
	Quantity    int64  `json:"quantity"`
	Price       int64  `json:"price"`
}

func (OrderItem) TableName() string { return "order_items" }
