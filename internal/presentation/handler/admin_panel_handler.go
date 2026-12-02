package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware"
)

type adminPanelHandler struct {
	svc serviceinterface.AdminPanelService
}

func NewAdminPanelHandler(svc serviceinterface.AdminPanelService) handlerinterface.AdminPanelHandler {
	return &adminPanelHandler{svc: svc}
}

func (h *adminPanelHandler) ListPlans(c *gin.Context) {
	page, limit, ok := readAdminPage(c)
	if !ok {
		return
	}
	result, err := h.svc.ListPlans(c.Request.Context(), page, limit)
	if err != nil {
		abortWithError(c, err)
		return
	}
	adminNoStore(c)
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) CreatePlan(c *gin.Context) {
	var req dto.AdminPlanRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	item := toAdminPlan(req)
	result, err := h.svc.SavePlan(c.Request.Context(), item, adminAudit(c))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusCreated, result)
}

func (h *adminPanelHandler) UpdatePlan(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 16)
	if err != nil || id < 1 {
		abortWithError(c, exception.NewBadRequest("invalid plan id", nil))
		return
	}
	var req dto.AdminPlanRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	item := toAdminPlan(req)
	item.ID = int16(id)
	result, err := h.svc.SavePlan(c.Request.Context(), item, adminAudit(c))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) ListSubscriptions(c *gin.Context) {
	page, limit, ok := readAdminPage(c)
	if !ok {
		return
	}
	result, err := h.svc.ListSubscriptions(c.Request.Context(), c.Query("status"), page, limit)
	if err != nil {
		abortWithError(c, err)
		return
	}
	adminNoStore(c)
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) ReviewSubscription(c *gin.Context) {
	var req dto.AdminReviewRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	if req.Status == "" && c.FullPath() == "/admin/finance/subscriptions/:id/approve-upgrade" {
		req.Status = "active"
	}
	result, err := h.svc.ReviewSubscription(c.Request.Context(), c.Param("id"), req.Status, req.Note, adminAudit(c))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) GetFinanceOverview(c *gin.Context) {
	result, err := h.svc.GetFinanceOverview(c.Request.Context(), c.Query("period"))
	if err != nil {
		abortWithError(c, err)
		return
	}
	adminNoStore(c)
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) GetFinanceReport(c *gin.Context) {
	result, err := h.svc.GetFinanceReport(c.Request.Context(), c.Query("period"))
	if err != nil {
		abortWithError(c, err)
		return
	}
	adminNoStore(c)
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) ListTransactions(c *gin.Context) {
	page, limit, ok := readAdminPage(c)
	if !ok {
		return
	}
	result, err := h.svc.ListTransactions(c.Request.Context(), c.Query("search"), page, limit)
	if err != nil {
		abortWithError(c, err)
		return
	}
	adminNoStore(c)
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) ListSettlements(c *gin.Context) {
	page, limit, ok := readAdminPage(c)
	if !ok {
		return
	}
	result, err := h.svc.ListSettlements(c.Request.Context(), c.Query("status"), page, limit)
	if err != nil {
		abortWithError(c, err)
		return
	}
	adminNoStore(c)
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) ReviewSettlement(c *gin.Context) {
	var req dto.AdminReviewRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	if req.Status == "" {
		switch c.FullPath() {
		case "/admin/finance/settlements/:id/approve":
			req.Status = "approved"
		case "/admin/finance/settlements/:id/reject":
			req.Status = "rejected"
		case "/admin/finance/settlements/:id/complete":
			req.Status = "paid"
		}
	}
	result, err := h.svc.ReviewSettlement(c.Request.Context(), c.Param("id"), req.Status, req.BankReference, req.RejectionReason, adminAudit(c))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) GetCommission(c *gin.Context) {
	result, err := h.svc.GetCommission(c.Request.Context())
	if err != nil {
		abortWithError(c, err)
		return
	}
	adminNoStore(c)
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) SetCommission(c *gin.Context) {
	var req dto.AdminCommissionRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	result, err := h.svc.SetCommission(c.Request.Context(), req.DefaultRate, req.CategoryID, req.Rate, adminAudit(c))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) ListTickets(c *gin.Context) {
	page, limit, ok := readAdminPage(c)
	if !ok {
		return
	}
	result, err := h.svc.ListTickets(c.Request.Context(), c.Query("status"), page, limit)
	if err != nil {
		abortWithError(c, err)
		return
	}
	adminNoStore(c)
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) GetTicket(c *gin.Context) {
	result, err := h.svc.GetTicket(c.Request.Context(), c.Param("id"))
	if err != nil {
		abortWithError(c, err)
		return
	}
	adminNoStore(c)
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) UpdateTicket(c *gin.Context) {
	var req dto.AdminTicketUpdateRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	result, err := h.svc.UpdateTicket(c.Request.Context(), c.Param("id"), req.Status, req.Message, adminAudit(c))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) ListSettings(c *gin.Context) {
	result, err := h.svc.ListSettings(c.Request.Context())
	if err != nil {
		abortWithError(c, err)
		return
	}
	adminNoStore(c)
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) UpdateSetting(c *gin.Context) {
	var req dto.AdminSettingsUpdateRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	values := make(map[string]any)
	for key, value := range map[string]any{
		"support_phone":       req.SupportPhone,
		"cancel_window_hours": req.CancelWindowHours,
		"maintenance_mode":    req.MaintenanceMode,
	} {
		if value == nil {
			continue
		}
		raw, err := json.Marshal(value)
		if err != nil {
			abortWithError(c, err)
			return
		}
		result, err := h.svc.UpdateSetting(c.Request.Context(), key, raw, adminAudit(c))
		if err != nil {
			abortWithError(c, err)
			return
		}
		values[key] = result.Value
	}
	c.JSON(http.StatusOK, values)
}

func (h *adminPanelHandler) ListActivity(c *gin.Context) {
	page, limit, ok := readAdminPage(c)
	if !ok {
		return
	}
	result, err := h.svc.ListActivity(c.Request.Context(), page, limit)
	if err != nil {
		abortWithError(c, err)
		return
	}
	adminNoStore(c)
	c.JSON(http.StatusOK, result)
}

func readAdminPage(c *gin.Context) (int, int, bool) {
	page, limit := 1, 20
	for name, target := range map[string]*int{"page": &page, "limit": &limit} {
		raw, exists := c.GetQuery(name)
		if !exists {
			continue
		}
		value, err := strconv.Atoi(raw)
		if err != nil {
			abortWithError(c, exception.NewBadRequest("invalid pagination", []exception.FieldError{{Field: name, Message: "must be an integer"}}))
			return 0, 0, false
		}
		*target = value
	}
	return page, limit, true
}

func adminAudit(c *gin.Context) model.AdminAudit {
	adminID, _ := middleware.UserID(c)
	if adminID == 0 {
		if value, ok := c.Get(bootstrap.CtxKeyUserID); ok {
			switch id := value.(type) {
			case int64:
				adminID = id
			case int:
				adminID = int64(id)
			}
		}
	}
	return model.AdminAudit{
		AdminUserID: adminID,
		IP:          c.ClientIP(),
		UserAgent:   c.Request.UserAgent(),
		RequestID:   c.GetString(bootstrap.CtxKeyRequestID),
	}
}

func toAdminPlan(req dto.AdminPlanRequest) model.AdminPlan {
	return model.AdminPlan{
		Code: req.Code, NameFa: req.NameFa, Description: req.Description,
		MonthlyPrice: req.MonthlyPrice, CommissionRate: req.CommissionRate,
		MaxStores: req.MaxStores, MaxActiveOffers: req.MaxActiveOffers,
		DurationDays: req.DurationDays, IsActive: req.IsActive,
	}
}

func adminNoStore(c *gin.Context) { c.Header("Cache-Control", "no-store") }
