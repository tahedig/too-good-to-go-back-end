//go:build wireinject

package injector

import (
	"log/slog"

	"github.com/google/wire"

	"github.com/tahedig/too-good-to-go/backend/internal/application/service"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/handler"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/router"
)

// InitializeApp builds the whole application. The returned cleanup releases
// external connections (Redis) and must run after the HTTP server stopped.
func InitializeApp(cfg *bootstrap.Config, log *slog.Logger, version string) (*App, func(), error) {
	wire.Build(
		// infrastructure
		provideStorage,
		provideRateLimiter,
		provideSMSSender,
		provideDatabase,
		provideUserRepository,
		provideOrderRepository,
		provideReservationRepository,
		provideVendorApprovalRepository,
		provideVendorDashboardRepository,
		provideVendorOfferRepository,
		provideVendorFinanceRepository,
		provideMediaStore,
		provideAdminDashboardRepository,
		provideAdminStoreRepository,
		provideAdminStoreManagementRepository,
		provideAdminGlobalRepository,
		provideAdminPanelRepository,
		provideStoreRepository,
		provideOfferRepository,
		provideStoreRequestRepository,

		// application
		provideHealthService,
		provideTokenManager,
		provideAuthService,
		provideEmbeddingService,
		provideCatalogueService,
		provideCatalogueHandler,
		provideStoreCommentHandler,
		provideStoreReviewHandler,
		provideAccountPreferencesHandler,
		provideNotificationWorker,
		provideNotificationHandler,
		provideUserAuth,
		provideSessionService,
		provideProfileService,
		provideLocationLookupProvider,
		service.NewLocationService,
		provideStoreService,
		provideStoreRequestService,
		providePublicStoreService,
		service.NewOrderService,
		service.NewReservationService,
		service.NewVendorApprovalService,
		service.NewVendorDashboardService,
		service.NewVendorOfferService,
		service.NewVendorFinanceService,
		service.NewAdminDashboardService,
		service.NewAdminStoreService,
		provideAdminStoreManagementService,
		service.NewAdminGlobalService,
		service.NewAdminPanelService,

		// presentation
		handler.NewHealthHandler,
		handler.NewAuthHandler,
		handler.NewProtectedHandler,
		handler.NewProfileHandler,
		handler.NewLocationHandler,
		handler.NewOrderHandler,
		handler.NewReservationHandler,
		handler.NewVendorApprovalHandler,
		handler.NewVendorDashboardHandler,
		handler.NewVendorOfferHandler,
		handler.NewVendorFinanceHandler,
		provideVendorMediaHandler,
		handler.NewAdminDashboardHandler,
		handler.NewAdminStoreHandler,
		provideAdminStoreManagementHandler,
		handler.NewAdminGlobalHandler,
		handler.NewAdminPanelHandler,
		provideStoreHandler,
		provideStoreRequestHandler,
		providePublicStoreHandler,
		middleware.NewErrorHandler,
		middleware.NewAuthMiddleware,
		provideHandlers,
		router.New,

		newApp,
	)
	return nil, nil, nil
}
