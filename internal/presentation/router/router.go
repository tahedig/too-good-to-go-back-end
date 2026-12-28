package router

import (
	"errors"
	"fmt"
	"log/slog"

	sentrygin "github.com/getsentry/sentry-go/gin"
	"github.com/gin-gonic/gin"

	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	_ "github.com/tahedig/too-good-to-go/backend/docs"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/seedmedia"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware"
	middlewareinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware/interface"
)

// Handlers groups every HTTP handler. Add new feature handlers here.
type Handlers struct {
	Health             handlerinterface.HealthHandler
	Auth               handlerinterface.AuthHandler
	Protected          handlerinterface.ProtectedHandler
	Store              handlerinterface.StoreHandler
	StoreRequest       handlerinterface.StoreRequestHandler
	PublicStore        handlerinterface.PublicStoreHandler
	Catalogue          handlerinterface.CatalogueHandler
	UserAuth           middlewareinterface.UserAuth
	Order              handlerinterface.OrderHandler
	Reservation        handlerinterface.ReservationHandler
	Profile            handlerinterface.ProfileHandler
	AccountPreferences handlerinterface.AccountPreferencesHandler
	Notifications      handlerinterface.NotificationHandler
	Location           handlerinterface.LocationHandler
	StoreComment       handlerinterface.StoreCommentHandler
	StoreReview        handlerinterface.StoreReviewHandler
	// VendorApproval serves the admin panel's store review (/admin/vendors).
	VendorApproval handlerinterface.VendorApprovalHandler
	// VendorDashboard serves the authenticated vendor's dashboard (/vendor/dashboard).
	VendorDashboard handlerinterface.VendorDashboardHandler
	VendorOffer     handlerinterface.VendorOfferHandler
	VendorFinance   handlerinterface.VendorFinanceHandler
	VendorMedia     handlerinterface.VendorMediaHandler
	// AdminDashboard serves the admin-only platform summary (/admin/dashboard).
	AdminDashboard handlerinterface.AdminDashboardHandler
	// AdminStore serves the admin panel's store details (/admin/stores).
	AdminStore           handlerinterface.AdminStoreHandler
	AdminStoreManagement handlerinterface.AdminStoreManagementHandler
	// AdminGlobal serves platform-wide offers, orders, and customer lists.
	AdminGlobal handlerinterface.AdminGlobalHandler
	// AdminPanel serves finance, support, settings, and audit-log endpoints.
	AdminPanel handlerinterface.AdminPanelHandler
}

func New(
	cfg *bootstrap.Config,
	log *slog.Logger,
	errHandler middlewareinterface.ErrorHandler,
	authMW middlewareinterface.AuthMiddleware,
	limiter serviceinterface.RateLimiter,
	h Handlers,
) (*gin.Engine, error) {
	// Release mode always: gin's debug output is plain text and would break
	// the JSON-only log stream.
	gin.SetMode(gin.ReleaseMode)

	r := gin.New()
	r.HandleMethodNotAllowed = true
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, fmt.Errorf("invalid TRUSTED_PROXIES: %w", err)
	}

	// Order matters: the logger sits outside Recover so panics are logged
	// with their final 500 status, and sentrygin sits inside Recover with
	// Repanic: true so panics are captured by Sentry before Recover writes 500.
	r.Use(
		middleware.RequestID(),
		middleware.RequestLogger(log),
		errHandler.Recover(),
		sentrygin.New(sentrygin.Options{Repanic: true}),
		errHandler.Handle(),
		middleware.SecurityHeaders(),
		middleware.Gzip(),
	)
	// Before routing, so preflights for any path are answered here.
	if len(cfg.CORSAllowedOrigins) > 0 {
		r.Use(middleware.CORS(cfg.CORSAllowedOrigins))
	}
	// Zero values (e.g. a bare Config in tests) disable the limits; LoadConfig
	// always fills safe defaults.
	if cfg.HTTPMaxBodyBytes > 0 {
		r.Use(middleware.BodyLimit(cfg.HTTPMaxBodyBytes))
	}
	r.NoRoute(errHandler.NotFound())
	r.NoMethod(errHandler.MethodNotAllowed())

	r.GET(bootstrap.HealthPath, h.Health.Health)
	r.HEAD(bootstrap.HealthPath, h.Health.Health)
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	auth := r.Group("/auth/otp")
	if limiter != nil && cfg.AuthRateLimit > 0 && cfg.AuthRateWindow > 0 {
		// These endpoints send SMS and accept guesses, so they are the
		// first target for abuse.
		auth.Use(middleware.RateLimit(limiter, "auth", cfg.AuthRateLimit, cfg.AuthRateWindow, log))
	}
	auth.POST("/request", h.Auth.RequestOTP)
	auth.POST("/verify", h.Auth.VerifyOTP)

	if cfg.MinIOEndpoint == "" && cfg.MediaLocalDir != "" {
		r.Static("/media", cfg.MediaLocalDir)
	}
	r.GET(seedmedia.URLPrefix+":name", seedmedia.GinHandler())
	r.HEAD(seedmedia.URLPrefix+":name", seedmedia.GinHandler())

	if authMW == nil && (h.Protected != nil || h.Store != nil || h.StoreRequest != nil || h.Profile != nil || h.AccountPreferences != nil || h.Order != nil || h.Reservation != nil || h.VendorApproval != nil || h.VendorDashboard != nil || h.VendorOffer != nil || h.VendorFinance != nil || h.VendorMedia != nil || h.AdminDashboard != nil || h.AdminStore != nil || h.AdminStoreManagement != nil || h.AdminGlobal != nil || h.AdminPanel != nil) {
		// Refuse to start rather than serve private routes unauthenticated.
		return nil, errors.New("router: auth middleware is required for protected routes")
	}

	if h.Protected != nil {
		r.GET("/auth/me", authMW.Authenticate(), h.Protected.Me)

		// Test routes, one per role, to exercise RBAC.
		test := r.Group("/test", authMW.Authenticate())
		test.GET("/customer", authMW.RequireRoles(enum.RoleCustomer), h.Protected.CustomerArea)
		test.GET("/vendor", authMW.RequireRoles(enum.RoleVendor), h.Protected.VendorArea)
		test.GET("/admin", authMW.RequireRoles(enum.RoleAdmin), h.Protected.AdminArea)
	}

	// Everything under /vendor needs a valid token with the vendor role.
	vendor := r.Group("/vendor")
	if authMW != nil {
		vendor.Use(authMW.Authenticate(), authMW.RequireRoles(enum.RoleVendor))
	}
	if h.UserAuth != nil {
		vendor.Use(h.UserAuth.Optional())
	}
	mountVendorRoutes(vendor, h)

	// Mirror under /api/v1/vendor for frontend api client compatibility.
	apiV1Vendor := r.Group("/api/v1/vendor")
	if authMW != nil {
		apiV1Vendor.Use(authMW.Authenticate(), authMW.RequireRoles(enum.RoleVendor))
	}
	if h.UserAuth != nil {
		apiV1Vendor.Use(h.UserAuth.Optional())
	}
	mountVendorRoutes(apiV1Vendor, h)

	if h.Location != nil {
		locations := r.Group("/locations")
		if limiter != nil && cfg.LocationRateLimit > 0 && cfg.LocationRateWindow > 0 {
			locations.Use(middleware.RateLimit(limiter, "locations", cfg.LocationRateLimit, cfg.LocationRateWindow, log))
		}
		locations.GET("/reverse-geocode", h.Location.ReverseGeocode)
		locations.GET("/search", h.Location.Search)
	}

	if h.Profile != nil {
		customer := r.Group("/customer")
		customer.Use(authMW.Authenticate(), authMW.RequireRoles(enum.RoleCustomer))
		customer.GET("/profile", h.Profile.GetProfile)
		customer.PATCH("/profile", h.Profile.UpdateProfile)
		customer.GET("/location", h.Profile.GetLocation)
		customer.PUT("/location", h.Profile.UpdateLocation)
		customer.PATCH("/location", h.Profile.UpdateLocation)
	}

	if h.AccountPreferences != nil {
		account := r.Group("/account", authMW.Authenticate())
		account.GET("/preferences", h.AccountPreferences.Get)
		account.PATCH("/preferences", h.AccountPreferences.Update)
	}

	if h.Notifications != nil {
		r.GET("/account/notifications", authMW.Authenticate(), h.Notifications.List)
	}

	// Any signed-in user may list their own orders: a vendor or admin can
	// also buy, and the query is always scoped to the caller.
	if h.Order != nil {
		r.GET("/orders", authMW.Authenticate(), h.Order.ListMyOrders)
	}

	// Customer reservation checkout (TEAM-49) and confirmation (TEAM-51).
	if h.Reservation != nil {
		reservations := r.Group("/reservations", authMW.Authenticate())
		reservations.POST("", h.Reservation.CreateReservation)
		reservations.GET("/:id", h.Reservation.GetReservation)
	}

	// Admin only: every /admin route needs a valid token with the admin role.
	if h.VendorApproval != nil || h.AdminDashboard != nil || h.AdminStore != nil || h.AdminStoreManagement != nil || h.AdminGlobal != nil || h.AdminPanel != nil || h.StoreComment != nil || h.StoreReview != nil || h.Profile != nil {
		admin := r.Group("/admin", authMW.Authenticate(), authMW.RequireRoles(enum.RoleAdmin))
		if h.Profile != nil {
			admin.GET("/profile", h.Profile.GetAdminProfile)
			admin.PATCH("/profile", h.Profile.UpdateAdminProfile)
		}
		if h.StoreComment != nil {
			admin.GET("/comment-reports", h.StoreComment.ListReportsForAdmin)
			admin.PATCH("/comment-reports/:id", h.StoreComment.ReviewReport)
			admin.GET("/stores/:id/comments", h.StoreComment.ListForAdmin)
			admin.GET("/stores/:id/comments/:commentId", h.StoreComment.GetForAdmin)
		}
		if h.StoreReview != nil {
			admin.GET("/stores/:id/reviews", h.StoreReview.ListForAdmin)
		}
		if h.AdminGlobal != nil {
			admin.GET("/offers", h.AdminGlobal.ListOffers)
			admin.GET("/orders", h.AdminGlobal.ListOrders)
			admin.GET("/orders/:id", h.AdminGlobal.GetOrder)
			admin.GET("/customers", h.AdminGlobal.ListCustomers)
			admin.GET("/customers/:id", h.AdminGlobal.GetCustomer)
			admin.GET("/customers/:id/orders", h.AdminGlobal.ListCustomerOrders)
		}
		if h.AdminPanel != nil {
			admin.GET("/finance/overview", h.AdminPanel.GetFinanceOverview)
			admin.GET("/finance/reports", h.AdminPanel.GetFinanceReport)
			admin.GET("/finance/plans", h.AdminPanel.ListPlans)
			admin.POST("/finance/plans", h.AdminPanel.CreatePlan)
			admin.PATCH("/finance/plans/:id", h.AdminPanel.UpdatePlan)
			admin.GET("/finance/commission", h.AdminPanel.GetCommission)
			admin.PATCH("/finance/commission", h.AdminPanel.SetCommission)
			admin.GET("/finance/subscriptions", h.AdminPanel.ListSubscriptions)
			admin.POST("/finance/subscriptions/:id/approve-upgrade", h.AdminPanel.ApproveSubscriptionUpgrade)
			admin.GET("/finance/transactions", h.AdminPanel.ListTransactions)
			admin.GET("/finance/settlements", h.AdminPanel.ListSettlements)
			admin.POST("/finance/settlements/:id/approve", h.AdminPanel.ApproveSettlement)
			admin.POST("/finance/settlements/:id/reject", h.AdminPanel.RejectSettlement)
			admin.POST("/finance/settlements/:id/complete", h.AdminPanel.CompleteSettlement)
			admin.GET("/support/tickets", h.AdminPanel.ListTickets)
			admin.GET("/support/tickets/:id", h.AdminPanel.GetTicket)
			admin.POST("/support/tickets/:id/reply", h.AdminPanel.UpdateTicket)
			admin.GET("/settings", h.AdminPanel.ListSettings)
			admin.PATCH("/settings", h.AdminPanel.UpdateSetting)
			admin.GET("/activity", h.AdminPanel.ListActivity)
		}
		if h.VendorApproval != nil {
			admin.GET("/vendors", h.VendorApproval.ListVendors)
			admin.GET("/vendors/:id", h.VendorApproval.GetVendor)
			admin.POST("/vendors/:id/approve", h.VendorApproval.Approve)
			admin.POST("/vendors/:id/reject", h.VendorApproval.Reject)
			admin.POST("/vendors/:id/suspend", h.VendorApproval.Suspend)
			admin.POST("/vendors/:id/reactivate", h.VendorApproval.Reactivate)
		}
		if h.AdminDashboard != nil {
			admin.GET("/dashboard", h.AdminDashboard.GetDashboard)
		}
		if h.AdminStoreManagement != nil {
			admin.GET("/stores", h.AdminStoreManagement.ListStores)
			admin.GET("/stores/:id", h.AdminStoreManagement.GetManagedStore)
			admin.PATCH("/stores/:id", h.AdminStoreManagement.UpdateManagedStore)
		} else if h.AdminStore != nil {
			admin.GET("/stores/:id", h.AdminStore.GetStore)
		}
		if h.AdminStore != nil {
			admin.PATCH("/stores/:id/status", h.AdminStore.UpdateStoreStatus)
			admin.GET("/stores/:id/subscription", h.AdminStore.GetSubscription)
			admin.GET("/stores/:id/offers", h.AdminStore.ListOffers)
			admin.GET("/offers/:offerId", h.AdminStore.GetOffer)
			admin.PATCH("/offers/:offerId/status", h.AdminStore.UpdateOfferStatus)
			admin.GET("/stores/:id/orders", h.AdminStore.ListOrders)
		}
	}

	if h.PublicStore != nil {
		r.GET("/stores/:id", h.PublicStore.GetPublicStore)
		r.HEAD("/stores/:id", h.PublicStore.GetPublicStore)
	}

	registerCatalogue(r, h, authMW)
	registerStoreComments(r, h.StoreComment, authMW)
	registerStoreReviews(r, h.StoreReview, authMW)

	return r, nil
}

func mountVendorRoutes(group *gin.RouterGroup, h Handlers) {
	if h.Store != nil {
		group.GET("/stores", h.Store.ListStores)
		group.GET("/stores/:id", h.Store.GetStore)
		group.PATCH("/stores/:id", h.Store.UpdateStore)
		group.PUT("/stores/:id", h.Store.UpdateStore)
	}
	if h.StoreRequest != nil {
		group.GET("/store-requests", h.StoreRequest.ListStoreRequests)
		group.GET("/store-requests/:id", h.StoreRequest.GetStoreRequest)
		group.POST("/store-requests", h.StoreRequest.CreateStoreRequest)
	}
	if h.VendorDashboard != nil {
		group.GET("/dashboard", h.VendorDashboard.GetDashboard)
	}
	if h.Order != nil {
		group.GET("/store", h.Order.GetVendorStore)
		group.GET("/orders", h.Order.ListVendorOrders)
		group.GET("/orders/summary", h.Order.GetVendorOrderSummary)
		group.GET("/orders/:id", h.Order.GetVendorOrder)
		group.POST("/orders/:id/verify-pickup", h.Order.VerifyPickup)
		group.PATCH("/orders/:id/status", h.Order.UpdateVendorOrderStatus)
	}
	if h.VendorOffer != nil {
		group.GET("/stores/:id/offers", h.VendorOffer.ListOffers)
		group.POST("/stores/:id/offers", h.VendorOffer.CreateOffer)
		group.GET("/offers/:offerId", h.VendorOffer.GetOffer)
		group.PATCH("/offers/:offerId", h.VendorOffer.UpdateOffer)
		group.DELETE("/offers/:offerId", h.VendorOffer.DeleteOffer)
		group.POST("/offers/:offerId/publish", h.VendorOffer.PublishOffer)
		group.POST("/offers/:offerId/unpublish", h.VendorOffer.UnpublishOffer)
	}
	if h.VendorFinance != nil {
		group.GET("/finance/overview", h.VendorFinance.GetOverview)
		group.GET("/finance/transactions", h.VendorFinance.ListTransactions)
		group.GET("/finance/plans", h.VendorFinance.ListPlans)
		group.POST("/finance/plan-upgrade-requests", h.VendorFinance.RequestPlanUpgrade)
		group.GET("/finance/settlements", h.VendorFinance.ListSettlements)
		group.POST("/finance/payout-requests", h.VendorFinance.RequestPayout)
	}
	if h.VendorMedia != nil {
		group.POST("/media", h.VendorMedia.Upload)
	}
	if h.StoreComment != nil {
		group.GET("/stores/:id/comment-reports", h.StoreComment.ListReportsForOwner)
	}
}
