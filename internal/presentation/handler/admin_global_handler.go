package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
)

type adminGlobalHandler struct {
	svc serviceinterface.AdminGlobalService
}

func NewAdminGlobalHandler(svc serviceinterface.AdminGlobalService) handlerinterface.AdminGlobalHandler {
	return &adminGlobalHandler{svc: svc}
}

// ListOffers lists platform offers for the administrator panel.
// @Summary Global offers list (admin)
// @Tags admin
// @Produce json
// @Security BearerAuth
// @Param search query string false "Search offer, store, or owner"
// @Param status query string false "Offer status"
// @Param category query int false "Category ID"
// @Param page query int false "1-based page"
// @Param limit query int false "Items per page (1-100)"
// @Success 200 {object} dto.AdminGlobalOfferListResponse
// @Router /admin/offers [get]
func (h *adminGlobalHandler) ListOffers(c *gin.Context) {
	page, err := h.svc.ListOffers(c.Request.Context(), adminGlobalListInput(c))
	if err != nil {
		abortWithError(c, err)
		return
	}
	items := make([]dto.AdminOfferResponse, 0, len(page.Items))
	for i := range page.Items {
		items = append(items, toAdminOfferResponse(&page.Items[i]))
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, dto.AdminGlobalOfferListResponse{
		Items: items, Total: page.Total, Page: page.Page, Limit: page.Limit,
		Summary: dto.AdminGlobalOfferSummaryResponse{
			Total: page.Summary.Total, Draft: page.Summary.Draft, Active: page.Summary.Active,
			Inactive: page.Summary.Inactive, SoldOut: page.Summary.SoldOut,
			Expired: page.Summary.Expired, Cancelled: page.Summary.Cancelled,
			ActiveOffers: page.Summary.ActiveOffers, AvailablePacks: page.Summary.AvailablePacks,
			ReservedPacks: page.Summary.ReservedPacks,
		},
	})
}

// ListOrders lists platform orders for the administrator panel.
// @Summary Global orders list (admin)
// @Tags admin
// @Produce json
// @Security BearerAuth
// @Param search query string false "Search order, customer, or store"
// @Param status query string false "Order status"
// @Param store_id query string false "Store public UUID"
// @Param vendor_id query string false "Vendor public UUID"
// @Param date query string false "Asia/Tehran date YYYY-MM-DD"
// @Param page query int false "1-based page"
// @Param limit query int false "Items per page (1-100)"
// @Success 200 {object} dto.AdminGlobalOrderListResponse
// @Router /admin/orders [get]
func (h *adminGlobalHandler) ListOrders(c *gin.Context) {
	page, err := h.svc.ListOrders(c.Request.Context(), adminGlobalListInput(c))
	if err != nil {
		abortWithError(c, err)
		return
	}
	items := make([]dto.AdminGlobalOrderResponse, 0, len(page.Items))
	for _, order := range page.Items {
		items = append(items, dto.AdminGlobalOrderResponse{
			ID: order.ID, StoreID: order.StoreID, StoreName: order.StoreName,
			CustomerID: order.CustomerID, CustomerName: order.CustomerName,
			Quantity: order.Quantity, TotalAmount: order.TotalAmount,
			Status: order.Status, CreatedAt: order.CreatedAt,
		})
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, dto.AdminGlobalOrderListResponse{
		Items: items, Total: page.Total, Page: page.Page, Limit: page.Limit,
		Summary: dto.AdminGlobalOrderSummaryResponse{
			Total: page.Summary.Total, Active: page.Summary.Active,
			PendingPayment: page.Summary.PendingPayment, Paid: page.Summary.Paid,
			Ready: page.Summary.Ready, Completed: page.Summary.Completed,
			Cancelled: page.Summary.Cancelled, Expired: page.Summary.Expired,
			NoShow:             page.Summary.NoShow,
			ActiveReservations: page.Summary.ActiveReservations,
			ReservedPacks:      page.Summary.ReservedPacks,
			TotalValue:         page.Summary.TotalValue,
			DeliveredToday:     page.Summary.DeliveredToday,
		},
	})
}

// ListCustomers lists platform customers for the administrator panel.
// @Summary Customers list (admin)
// @Description status accepts active, suspended, or inactive (alias for suspended). Summary returns {total, active, suspended}.
// @Tags admin
// @Produce json
// @Security BearerAuth
// @Param search query string false "Search customer name or phone"
// @Param status query string false "Customer status" Enums(active,suspended,inactive)
// @Param page query int false "1-based page"
// @Param limit query int false "Items per page (1-100)"
// @Success 200 {object} dto.AdminCustomerListResponse
// @Router /admin/customers [get]
func (h *adminGlobalHandler) ListCustomers(c *gin.Context) {
	page, err := h.svc.ListCustomers(c.Request.Context(), adminGlobalListInput(c))
	if err != nil {
		abortWithError(c, err)
		return
	}
	items := make([]dto.AdminCustomerResponse, 0, len(page.Items))
	for _, customer := range page.Items {
		items = append(items, dto.AdminCustomerResponse{
			ID: customer.ID, Name: customer.Name, Phone: customer.Phone,
			Status: customer.Status, TotalOrders: customer.TotalOrders,
			TotalSpent: customer.TotalSpent, CreatedAt: customer.CreatedAt,
			RegisteredAt: customer.RegisteredAt, IsActive: customer.IsActive,
			ActiveReservationsCount: customer.ActiveReservationsCount,
			ReservationValue:        customer.ReservationValue,
		})
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, dto.AdminCustomerListResponse{
		Items: items, Total: page.Total, Page: page.Page, Limit: page.Limit,
		Summary: dto.AdminCustomerSummaryResponse{
			Total: page.Summary.Total, Active: page.Summary.Active, Suspended: page.Summary.Suspended,
		},
	})
}

// GetOrder returns full platform order details for an administrator.
// @Summary Global order detail (admin)
// @Description payment_status values: initiated, succeeded, failed (or null if no payment exists). delivery_status values: pending, ready_for_pickup, delivered, not_delivered. cancel_deadline is ISO 8601 with timezone or null.
// @Tags admin
// @Produce json
// @Security BearerAuth
// @Param id path string true "Order public id"
// @Success 200 {object} dto.AdminOrderDetailResponse
// @Router /admin/orders/{id} [get]
func (h *adminGlobalHandler) GetOrder(c *gin.Context) {
	item, err := h.svc.GetOrder(c.Request.Context(), c.Param("id"))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	items := make([]dto.AdminOrderDetailItemResponse, 0, len(item.Items))
	for _, row := range item.Items {
		items = append(items, dto.AdminOrderDetailItemResponse{
			OfferID: row.OfferID, Title: row.Title, Quantity: row.Quantity,
			UnitPrice: row.UnitPrice, UnitOriginalPrice: row.UnitOriginalPrice,
		})
	}
	c.JSON(http.StatusOK, dto.AdminOrderDetailResponse{
		ID: item.ID, Status: item.Status, OfferID: item.OfferID, OfferTitle: item.OfferTitle,
		Quantity: item.Quantity, StoreID: item.StoreID, StoreName: item.StoreName,
		VendorID: item.VendorID, VendorName: item.VendorName, VendorOwnerName: item.VendorOwnerName,
		Items: items, UnitPrice: item.UnitPrice,
		OriginalTotal: item.OriginalTotal, FinalTotal: item.FinalTotal,
		PaymentStatus: item.PaymentStatus, DeliveryStatus: item.DeliveryStatus,
		CancelDeadline: item.CancelDeadline, CustomerID: item.CustomerID, CustomerName: item.CustomerName, CreatedAt: item.CreatedAt,
	})
}

// GetCustomer returns a customer profile for an administrator.
// @Summary Customer detail (admin)
// @Tags admin
// @Produce json
// @Security BearerAuth
// @Param id path string true "Customer public id"
// @Success 200 {object} dto.AdminCustomerProfileResponse
// @Router /admin/customers/{id} [get]
func (h *adminGlobalHandler) GetCustomer(c *gin.Context) {
	item, err := h.svc.GetCustomer(c.Request.Context(), c.Param("id"))
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, dto.AdminCustomerProfileResponse{
		ID: item.ID, Name: item.Name, Phone: item.Phone, AvatarURL: item.AvatarURL,
		Status: item.Status, RegisteredAt: item.RegisteredAt, LastLoginAt: item.LastLoginAt,
		NoShowCount: item.NoShowCount, PenaltyUntil: item.PenaltyUntil,
		OrderCount: item.OrderCount, CompletedCount: item.CompletedCount,
		CancelledCount: item.CancelledCount, TotalSpent: item.TotalSpent,
	})
}

// ListCustomerOrders lists a customer's order history.
// @Summary Customer order history (admin)
// @Tags admin
// @Produce json
// @Security BearerAuth
// @Param id path string true "Customer public UUID"
// @Param search query string false "Search order/store/offer/customer"
// @Param status query string false "Order status or active"
// @Param page query int false "Page" minimum(1) maximum(1000000) default(1)
// @Param limit query int false "Limit" minimum(1) maximum(100) default(20)
// @Success 200 {object} dto.AdminGlobalOrderListResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Router /admin/customers/{id}/orders [get]
func (h *adminGlobalHandler) ListCustomerOrders(c *gin.Context) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil {
		page = 0
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil {
		limit = 0
	}
	result, err := h.svc.ListCustomerOrders(c.Request.Context(), c.Param("id"), c.Query("search"), c.Query("status"), page, limit)
	if err != nil {
		abortWithError(c, err)
		return
	}
	items := make([]dto.AdminGlobalOrderResponse, 0, len(result.Items))
	for _, order := range result.Items {
		items = append(items, dto.AdminGlobalOrderResponse{
			ID: order.ID, StoreID: order.StoreID, StoreName: order.StoreName,
			CustomerID: order.CustomerID, CustomerName: order.CustomerName,
			Quantity: order.Quantity, TotalAmount: order.TotalAmount,
			Status: order.Status, CreatedAt: order.CreatedAt,
		})
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, dto.AdminGlobalOrderListResponse{
		Items: items, Total: result.Total, Page: result.Page, Limit: result.Limit,
		Summary: dto.AdminGlobalOrderSummaryResponse{},
	})
}

func adminGlobalListInput(c *gin.Context) serviceinterface.AdminGlobalListInput {
	return serviceinterface.AdminGlobalListInput{
		Search:   c.Query("search"),
		Status:   c.Query("status"),
		Page:     c.Query("page"),
		Limit:    c.Query("limit"),
		StoreID:  c.Query("store_id"),
		VendorID: c.Query("vendor_id"),
		Date:     c.Query("date"),
		Category: c.Query("category"),
	}
}
