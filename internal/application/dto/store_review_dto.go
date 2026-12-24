package dto

import "time"

type StoreReviewCreateRequest struct {
	Rating int16  `json:"rating" binding:"required" minimum:"1" maximum:"5"`
	Body   string `json:"body" maxLength:"2000"`
}

type StoreReviewUpdateRequest struct {
	Rating *int16  `json:"rating" minimum:"1" maximum:"5"`
	Body   *string `json:"body" maxLength:"2000"`
}

type StoreReviewResponse struct {
	ID        string    `json:"id"`
	Rating    int16     `json:"rating"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type StoreReviewListResponse struct {
	Items       []StoreReviewResponse `json:"items"`
	RatingAvg   float64               `json:"rating_avg"`
	RatingCount int64                 `json:"rating_count"`
	Page        int32                 `json:"page"`
	HasMore     bool                  `json:"has_more"`
}
