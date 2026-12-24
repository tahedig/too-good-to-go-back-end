package injector

import (
	"github.com/tahedig/too-good-to-go/backend/internal/application/service"
	postgresrepo "github.com/tahedig/too-good-to-go/backend/internal/infrastructure/repository/postgres"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/handler"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
)

func provideStoreReviewHandler(db *database) handlerinterface.StoreReviewHandler {
	if db == nil || db.pool == nil {
		return nil
	}
	return handler.NewStoreReviewHandler(service.NewStoreReviewService(postgresrepo.NewStoreReviewRepository(db.pool)))
}
