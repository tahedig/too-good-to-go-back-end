package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	adminservice "github.com/tahedig/too-good-to-go/backend/internal/application/service"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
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
	items := make([]dto.AdminPlanResponse, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, toAdminPlanResponse(item))
	}
	c.JSON(http.StatusOK, dto.AdminPageResponse[dto.AdminPlanResponse]{Items: items, Total: result.Total, Page: result.Page, Limit: result.Limit})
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
	c.JSON(http.StatusCreated, toAdminPlanResponse(*result))
}

// UpdatePlan updates a subscription plan. Setting is_active=false safely deactivates the plan without affecting existing subscriptions.
// @Summary Update subscription plan (admin)
// @Tags admin
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "Plan ID"
// @Param body body dto.AdminPlanUpdateRequest true "Plan update fields"
// @Success 200 {object} dto.AdminPlanResponse
// @Router /admin/finance/plans/{id} [patch]
func (h *adminPanelHandler) UpdatePlan(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 16)
	if err != nil || id < 1 {
		abortWithError(c, exception.NewBadRequest("invalid plan id", nil))
		return
	}
	var req dto.AdminPlanUpdateRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	update := model.AdminPlanUpdate{
		Code: req.Code, NameFa: req.Name, Description: req.Description, MonthlyPrice: req.MonthlyPrice,
		CommissionRate: req.CommissionPercent, MaxStores: req.MaxStores, MaxActiveOffers: req.MaxProducts,
		DurationDays: req.DurationDays, IsActive: req.IsActive,
	}
	result, err := h.svc.UpdatePlan(c.Request.Context(), int16(id), update, adminAudit(c))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, toAdminPlanResponse(*result))
}

func (h *adminPanelHandler) ListSubscriptions(c *gin.Context) {
	page, limit, ok := readAdminPage(c)
	if !ok {
		return
	}
	result, err := h.svc.ListSubscriptions(c.Request.Context(), c.Query("status"), c.Query("search"), page, limit)
	if err != nil {
		abortWithError(c, err)
		return
	}
	adminNoStore(c)
	c.JSON(http.StatusOK, result)
}

// ApproveSubscriptionUpgrade approves a pending subscription upgrade without a request body.
// @Summary Approve subscription upgrade (admin)
// @Tags admin
// @Produce json
// @Security BearerAuth
// @Param id path string true "Subscription public UUID"
// @Success 200 {object} model.AdminSubscription
// @Failure 409 {object} dto.ErrorResponse
// @Router /admin/finance/subscriptions/{id}/approve-upgrade [post]
func (h *adminPanelHandler) ApproveSubscriptionUpgrade(c *gin.Context) {
	result, err := h.svc.ReviewSubscription(c.Request.Context(), c.Param("id"), "active", "", adminAudit(c))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// GetFinanceOverview returns finance KPIs and date window (period_start, period_end) for week/month/quarter.
// @Summary Finance overview (admin)
// @Tags admin
// @Produce json
// @Security BearerAuth
// @Param period query string false "Reporting period" Enums(week,month,quarter) default(month)
// @Success 200 {object} model.AdminFinanceOverview
// @Router /admin/finance/overview [get]
func (h *adminPanelHandler) GetFinanceOverview(c *gin.Context) {
	result, err := h.svc.GetFinanceOverview(c.Request.Context(), c.Query("period"))
	if err != nil {
		abortWithError(c, err)
		return
	}
	adminNoStore(c)
	c.JSON(http.StatusOK, result)
}

// GetFinanceReport returns detailed finance report and date window (period_start, period_end) for week/month/quarter.
// @Summary Finance report (admin)
// @Tags admin
// @Produce json
// @Security BearerAuth
// @Param period query string false "Reporting period" Enums(week,month,quarter) default(month)
// @Success 200 {object} model.AdminFinanceReport
// @Router /admin/finance/reports [get]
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
	result, err := h.svc.ListSettlements(c.Request.Context(), c.Query("status"), c.Query("search"), page, limit)
	if err != nil {
		abortWithError(c, err)
		return
	}
	adminNoStore(c)
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) ApproveSettlement(c *gin.Context) {
	result, err := h.svc.ReviewSettlement(c.Request.Context(), c.Param("id"), "approved", "", "", adminAudit(c))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// RejectSettlement rejects a pending payout.
// @Summary Reject settlement (admin)
// @Tags admin
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Payout public UUID"
// @Param body body dto.AdminRejectSettlementRequest true "Rejection reason"
// @Success 200 {object} model.AdminSettlement
// @Router /admin/finance/settlements/{id}/reject [post]
func (h *adminPanelHandler) RejectSettlement(c *gin.Context) {
	var req dto.AdminRejectSettlementRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	result, err := h.svc.ReviewSettlement(c.Request.Context(), c.Param("id"), "rejected", "", req.Reason, adminAudit(c))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// CompleteSettlement marks an approved payout paid.
// @Summary Complete settlement (admin)
// @Tags admin
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Payout public UUID"
// @Param body body dto.AdminCompleteSettlementRequest true "Bank reference"
// @Success 200 {object} model.AdminSettlement
// @Router /admin/finance/settlements/{id}/complete [post]
func (h *adminPanelHandler) CompleteSettlement(c *gin.Context) {
	var req dto.AdminCompleteSettlementRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	result, err := h.svc.ReviewSettlement(c.Request.Context(), c.Param("id"), "paid", req.ReferenceCode, "", adminAudit(c))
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

// SetCommission updates the platform default and category overrides atomically.
// @Summary Update commission settings (admin)
// @Tags admin
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param body body dto.AdminCommissionRequest true "Commission settings"
// @Success 200 {object} model.AdminCommission
// @Router /admin/finance/commission [patch]
func (h *adminPanelHandler) SetCommission(c *gin.Context) {
	var req dto.AdminCommissionRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	if req.DefaultPercent == nil && len(req.CategoryOverrides) == 0 {
		abortWithError(c, exception.NewBadRequest("هیچ تنظیم کمیسیونی ارسال نشده است", nil))
		return
	}
	overrides := make([]model.AdminCommissionOverride, 0, len(req.CategoryOverrides))
	for _, value := range req.CategoryOverrides {
		overrides = append(overrides, model.AdminCommissionOverride{CategoryID: value.CategoryID, Percent: value.Percent})
	}
	result, err := h.svc.SetCommission(c.Request.Context(), req.DefaultPercent, overrides, adminAudit(c))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// ListTickets returns paginated support tickets with global status summary counts (unaffected by status filter).
// @Summary List support tickets (admin)
// @Tags admin
// @Produce json
// @Security BearerAuth
// @Param status query string false "Filter by ticket status" Enums(open,in_progress,resolved)
// @Param search query string false "Search subject, body, user name, or phone"
// @Param page query int false "1-based page" default(1)
// @Param limit query int false "Items per page (1-100)" default(20)
// @Success 200 {object} dto.AdminTicketListResponse
// @Router /admin/support/tickets [get]
func (h *adminPanelHandler) ListTickets(c *gin.Context) {
	page, limit, ok := readAdminPage(c)
	if !ok {
		return
	}
	result, err := h.svc.ListTickets(c.Request.Context(), c.Query("status"), c.Query("search"), page, limit)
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

// UpdateTicket replies to a support ticket and updates its status.
// @Summary Reply to support ticket (admin)
// @Tags admin
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path string true "Ticket public UUID"
// @Param body body dto.AdminTicketUpdateRequest true "Reply and status"
// @Success 200 {object} model.AdminTicket
// @Router /admin/support/tickets/{id}/reply [post]
func (h *adminPanelHandler) UpdateTicket(c *gin.Context) {
	var req dto.AdminTicketUpdateRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	result, err := h.svc.UpdateTicket(c.Request.Context(), c.Param("id"), req.Status, req.Reply, adminAudit(c))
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

// UpdateSetting atomically updates the provided platform settings.
// @Summary Update admin settings
// @Tags admin
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param body body dto.AdminSettingsUpdateRequest true "Settings"
// @Success 200 {object} model.AdminSettings
// @Router /admin/settings [patch]
func (h *adminPanelHandler) UpdateSetting(c *gin.Context) {
	var req dto.AdminSettingsUpdateRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	values := make(map[string]json.RawMessage)
	if req.SupportPhone != nil {
		raw, _ := json.Marshal(*req.SupportPhone)
		values["support_phone"] = raw
	}
	if req.CancelWindowHours != nil {
		raw, _ := json.Marshal(*req.CancelWindowHours)
		values["cancel_window_hours"] = raw
	}
	if req.MaintenanceMode != nil {
		raw, _ := json.Marshal(*req.MaintenanceMode)
		values["maintenance_mode"] = raw
	}
	result, err := h.svc.UpdateSettings(c.Request.Context(), values, adminAudit(c))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *adminPanelHandler) ListActivity(c *gin.Context) {
	page, limit, ok := readAdminPage(c)
	if !ok {
		return
	}
	result, err := h.svc.ListActivity(c.Request.Context(), c.Query("search"), page, limit)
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
			abortWithError(c, exception.NewBadRequest("پارامتر صفحه‌بندی نامعتبر است", []exception.FieldError{{Field: name, Message: "باید عدد صحیح باشد"}}))
			return 0, 0, false
		}
		*target = value
	}
	page, limit, fields := adminservice.ParseAdminPagination(page, limit)
	if len(fields) > 0 {
		abortWithError(c, exception.NewBadRequest("پارامتر صفحه‌بندی نامعتبر است", fields))
		return 0, 0, false
	}
	return page, limit, true
}

func adminAudit(c *gin.Context) model.AdminAudit {
	return model.AdminAudit{
		AdminPublicID: c.GetString(bootstrap.CtxKeyUserID),
		IP:            c.ClientIP(),
		UserAgent:     c.Request.UserAgent(),
		RequestID:     c.GetString(bootstrap.CtxKeyRequestID),
	}
}

func toAdminPlan(req dto.AdminPlanRequest) model.AdminPlan {
	maxStores := req.MaxStores
	if maxStores == 0 {
		maxStores = 1
	}
	duration := req.DurationDays
	if duration == 0 {
		duration = 30
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	return model.AdminPlan{
		Code: req.Code, NameFa: req.Name, Description: req.Description,
		MonthlyPrice: req.MonthlyPrice, CommissionRate: req.CommissionPercent,
		MaxStores: maxStores, MaxActiveOffers: req.MaxProducts,
		DurationDays: duration, IsActive: isActive,
	}
}

func toAdminPlanResponse(item model.AdminPlan) dto.AdminPlanResponse {
	return dto.AdminPlanResponse{
		ID: item.ID, Code: item.Code, Name: item.NameFa, Description: item.Description,
		MonthlyPrice: item.MonthlyPrice, CommissionPercent: item.CommissionRate,
		MaxProducts: item.MaxActiveOffers, MaxStores: item.MaxStores,
		DurationDays: item.DurationDays, IsActive: item.IsActive,
		CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
	}
}

func adminNoStore(c *gin.Context) { c.Header("Cache-Control", "no-store") }
