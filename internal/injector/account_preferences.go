package injector

import (
	"github.com/tahedig/too-good-to-go/backend/internal/application/service"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/repository/postgres"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/handler"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
)

func provideAccountPreferencesHandler(db *database) handlerinterface.AccountPreferencesHandler {
	if db == nil || db.pool == nil {
		return nil
	}
	return handler.NewAccountPreferencesHandler(service.NewAccountPreferencesService(postgres.NewAccountPreferencesRepository(db.pool)))
}
