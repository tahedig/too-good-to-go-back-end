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

type profileHandler struct {
	svc serviceinterface.ProfileService
}

// NewProfileHandler creates a ProfileHandler.
func NewProfileHandler(svc serviceinterface.ProfileService) handlerinterface.ProfileHandler {
	return &profileHandler{svc: svc}
}

// GetProfile godoc
// @Summary   Get the customer profile
// @Tags      customer
// @Produce   json
// @Security  BearerAuth
// @Success   200 {object} dto.ProfileResponse
// @Failure   401 {object} dto.ErrorResponse
// @Failure   403 {object} dto.ErrorResponse
// @Router    /customer/profile [get]
func (h *profileHandler) GetProfile(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}

	user, err := h.svc.Get(c.Request.Context(), userID)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, toProfileResponse(user))
}

// UpdateProfile godoc
// @Summary   Update the customer profile
// @Tags      customer
// @Accept    json
// @Produce   json
// @Security  BearerAuth
// @Param     body body dto.UpdateProfileRequest true "Profile update payload"
// @Success   200 {object} dto.ProfileResponse
// @Failure   400 {object} dto.ErrorResponse
// @Failure   401 {object} dto.ErrorResponse
// @Failure   403 {object} dto.ErrorResponse
// @Router    /customer/profile [patch]
func (h *profileHandler) UpdateProfile(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}

	var req dto.UpdateProfileRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	user, err := h.svc.UpdateProfile(c.Request.Context(), userID, req.DisplayName, req.LocationName, req.Latitude, req.Longitude)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, toProfileResponse(user))
}

// GetLocation godoc
// @Summary   Get the customer's preferred location
// @Tags      customer
// @Produce   json
// @Security  BearerAuth
// @Success   200 {object} dto.CustomerLocationResponse
// @Failure   401 {object} dto.ErrorResponse
// @Failure   403 {object} dto.ErrorResponse
// @Router    /customer/location [get]
func (h *profileHandler) GetLocation(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}

	user, err := h.svc.Get(c.Request.Context(), userID)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.CustomerLocationResponse{
		LocationName: user.LocationName,
		Latitude:     user.Latitude,
		Longitude:    user.Longitude,
	})
}

// UpdateLocation godoc
// @Summary   Update the customer's preferred location
// @Tags      customer
// @Accept    json
// @Produce   json
// @Security  BearerAuth
// @Param     body body dto.UpdateCustomerLocationRequest true "Preferred location payload"
// @Success   200 {object} dto.CustomerLocationResponse
// @Failure   400 {object} dto.ErrorResponse
// @Failure   401 {object} dto.ErrorResponse
// @Failure   403 {object} dto.ErrorResponse
// @Router    /customer/location [put]
func (h *profileHandler) UpdateLocation(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}

	var req dto.UpdateCustomerLocationRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	user, err := h.svc.UpdateLocation(c.Request.Context(), userID, req.LocationName, req.Latitude, req.Longitude)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.CustomerLocationResponse{
		LocationName: user.LocationName,
		Latitude:     user.Latitude,
		Longitude:    user.Longitude,
	})
}

// GetAdminProfile godoc
// @Summary   Get the authenticated admin profile
// @Tags      admin
// @Produce   json
// @Security  BearerAuth
// @Success   200 {object} dto.AdminProfileResponse
// @Failure   401 {object} dto.ErrorResponse
// @Failure   403 {object} dto.ErrorResponse
// @Router    /admin/profile [get]
func (h *profileHandler) GetAdminProfile(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	user, err := h.svc.Get(c.Request.Context(), userID)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.AdminProfileResponse{
		UserID:      user.ID,
		DisplayName: user.FullName,
		Phone:       user.Phone,
		Role:        string(user.Role),
	})
}

// UpdateAdminProfile godoc
// @Summary   Update the authenticated admin's display name
// @Description Phone and role are read-only and protected from updates.
// @Tags      admin
// @Accept    json
// @Produce   json
// @Security  BearerAuth
// @Param     body body dto.UpdateAdminProfileRequest true "Display name update payload"
// @Success   200 {object} dto.AdminProfileResponse
// @Failure   400 {object} dto.ErrorResponse
// @Failure   401 {object} dto.ErrorResponse
// @Failure   403 {object} dto.ErrorResponse
// @Router    /admin/profile [patch]
func (h *profileHandler) UpdateAdminProfile(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	var req dto.UpdateAdminProfileRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	user, err := h.svc.UpdateFullName(c.Request.Context(), userID, req.DisplayName)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.AdminProfileResponse{
		UserID:      user.ID,
		DisplayName: user.FullName,
		Phone:       user.Phone,
		Role:        string(user.Role),
	})
}

func toProfileResponse(user *model.User) dto.ProfileResponse {
	return dto.ProfileResponse{
		UserID:       user.ID,
		DisplayName:  user.FullName,
		Phone:        user.Phone,
		LocationName: user.LocationName,
		Latitude:     user.Latitude,
		Longitude:    user.Longitude,
	}
}
