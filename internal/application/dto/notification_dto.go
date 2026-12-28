package dto

import "time"

type AccountNotificationResponse struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	OrderID   string    `json:"order_id"`
	CreatedAt time.Time `json:"created_at"`
}

type AccountNotificationListResponse struct {
	Items   []AccountNotificationResponse `json:"items"`
	Page    int32                         `json:"page"`
	HasMore bool                          `json:"has_more"`
}
