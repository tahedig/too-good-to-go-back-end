package dto

import "time"

type StoreCommentRequest struct {
	Body string `json:"body" binding:"required"`
}

type StoreCommentResponse struct {
	ID        string    `json:"id"`
	AuthorID  string    `json:"author_id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type StoreCommentListResponse struct {
	Items   []StoreCommentResponse `json:"items"`
	Page    int32                  `json:"page"`
	HasMore bool                   `json:"has_more"`
}
