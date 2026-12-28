package injector

import (
	"log/slog"

	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/repository/postgres"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/handler"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
)

func provideNotificationWorker(db *database, log *slog.Logger) *postgres.NotificationWorker {
	if db == nil || db.pool == nil {
		return nil
	}
	return postgres.NewNotificationWorker(db.pool, log)
}

func provideNotificationHandler(worker *postgres.NotificationWorker) handlerinterface.NotificationHandler {
	if worker == nil {
		return nil
	}
	return handler.NewNotificationHandler(worker)
}
