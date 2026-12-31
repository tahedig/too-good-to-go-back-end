package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

// ListForAdmin godoc
// @Summary      List comments for any non-deleted store (admin only)
// @Description  Includes comments on suspended, pending, and unapproved stores. Preserves the public StoreCommentListResponse format.
// @Tags         admin-moderation
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Store UUID"
// @Param        page query int false "Page number (default 1)"
// @Param        limit query int false "Page size, 1-50 (default 20)"
// @Success      200 {object} dto.StoreCommentListResponse
// @Failure      400 {object} dto.ErrorResponse
// @Failure      401 {object} dto.ErrorResponse
// @Failure      403 {object} dto.ErrorResponse
// @Failure      404 {object} dto.ErrorResponse
// @Router       /admin/stores/{id}/comments [get]
func (h *storeCommentHandler) ListForAdmin(c *gin.Context) {
	var query struct {
		Page  int32 `form:"page,default=1" binding:"min=1"`
		Limit int   `form:"limit,default=20" binding:"min=1,max=50"`
	}
	if err := c.ShouldBindQuery(&query); err != nil {
		abortWithError(c, exception.NewBadRequest("page must be positive and limit must be between 1 and 50", nil))
		return
	}
	offset := (int64(query.Page) - 1) * int64(query.Limit)
	page, err := h.svc.ListForAdmin(c.Request.Context(), c.Param("id"), c.GetString(bootstrap.CtxKeyUserID), query.Limit, offset)
	if err != nil {
		abortWithError(c, err)
		return
	}
	resp := dto.StoreCommentListResponse{
		Page:       query.Page,
		TotalCount: page.TotalCount,
		HasMore:    offset+int64(query.Limit) < page.TotalCount,
		Items:      make([]dto.StoreCommentResponse, len(page.Items)),
	}
	for i, comment := range page.Items {
		resp.Items[i] = toStoreCommentResponse(comment)
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, resp)
}

// GetForAdmin godoc
// @Summary      Get a comment for any non-deleted store (admin only)
// @Description  Includes comments on suspended, pending, and unapproved stores. Preserves the public StoreCommentResponse format.
// @Tags         admin-moderation
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Store UUID"
// @Param        commentId path string true "Comment UUID"
// @Success      200 {object} dto.StoreCommentResponse
// @Failure      400 {object} dto.ErrorResponse
// @Failure      401 {object} dto.ErrorResponse
// @Failure      403 {object} dto.ErrorResponse
// @Failure      404 {object} dto.ErrorResponse
// @Router       /admin/stores/{id}/comments/{commentId} [get]
func (h *storeCommentHandler) GetForAdmin(c *gin.Context) {
	comment, err := h.svc.GetForAdmin(c.Request.Context(), c.Param("id"), c.Param("commentId"), c.GetString(bootstrap.CtxKeyUserID))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, toStoreCommentResponse(comment))
}

// ListReportsForOwner godoc
// @Summary      List reported comments for a store owned by the vendor
// @Tags         vendor-stores
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Store UUID"
// @Param        page query int false "Page number (default 1)"
// @Param        limit query int false "Page size, 1-50 (default 20)"
// @Param        status query string false "Filter by report status (pending, reviewed, rejected)"
// @Success      200 {object} dto.StoreCommentReportListResponse
// @Failure      400 {object} dto.ErrorResponse
// @Failure      401 {object} dto.ErrorResponse
// @Failure      403 {object} dto.ErrorResponse
// @Failure      404 {object} dto.ErrorResponse
// @Router       /vendor/stores/{id}/comment-reports [get]
func (h *storeCommentHandler) ListReportsForOwner(c *gin.Context) {
	var query struct {
		Page   int32  `form:"page,default=1" binding:"min=1"`
		Limit  int    `form:"limit,default=20" binding:"min=1,max=50"`
		Status string `form:"status"`
	}
	if err := c.ShouldBindQuery(&query); err != nil {
		abortWithError(c, exception.NewBadRequest("page must be positive and limit must be between 1 and 50", nil))
		return
	}
	offset := (int64(query.Page) - 1) * int64(query.Limit)
	page, err := h.svc.ListReportsForOwner(c.Request.Context(), c.Param("id"), c.GetString(bootstrap.CtxKeyUserID), query.Status, query.Limit, offset)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, toStoreCommentReportListResponse(query.Page, query.Limit, offset, page))
}

// ListReportsForAdmin godoc
// @Summary      List all reported comments (admin only)
// @Tags         admin-moderation
// @Produce      json
// @Security     BearerAuth
// @Param        page query int false "Page number (default 1)"
// @Param        limit query int false "Page size, 1-50 (default 20)"
// @Param        status query string false "Filter by report status (pending, reviewed, rejected)"
// @Param        store_id query string false "Filter by store public UUID"
// @Success      200 {object} dto.StoreCommentReportListResponse
// @Failure      400 {object} dto.ErrorResponse
// @Failure      401 {object} dto.ErrorResponse
// @Failure      403 {object} dto.ErrorResponse
// @Router       /admin/comment-reports [get]
func (h *storeCommentHandler) ListReportsForAdmin(c *gin.Context) {
	var query struct {
		Page    int32  `form:"page,default=1" binding:"min=1"`
		Limit   int    `form:"limit,default=20" binding:"min=1,max=50"`
		Status  string `form:"status"`
		StoreID string `form:"store_id"`
	}
	if err := c.ShouldBindQuery(&query); err != nil {
		abortWithError(c, exception.NewBadRequest("page must be positive and limit must be between 1 and 50", nil))
		return
	}
	offset := (int64(query.Page) - 1) * int64(query.Limit)
	page, err := h.svc.ListReportsForAdmin(c.Request.Context(), query.StoreID, query.Status, query.Limit, offset)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, toStoreCommentReportListResponse(query.Page, query.Limit, offset, page))
}

// ReviewReport godoc
// @Summary      Review or reject a reported comment (admin only)
// @Description  Save a required note and close a pending report. With reviewed status, delete_comment=true also permanently removes the comment, likes, and vendor reply in the same transaction. The report snapshot remains visible to admins and the store owner.
// @Tags         admin-moderation
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Report UUID"
// @Param        request body dto.AdminReviewCommentReportRequest true "Moderation decision and required review note"
// @Success      200 {object} dto.StoreCommentReportItemResponse
// @Failure      400 {object} dto.ErrorResponse
// @Failure      401 {object} dto.ErrorResponse
// @Failure      403 {object} dto.ErrorResponse
// @Failure      404 {object} dto.ErrorResponse
// @Failure      409 {object} dto.ErrorResponse "Report already reviewed"
// @Router       /admin/comment-reports/{id} [patch]
func (h *storeCommentHandler) ReviewReport(c *gin.Context) {
	var req dto.AdminReviewCommentReportRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	item, err := h.svc.ReviewReport(c.Request.Context(), c.Param("id"), c.GetString(bootstrap.CtxKeyUserID), req.Status, req.ReviewNote, req.DeleteComment)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.StoreCommentReportItemResponse(item))
}

func toStoreCommentReportListResponse(pageNum int32, limit int, offset int64, page model.StoreCommentReportPage) dto.StoreCommentReportListResponse {
	items := make([]dto.StoreCommentReportItemResponse, len(page.Items))
	for i, item := range page.Items {
		items[i] = dto.StoreCommentReportItemResponse(item)
	}
	return dto.StoreCommentReportListResponse{
		Items:      items,
		Page:       pageNum,
		HasMore:    offset+int64(limit) < page.TotalCount,
		TotalCount: page.TotalCount,
	}
}
