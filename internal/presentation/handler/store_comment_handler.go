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

type storeCommentHandler struct {
	svc serviceinterface.StoreCommentService
}

func NewStoreCommentHandler(svc serviceinterface.StoreCommentService) handlerinterface.StoreCommentHandler {
	return &storeCommentHandler{svc: svc}
}

// List godoc
// @Summary List comments for an approved store
// @Tags store-comments
// @Produce json
// @Param id path string true "Store UUID"
// @Param page query int false "Page number (default 1)"
// @Param limit query int false "Page size, 1-50 (default 20)"
// @Success 200 {object} dto.StoreCommentListResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /stores/{id}/comments [get]
func (h *storeCommentHandler) List(c *gin.Context) {
	var query struct {
		Page  int32 `form:"page,default=1" binding:"min=1"`
		Limit int   `form:"limit,default=20" binding:"min=1,max=50"`
	}
	if err := c.ShouldBindQuery(&query); err != nil {
		abortWithError(c, exception.NewBadRequest("page must be positive and limit must be between 1 and 50", nil))
		return
	}

	offset := (int64(query.Page) - 1) * int64(query.Limit)
	comments, err := h.svc.List(c.Request.Context(), c.Param("id"), query.Limit+1, offset)
	if err != nil {
		abortWithError(c, err)
		return
	}
	resp := dto.StoreCommentListResponse{Page: query.Page, HasMore: len(comments) > query.Limit}
	comments = comments[:min(len(comments), query.Limit)]
	resp.Items = make([]dto.StoreCommentResponse, len(comments))
	for i, comment := range comments {
		resp.Items[i] = dto.StoreCommentResponse(comment)
	}
	c.JSON(http.StatusOK, resp)
}

// Get godoc
// @Summary Get a comment for an approved store
// @Tags store-comments
// @Produce json
// @Param id path string true "Store UUID"
// @Param commentId path string true "Comment UUID"
// @Success 200 {object} dto.StoreCommentResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /stores/{id}/comments/{commentId} [get]
func (h *storeCommentHandler) Get(c *gin.Context) {
	comment, err := h.svc.Get(c.Request.Context(), c.Param("id"), c.Param("commentId"))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.StoreCommentResponse(comment))
}

// Create godoc
// @Summary Post a comment as a signed-in customer
// @Tags store-comments
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Store UUID"
// @Param request body dto.StoreCommentRequest true "Comment body (1-2000 characters)"
// @Success 201 {object} dto.StoreCommentResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /stores/{id}/comments [post]
func (h *storeCommentHandler) Create(c *gin.Context) {
	var req dto.StoreCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		abortWithError(c, exception.NewBadRequest("a JSON comment body is required", nil))
		return
	}
	comment, err := h.svc.Create(c.Request.Context(), c.Param("id"), c.GetString(bootstrap.CtxKeyUserID), req.Body)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.Header("Location", "/stores/"+c.Param("id")+"/comments/"+comment.ID)
	c.JSON(http.StatusCreated, dto.StoreCommentResponse(comment))
}

// Update godoc
// @Summary Edit a comment owned by the signed-in customer
// @Tags store-comments
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Store UUID"
// @Param commentId path string true "Comment UUID"
// @Param request body dto.StoreCommentRequest true "Replacement comment body (1-2000 characters)"
// @Success 200 {object} dto.StoreCommentResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /stores/{id}/comments/{commentId} [patch]
func (h *storeCommentHandler) Update(c *gin.Context) {
	var req dto.StoreCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		abortWithError(c, exception.NewBadRequest("a JSON comment body is required", nil))
		return
	}
	comment, err := h.svc.Update(c.Request.Context(), c.Param("id"), c.Param("commentId"), c.GetString(bootstrap.CtxKeyUserID), req.Body)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.StoreCommentResponse(comment))
}

// Delete godoc
// @Summary Delete a comment owned by the signed-in customer
// @Tags store-comments
// @Security BearerAuth
// @Param id path string true "Store UUID"
// @Param commentId path string true "Comment UUID"
// @Success 204
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /stores/{id}/comments/{commentId} [delete]
func (h *storeCommentHandler) Delete(c *gin.Context) {
	err := h.svc.Delete(c.Request.Context(), c.Param("id"), c.Param("commentId"), c.GetString(bootstrap.CtxKeyUserID))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
