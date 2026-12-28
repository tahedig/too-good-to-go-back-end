package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
)

type notificationHandler struct {
	inbox serviceinterface.NotificationInbox
}

func NewNotificationHandler(inbox serviceinterface.NotificationInbox) handlerinterface.NotificationHandler {
	return &notificationHandler{inbox: inbox}
}

// List godoc
// @Summary List the signed-in account's delivered in-app notifications
// @Tags account
// @Produce json
// @Security BearerAuth
// @Param page query int false "Page number (default 1)"
// @Param limit query int false "Page size, 1-50 (default 20)"
// @Success 200 {object} dto.AccountNotificationListResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Router /account/notifications [get]
func (h *notificationHandler) List(c *gin.Context) {
	var query struct {
		Page  int32 `form:"page,default=1" binding:"min=1"`
		Limit int   `form:"limit,default=20" binding:"min=1,max=50"`
	}
	if err := c.ShouldBindQuery(&query); err != nil {
		abortWithError(c, exception.NewBadRequest("page must be positive and limit must be between 1 and 50", nil))
		return
	}
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	items, err := h.inbox.ListNotifications(c.Request.Context(), userID, query.Limit+1, (int64(query.Page)-1)*int64(query.Limit))
	if err != nil {
		abortWithError(c, exception.NewInternalServer(err))
		return
	}
	hasMore := len(items) > query.Limit
	items = items[:min(len(items), query.Limit)]
	if items == nil {
		items = []dto.AccountNotificationResponse{}
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, dto.AccountNotificationListResponse{Items: items, Page: query.Page, HasMore: hasMore})
}
