package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
)

type accountPreferencesHandler struct {
	svc serviceinterface.AccountPreferencesService
}

func NewAccountPreferencesHandler(svc serviceinterface.AccountPreferencesService) handlerinterface.AccountPreferencesHandler {
	return &accountPreferencesHandler{svc: svc}
}

// Get godoc
// @Summary      Get authenticated account notification preferences
// @Description  Customers receive {notifications_enabled, pickup_reminders_enabled}. Vendors receive {new_order_notifications_enabled, pickup_reminders_enabled}.
// @Tags         account
// @Produce      json
// @Security     BearerAuth
// @Success      200 {object} dto.CustomerPreferencesResponse
// @Failure      401 {object} dto.ErrorResponse
// @Router       /account/preferences [get]
func (h *accountPreferencesHandler) Get(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	prefs, err := h.svc.Get(c.Request.Context(), userID)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, formatPreferencesResponse(enum.Role(c.GetString(bootstrap.CtxKeyUserRole)), prefs))
}

// Update godoc
// @Summary      Update authenticated account notification preferences
// @Description  Customers update notifications_enabled / pickup_reminders_enabled. Vendors update new_order_notifications_enabled / pickup_reminders_enabled.
// @Tags         account
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body body dto.UpdateAccountPreferencesRequest true "Preferences update payload"
// @Success      200 {object} dto.CustomerPreferencesResponse
// @Failure      400 {object} dto.ErrorResponse
// @Failure      401 {object} dto.ErrorResponse
// @Router       /account/preferences [patch]
func (h *accountPreferencesHandler) Update(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	var req dto.UpdateAccountPreferencesRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	role := enum.Role(c.GetString(bootstrap.CtxKeyUserRole))
	prefs, err := h.svc.Update(c.Request.Context(), userID, role, model.AccountPreferencesUpdate(req))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, formatPreferencesResponse(role, prefs))
}

func formatPreferencesResponse(role enum.Role, prefs model.AccountPreferences) any {
	if role == enum.RoleVendor {
		return dto.VendorPreferencesResponse{
			NewOrderNotificationsEnabled: prefs.NewOrderNotificationsEnabled,
			PickupRemindersEnabled:       prefs.PickupRemindersEnabled,
		}
	}
	return dto.CustomerPreferencesResponse{
		NotificationsEnabled:   prefs.NotificationsEnabled,
		PickupRemindersEnabled: prefs.PickupRemindersEnabled,
	}
}
