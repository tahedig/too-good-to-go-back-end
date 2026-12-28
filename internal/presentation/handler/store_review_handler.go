package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
)

type storeReviewHandler struct {
	svc serviceinterface.StoreReviewService
}

func NewStoreReviewHandler(svc serviceinterface.StoreReviewService) handlerinterface.StoreReviewHandler {
	return &storeReviewHandler{svc: svc}
}

// List godoc
// @Summary      List reviews and rating summary for an approved store
// @Description  Reviews are newest first. The count and average cover all verified reviews for the store.
// @Tags         store-reviews
// @Produce      json
// @Param        id path string true "Store UUID"
// @Param        page query int false "Page number (default 1)"
// @Param        limit query int false "Page size, 1-50 (default 20)"
// @Success      200 {object} dto.StoreReviewListResponse
// @Failure      400 {object} dto.ErrorResponse
// @Failure      404 {object} dto.ErrorResponse
// @Router       /stores/{id}/reviews [get]
func (h *storeReviewHandler) List(c *gin.Context) {
	var query struct {
		Page  int32 `form:"page,default=1"`
		Limit int   `form:"limit,default=20"`
	}
	if err := c.ShouldBindQuery(&query); err != nil {
		abortWithError(c, exception.NewBadRequest("page and limit must be integers", nil))
		return
	}

	page, err := h.svc.List(c.Request.Context(), c.Param("id"), query.Page, query.Limit)
	if err != nil {
		abortWithError(c, err)
		return
	}
	response := dto.StoreReviewListResponse{
		Items:       make([]dto.StoreReviewResponse, len(page.Items)),
		RatingAvg:   page.RatingAvg,
		RatingCount: page.RatingCount,
		Page:        query.Page,
		HasMore:     int64(query.Page)*int64(query.Limit) < page.RatingCount,
	}
	for i, review := range page.Items {
		response.Items[i] = dto.StoreReviewResponse(review)
	}
	c.JSON(http.StatusOK, response)
}

// ListForAdmin godoc
// @Summary      List reviews and rating summary for any non-deleted store (admin only)
// @Description  Includes reviews on suspended, pending, and unapproved stores. Preserves the public StoreReviewListResponse format.
// @Tags         admin-moderation
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Store UUID"
// @Param        page query int false "Page number (default 1)"
// @Param        limit query int false "Page size, 1-50 (default 20)"
// @Success      200 {object} dto.StoreReviewListResponse
// @Failure      400 {object} dto.ErrorResponse
// @Failure      401 {object} dto.ErrorResponse
// @Failure      403 {object} dto.ErrorResponse
// @Failure      404 {object} dto.ErrorResponse
// @Router       /admin/stores/{id}/reviews [get]
func (h *storeReviewHandler) ListForAdmin(c *gin.Context) {
	var query struct {
		Page  int32 `form:"page,default=1"`
		Limit int   `form:"limit,default=20"`
	}
	if err := c.ShouldBindQuery(&query); err != nil {
		abortWithError(c, exception.NewBadRequest("page and limit must be integers", nil))
		return
	}

	page, err := h.svc.ListForAdmin(c.Request.Context(), c.Param("id"), query.Page, query.Limit)
	if err != nil {
		abortWithError(c, err)
		return
	}
	response := dto.StoreReviewListResponse{
		Items:       make([]dto.StoreReviewResponse, len(page.Items)),
		RatingAvg:   page.RatingAvg,
		RatingCount: page.RatingCount,
		Page:        query.Page,
		HasMore:     int64(query.Page)*int64(query.Limit) < page.RatingCount,
	}
	for i, review := range page.Items {
		response.Items[i] = dto.StoreReviewResponse(review)
	}
	c.JSON(http.StatusOK, response)
}

// Get godoc
// @Summary      Get the signed-in customer's review of their order
// @Tags         store-reviews
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Order UUID"
// @Success      200 {object} dto.StoreReviewResponse
// @Failure      400 {object} dto.ErrorResponse
// @Failure      401 {object} dto.ErrorResponse
// @Failure      403 {object} dto.ErrorResponse
// @Failure      404 {object} dto.ErrorResponse
// @Router       /orders/{id}/review [get]
func (h *storeReviewHandler) Get(c *gin.Context) {
	review, err := h.svc.Get(c.Request.Context(), c.Param("id"), c.GetString(bootstrap.CtxKeyUserID))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, dto.StoreReviewResponse(review))
}

// Create godoc
// @Summary      Review an order completed by the signed-in customer
// @Description  Each completed order may have one review. The rating is mandatory and the text is optional.
// @Tags         store-reviews
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Order UUID"
// @Param        request body dto.StoreReviewCreateRequest true "Rating and optional review text"
// @Success      201 {object} dto.StoreReviewResponse
// @Failure      400 {object} dto.ErrorResponse
// @Failure      401 {object} dto.ErrorResponse
// @Failure      403 {object} dto.ErrorResponse
// @Failure      404 {object} dto.ErrorResponse
// @Failure      409 {object} dto.ErrorResponse "Order is incomplete or already has a review"
// @Router       /orders/{id}/review [post]
func (h *storeReviewHandler) Create(c *gin.Context) {
	var req dto.StoreReviewCreateRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	review, err := h.svc.Create(c.Request.Context(), c.Param("id"), c.GetString(bootstrap.CtxKeyUserID), req.Rating, req.Body)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.Header("Location", "/orders/"+c.Param("id")+"/review")
	c.JSON(http.StatusCreated, dto.StoreReviewResponse(review))
}

// Update godoc
// @Summary      Edit the signed-in customer's review
// @Description  Omitted fields retain their values. An empty body string clears the review text.
// @Tags         store-reviews
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "Order UUID"
// @Param        request body dto.StoreReviewUpdateRequest true "Rating, review text, or both"
// @Success      200 {object} dto.StoreReviewResponse
// @Failure      400 {object} dto.ErrorResponse
// @Failure      401 {object} dto.ErrorResponse
// @Failure      403 {object} dto.ErrorResponse
// @Failure      404 {object} dto.ErrorResponse
// @Router       /orders/{id}/review [patch]
func (h *storeReviewHandler) Update(c *gin.Context) {
	var req dto.StoreReviewUpdateRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	review, err := h.svc.Update(c.Request.Context(), c.Param("id"), c.GetString(bootstrap.CtxKeyUserID), model.StoreReviewUpdate(req))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.StoreReviewResponse(review))
}

// Delete godoc
// @Summary      Delete the signed-in customer's review
// @Tags         store-reviews
// @Security     BearerAuth
// @Param        id path string true "Order UUID"
// @Success      204
// @Failure      400 {object} dto.ErrorResponse
// @Failure      401 {object} dto.ErrorResponse
// @Failure      403 {object} dto.ErrorResponse
// @Failure      404 {object} dto.ErrorResponse
// @Router       /orders/{id}/review [delete]
func (h *storeReviewHandler) Delete(c *gin.Context) {
	if err := h.svc.Delete(c.Request.Context(), c.Param("id"), c.GetString(bootstrap.CtxKeyUserID)); err != nil {
		abortWithError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
