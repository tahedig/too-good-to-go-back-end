package dto

import "time"

type StoreCommentRequest struct {
	Body string `json:"body" binding:"required"`
}

type StoreCommentResponse struct {
	ID                string                     `json:"id"`
	AuthorID          string                     `json:"author_id"`
	Body              string                     `json:"body"`
	CreatedAt         time.Time                  `json:"created_at"`
	UpdatedAt         time.Time                  `json:"updated_at"`
	AuthorDisplayName *string                    `json:"author_display_name" extensions:"x-nullable"`
	LikeCount         int64                      `json:"like_count"`
	LikedByViewer     bool                       `json:"liked_by_viewer"`
	ReportedByViewer  bool                       `json:"reported_by_viewer"`
	Reply             *StoreCommentReplyResponse `json:"reply" extensions:"x-nullable"`
}

type StoreCommentListResponse struct {
	Items      []StoreCommentResponse `json:"items"`
	Page       int32                  `json:"page"`
	HasMore    bool                   `json:"has_more"`
	TotalCount int64                  `json:"total_count"`
}

type StoreCommentLikeResponse struct {
	LikeCount     int64 `json:"like_count"`
	LikedByViewer bool  `json:"liked_by_viewer"`
}

type StoreCommentReportRequest struct {
	Reason string `json:"reason" binding:"required" minLength:"1" maxLength:"500"`
}

type StoreCommentReportResponse struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
}

type StoreCommentReplyResponse struct {
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type StoreCommentReportItemResponse struct {
	ID                       string     `json:"id"`
	StoreID                  string     `json:"store_id"`
	StoreName                string     `json:"store_name"`
	CommentID                string     `json:"comment_id"`
	CommentBody              string     `json:"comment_body"`
	CommentAuthorDisplayName *string    `json:"comment_author_display_name" extensions:"x-nullable"`
	ReporterDisplayName      *string    `json:"reporter_display_name" extensions:"x-nullable"`
	Reason                   string     `json:"reason"`
	Status                   string     `json:"status"`
	ReviewNote               string     `json:"review_note"`
	CreatedAt                time.Time  `json:"created_at"`
	ReviewedAt               *time.Time `json:"reviewed_at,omitempty" extensions:"x-nullable"`
	DeleteComment            bool       `json:"delete_comment"`
	CommentDeleted           bool       `json:"comment_deleted"`
}

type StoreCommentReportListResponse struct {
	Items      []StoreCommentReportItemResponse `json:"items"`
	Page       int32                            `json:"page"`
	HasMore    bool                             `json:"has_more"`
	TotalCount int64                            `json:"total_count"`
}

type AdminReviewCommentReportRequest struct {
	Status        string `json:"status" binding:"required"`
	ReviewNote    string `json:"review_note" binding:"required"`
	DeleteComment bool   `json:"delete_comment"`
}
