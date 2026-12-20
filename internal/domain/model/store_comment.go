package model

import "time"

type StoreComment struct {
	ID        string
	AuthorID  string
	Body      string
	CreatedAt time.Time
	UpdatedAt time.Time
}
