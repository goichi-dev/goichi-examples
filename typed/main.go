package main

import (
	"fmt"
	"log"
	"slices"
	"strconv"
	"sync"

	"github.com/goichi-dev/goichi"
	"github.com/goichi-dev/goichi/middleware"
)

type Book struct {
	ID     int    `json:"id" doc:"Book number"`
	Title  string `json:"title" doc:"Title"`
	Author string `json:"author" doc:"Author"`
	Year   int    `json:"year" doc:"Year of publication"`
}

type BookID struct {
	ID int `param:"id" validate:"gte=1" doc:"Book number"`
}

type ListBooks struct {
	Author string   `query:"author" doc:"Only books by this author"`
	Limit  int      `query:"limit" validate:"omitempty,lte=100" doc:"At most this many books"`
	Skip   []string `header:"X-Skip-Authors" doc:"Leave out books by these authors"`
}

type ByAuthor struct {
	Author string `param:"*" doc:"Author; empty lists every book"`
}

func (l *ListBooks) SetDefaults() {
	if l.Limit == 0 {
		l.Limit = 20
	}
}

type NewBook struct {
	Title  string `json:"title" validate:"required,max=200" doc:"Title" example:"The Go Programming Language"`
	Author string `json:"author" validate:"required,max=100" doc:"Author" example:"Donovan"`
	Year   int    `json:"year" validate:"gte=1450,lte=2100" doc:"Year of publication" example:"2015"`
}

type UpdateBook struct {
	ID     int     `param:"id" validate:"gte=1"`
	Title  *string `json:"title" validate:"omitempty,max=200" doc:"New title"`
	Author *string `json:"author" validate:"omitempty,max=100" doc:"New author"`
}

type Page struct {
	Books []Book `json:"books"`
	Total int    `json:"total"`
}

type Problem struct {
	Error string `json:"error" doc:"What went wrong"`
}

var (
	mu    sync.RWMutex
	next  = 3
	books = map[int]Book{
		1: {ID: 1, Title: "The Go Programming Language", Author: "Donovan", Year: 2015},
		2: {ID: 2, Title: "Designing Data-Intensive Applications", Author: "Kleppmann", Year: 2017},
	}
)

func main() {
	app := goichi.New(goichi.Config{
		Server: goichi.ServerConfig{AppName: "TypedExample"},
		Docs: goichi.DocsConfig{
			Enable:      true,
			Auto:        true,
			Title:       "Books",
			Desc:        "Typed handlers with a document built from their types.",
			SwaggerPath: "/swagger",
		},
	})
	app.Use(middleware.Logger())
	app.Use(middleware.RequestID())

	goichi.Get(app, "/books", listBooks).Summary("List books").Tags("Books")
	goichi.Get(app, "/books/:id", getBook).Summary("Read a book").Tags("Books").
		ResponseAt(404, Problem{})
	goichi.Get(app, "/books/:id/citation", citeBook).Summary("Cite a book in BibTeX").Tags("Books").
		ResponseContentType("application/x-bibtex").
		ResponseAt(404, Problem{})
	goichi.Get(app, "/authors/*", booksByAuthor).Summary("Books by an author").Tags("Books")
	goichi.Post(app, "/books", createBook).Summary("Add a book").Tags("Books").
		ResponseAt(200, Book{}).
		ResponseAt(201, Book{})
	goichi.Patch(app, "/books/:id", updateBook).Summary("Change a book").Tags("Books").
		ResponseAt(404, Problem{})
	goichi.Delete(app, "/books/:id", deleteBook).Summary("Remove a book").Tags("Books").
		ResponseAt(404, Problem{})

	log.Println("typed example on http://127.0.0.1:8080, docs at /docs")
	if err := app.Listen("127.0.0.1:8080"); err != nil {
		log.Fatal(err)
	}
}

func listBooks(c goichi.Context, in ListBooks) (Page, error) {
	mu.RLock()
	defer mu.RUnlock()
	out := Page{Books: []Book{}}
	for _, b := range books {
		if (in.Author == "" || b.Author == in.Author) && !slices.Contains(in.Skip, b.Author) {
			out.Books = append(out.Books, b)
		}
	}
	slices.SortFunc(out.Books, func(a, b Book) int { return a.ID - b.ID })
	out.Total = len(out.Books)
	if len(out.Books) > in.Limit {
		out.Books = out.Books[:in.Limit]
	}
	return out, nil
}

func booksByAuthor(c goichi.Context, in ByAuthor) (Page, error) {
	return listBooks(c, ListBooks{Author: in.Author, Limit: 100})
}

func getBook(c goichi.Context, in BookID) (Book, error) {
	mu.RLock()
	defer mu.RUnlock()
	b, ok := books[in.ID]
	if !ok {
		return Book{}, notFound(in.ID)
	}
	return b, nil
}

func citeBook(c goichi.Context, in BookID) (string, error) {
	b, err := getBook(c, in)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("@book{book%d,\n  title = {%s},\n  author = {%s},\n  year = {%d}\n}\n", b.ID, b.Title, b.Author, b.Year), nil
}

func createBook(c goichi.Context, in NewBook) (goichi.Reply[Book], error) {
	mu.Lock()
	defer mu.Unlock()
	for _, b := range books {
		if b.Title == in.Title && b.Author == in.Author {
			return goichi.Reply[Book]{Status: 200, Body: b}, nil
		}
	}
	b := Book{ID: next, Title: in.Title, Author: in.Author, Year: in.Year}
	books[b.ID] = b
	next++
	return goichi.Reply[Book]{Body: b}, nil
}

func updateBook(c goichi.Context, in UpdateBook) (Book, error) {
	mu.Lock()
	defer mu.Unlock()
	b, ok := books[in.ID]
	if !ok {
		return Book{}, notFound(in.ID)
	}
	if in.Title != nil {
		b.Title = *in.Title
	}
	if in.Author != nil {
		b.Author = *in.Author
	}
	books[b.ID] = b
	return b, nil
}

func deleteBook(c goichi.Context, in BookID) (struct{}, error) {
	mu.Lock()
	defer mu.Unlock()
	if _, ok := books[in.ID]; !ok {
		return struct{}{}, notFound(in.ID)
	}
	delete(books, in.ID)
	return struct{}{}, nil
}

func notFound(id int) error {
	return &goichi.HTTPError{Status: 404, Message: "book " + strconv.Itoa(id) + " not found"}
}
