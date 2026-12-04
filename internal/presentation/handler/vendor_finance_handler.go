package handler

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
)

type vendorFinanceHandler struct {
	svc serviceinterface.VendorFinanceService
}

// NewVendorFinanceHandler creates a VendorFinanceHandler.
func NewVendorFinanceHandler(svc serviceinterface.VendorFinanceService) handlerinterface.VendorFinanceHandler {
	return &vendorFinanceHandler{svc: svc}
}

func (h *vendorFinanceHandler) GetOverview(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	res, err := h.svc.GetOverview(c.Request.Context(), userID, c.Query("store_id"))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *vendorFinanceHandler) ListTransactions(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	q, err := parseFinanceQuery(c)
	if err != nil {
		abortWithError(c, err)
		return
	}
	res, err := h.svc.ListTransactions(c.Request.Context(), userID, q)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *vendorFinanceHandler) ListPlans(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	res, err := h.svc.ListPlans(c.Request.Context(), userID)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *vendorFinanceHandler) RequestPlanUpgrade(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	var req dto.PlanUpgradeRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	res, err := h.svc.RequestPlanUpgrade(c.Request.Context(), userID, req)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

func (h *vendorFinanceHandler) ListSettlements(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	q, err := parseFinanceQuery(c)
	if err != nil {
		abortWithError(c, err)
		return
	}
	res, err := h.svc.ListSettlements(c.Request.Context(), userID, q)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *vendorFinanceHandler) RequestPayout(c *gin.Context) {
	userID := c.GetString(bootstrap.CtxKeyUserID)
	if userID == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}
	var req dto.CreatePayoutRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}
	res, err := h.svc.RequestPayout(c.Request.Context(), userID, req)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusCreated, res)
}

func parseFinanceQuery(c *gin.Context) (serviceinterface.VendorFinanceQuery, error) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	var from, to *time.Time
	if s := c.Query("from"); s != "" {
		t, err := parseFinanceDate(s, false)
		if err != nil {
			return serviceinterface.VendorFinanceQuery{}, exception.NewBadRequest("invalid from date", []exception.FieldError{{
				Field: "from", Message: "expected YYYY-MM-DD or RFC3339",
			}})
		}
		from = &t
	}
	if s := c.Query("to"); s != "" {
		t, err := parseFinanceDate(s, true)
		if err != nil {
			return serviceinterface.VendorFinanceQuery{}, exception.NewBadRequest("invalid to date", []exception.FieldError{{
				Field: "to", Message: "expected YYYY-MM-DD or RFC3339",
			}})
		}
		to = &t
	}
	return serviceinterface.VendorFinanceQuery{
		StoreID: c.Query("store_id"),
		From:    from,
		To:      to,
		Status:  c.Query("status"),
		Page:    page,
		Limit:   limit,
	}, nil
}

func parseFinanceDate(s string, endOfDay bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC(), nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, err
	}
	if endOfDay {
		t = t.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	}
	return t.UTC(), nil
}
