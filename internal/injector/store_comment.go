package injector

import (
	"github.com/tahedig/too-good-to-go/backend/internal/application/service"
	postgresrepo "github.com/tahedig/too-good-to-go/backend/internal/infrastructure/repository/postgres"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/handler"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
)

func provideStoreCommentHandler(db *database) handlerinterface.StoreCommentHandler {
	if db == nil || db.pool == nil {
		return nil
	}
	return handler.NewStoreCommentHandler(service.NewStoreCommentService(postgresrepo.NewStoreCommentRepository(db.pool)))
}
