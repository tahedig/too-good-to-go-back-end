package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
)

// Like godoc
// @Summary Like a comment as a signed-in customer or vendor
// @Description Repeating this request keeps one like for the signed-in account.
// @Tags store-comments
// @Produce json
// @Security BearerAuth
// @Param id path string true "Store UUID"
// @Param commentId path string true "Comment UUID"
// @Success 200 {object} dto.StoreCommentLikeResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /stores/{id}/comments/{commentId}/like [put]
func (h *storeCommentHandler) Like(c *gin.Context) {
	h.setLike(c, true)
}

// Unlike godoc
// @Summary Remove a comment like as a signed-in customer or vendor
// @Description An account with no like receives the current count and liked_by_viewer false.
// @Tags store-comments
// @Produce json
// @Security BearerAuth
// @Param id path string true "Store UUID"
// @Param commentId path string true "Comment UUID"
// @Success 200 {object} dto.StoreCommentLikeResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /stores/{id}/comments/{commentId}/like [delete]
func (h *storeCommentHandler) Unlike(c *gin.Context) {
	h.setLike(c, false)
}

func (h *storeCommentHandler) setLike(c *gin.Context, liked bool) {
	result, err := h.svc.SetLike(c.Request.Context(), c.Param("id"), c.Param("commentId"), c.GetString(bootstrap.CtxKeyUserID), liked)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, dto.StoreCommentLikeResponse(result))
}

// Report godoc
// @Summary Report a comment as a signed-in customer or vendor
// @Description Submit one report per account and comment. The reason is required and must contain 1 to 500 characters after trimming.
// @Tags store-comments
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Store UUID"
// @Param commentId path string true "Comment UUID"
// @Param request body dto.StoreCommentReportRequest true "Moderation reason"
// @Success 201 {object} dto.StoreCommentReportResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 409 {object} dto.ErrorResponse "CONFLICT: this account has already reported this comment"
// @Failure 413 {object} dto.ErrorResponse
// @Router /stores/{id}/comments/{commentId}/reports [post]
func (h *storeCommentHandler) Report(c *gin.Context) {
	var req dto.StoreCommentReportRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	report, err := h.svc.Report(c.Request.Context(), c.Param("id"), c.Param("commentId"), c.GetString(bootstrap.CtxKeyUserID), req.Reason)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusCreated, dto.StoreCommentReportResponse(report))
}

// Reply godoc
// @Summary Save the store owner's reply to a comment
// @Description The vendor who owns the store can create or replace its single reply. The saved reply is public.
// @Tags store-comments
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Store UUID"
// @Param commentId path string true "Comment UUID"
// @Param request body dto.StoreCommentRequest true "Reply body (1-2000 characters after trimming)"
// @Success 200 {object} dto.StoreCommentReplyResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse "FORBIDDEN: only the store owner may reply"
// @Failure 404 {object} dto.ErrorResponse
// @Failure 413 {object} dto.ErrorResponse
// @Router /stores/{id}/comments/{commentId}/reply [put]
func (h *storeCommentHandler) Reply(c *gin.Context) {
	var req dto.StoreCommentRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	reply, err := h.svc.Reply(c.Request.Context(), c.Param("id"), c.Param("commentId"), c.GetString(bootstrap.CtxKeyUserID), req.Body)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.StoreCommentReplyResponse(reply))
}
