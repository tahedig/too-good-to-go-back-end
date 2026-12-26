package model

import "time"

type StoreReview struct {
	ID        string
	Rating    int16
	Body      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type StoreReviewPage struct {
	Items       []StoreReview
	RatingAvg   float64
	RatingCount int64
}

type StoreReviewUpdate struct {
	Rating *int16
	Body   *string
}
