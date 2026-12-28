package model

import "time"

type StoreComment struct {
	ID                string
	AuthorID          string
	Body              string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	AuthorDisplayName *string
	LikeCount         int64
	LikedByViewer     bool
	ReportedByViewer  bool
	Reply             *StoreCommentReply
}

type StoreCommentPage struct {
	Items      []StoreComment
	TotalCount int64
}

type StoreCommentLike struct {
	LikeCount     int64
	LikedByViewer bool
}

type StoreCommentReply struct {
	Body      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type StoreCommentReport struct {
	ID        string
	CreatedAt time.Time
}

type StoreCommentReportItem struct {
	ID                       string
	StoreID                  string
	StoreName                string
	CommentID                string
	CommentBody              string
	CommentAuthorDisplayName *string
	ReporterDisplayName      *string
	Reason                   string
	Status                   string
	ReviewNote               string
	CreatedAt                time.Time
	ReviewedAt               *time.Time
	DeleteComment            bool
	CommentDeleted           bool
}

type StoreCommentReportPage struct {
	Items      []StoreCommentReportItem
	TotalCount int64
}
