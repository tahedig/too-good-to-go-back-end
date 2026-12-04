package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
)

type vendorOfferHandler struct {
	svc serviceinterface.VendorOfferService
}

// NewVendorOfferHandler creates a VendorOfferHandler.
func NewVendorOfferHandler(svc serviceinterface.VendorOfferService) handlerinterface.VendorOfferHandler {
	return &vendorOfferHandler{svc: svc}
}

// ListOffers godoc
// @Summary      List vendor store offers
// @Tags         vendor-offers
// @Produce      json
// @Security     BearerAuth
// @Param        id     path  string true  "Store ID"
// @Param        status query string false "Filter by status"
// @Param        page   query int    false "Page number"
// @Param        limit  query int    false "Items per page"
// @Success      200 {object} dto.VendorOfferListResponse
// @Router       /vendor/stores/{id}/offers [get]
func (h *vendorOfferHandler) ListOffers(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	res, err := h.svc.ListByStore(c.Request.Context(), userID, c.Param("id"), c.Query("status"), page, limit)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// CreateOffer godoc
// @Summary      Create a vendor offer
// @Tags         vendor-offers
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        id   path string true "Store ID"
// @Param        body body dto.CreateVendorOfferRequest true "Offer payload"
// @Success      201 {object} dto.VendorOfferResponse
// @Router       /vendor/stores/{id}/offers [post]
func (h *vendorOfferHandler) CreateOffer(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	var req dto.CreateVendorOfferRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	res, err := h.svc.Create(c.Request.Context(), userID, c.Param("id"), req)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

// GetOffer godoc
// @Summary      Get a vendor offer
// @Tags         vendor-offers
// @Produce      json
// @Security     BearerAuth
// @Param        offerId path string true "Offer ID"
// @Success      200 {object} dto.VendorOfferResponse
// @Router       /vendor/offers/{offerId} [get]
func (h *vendorOfferHandler) GetOffer(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	res, err := h.svc.GetByID(c.Request.Context(), userID, c.Param("offerId"))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// UpdateOffer godoc
// @Summary      Update a vendor offer
// @Tags         vendor-offers
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        offerId path string true "Offer ID"
// @Param        body    body dto.UpdateVendorOfferRequest true "Offer update payload"
// @Success      200 {object} dto.VendorOfferResponse
// @Router       /vendor/offers/{offerId} [patch]
func (h *vendorOfferHandler) UpdateOffer(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	var req dto.UpdateVendorOfferRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	res, err := h.svc.Update(c.Request.Context(), userID, c.Param("offerId"), req)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// DeleteOffer godoc
// @Summary      Delete a vendor offer
// @Tags         vendor-offers
// @Security     BearerAuth
// @Param        offerId path string true "Offer ID"
// @Success      204
// @Router       /vendor/offers/{offerId} [delete]
func (h *vendorOfferHandler) DeleteOffer(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	if err := h.svc.Delete(c.Request.Context(), userID, c.Param("offerId")); err != nil {
		abortWithError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// PublishOffer godoc
// @Summary      Publish a vendor offer
// @Tags         vendor-offers
// @Produce      json
// @Security     BearerAuth
// @Param        offerId path string true "Offer ID"
// @Success      200 {object} dto.VendorOfferResponse
// @Router       /vendor/offers/{offerId}/publish [post]
func (h *vendorOfferHandler) PublishOffer(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	res, err := h.svc.Publish(c.Request.Context(), userID, c.Param("offerId"))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// UnpublishOffer godoc
// @Summary      Unpublish a vendor offer
// @Tags         vendor-offers
// @Produce      json
// @Security     BearerAuth
// @Param        offerId path string true "Offer ID"
// @Success      200 {object} dto.VendorOfferResponse
// @Router       /vendor/offers/{offerId}/unpublish [post]
func (h *vendorOfferHandler) UnpublishOffer(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	res, err := h.svc.Unpublish(c.Request.Context(), userID, c.Param("offerId"))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
