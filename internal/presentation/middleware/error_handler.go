package middleware

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"

	"github.com/getsentry/sentry-go"
	sentrygin "github.com/getsentry/sentry-go/gin"
	"github.com/gin-gonic/gin"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	middlewareinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware/interface"
	"github.com/tahedig/too-good-to-go/backend/pkg/logger"
)

type errorHandler struct {
	log *slog.Logger
}

func NewErrorHandler(log *slog.Logger) middlewareinterface.ErrorHandler {
	return &errorHandler{log: log}
}

func (h *errorHandler) Handle() gin.HandlerFunc {
	return func(c *gin.Context) {
		if hub := sentrygin.GetHubFromContext(c); hub != nil {
			hub.ConfigureScope(func(scope *sentry.Scope) {
				scope.AddEventProcessor(func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
					applyRequestContextToEvent(c, event)
					return event
				})
			})
		}
		c.Next()

		if len(c.Errors) == 0 {
			return
		}
		err := c.Errors.Last().Err
		if c.Writer.Written() {
			// A handler already wrote a body; we can only log and report 5xx errors.
			logger.FromContext(c.Request.Context(), h.log).Error("error after response was written", "error", err.Error())
			captureSentryIfInternal(c, err)
			return
		}
		h.write(c, err, true)
	}
}

func (h *errorHandler) Recover() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if rec == http.ErrAbortHandler { // intentional abort, let net/http handle it
				panic(rec)
			}
			logger.FromContext(c.Request.Context(), h.log).Error("panic recovered",
				"panic", fmt.Sprint(rec), "stack", string(debug.Stack()))

			if c.Writer.Written() {
				c.Abort()
				return
			}
			// sentrygin (with Repanic: true) already captured the panic; avoid double reporting.
			h.write(c, exception.NewInternalServer(fmt.Errorf("panic: %v", rec)), false)
		}()
		c.Next()
	}
}

func (h *errorHandler) NotFound() gin.HandlerFunc {
	return func(c *gin.Context) {
		_ = c.Error(exception.NewNotFound("route not found"))
	}
}

func (h *errorHandler) MethodNotAllowed() gin.HandlerFunc {
	return func(c *gin.Context) {
		_ = c.Error(exception.NewMethodNotAllowed("method not allowed for this route"))
	}
}

func (h *errorHandler) write(c *gin.Context, err error, reportSentry bool) {
	var appErr exception.AppError
	if !errors.As(err, &appErr) {
		appErr = exception.NewInternalServer(err)
	}

	if appErr.StatusCode() >= http.StatusInternalServerError {
		logger.FromContext(c.Request.Context(), h.log).Error("request failed",
			"status", appErr.StatusCode(), "code", appErr.Code(), "error", err.Error())
		if reportSentry {
			captureSentry(c, err)
		}
	}

	var retryable exception.Retryable
	if errors.As(appErr, &retryable) && retryable.RetryAfter() > 0 {
		c.Header("Retry-After", strconv.Itoa(exception.RetryAfterSeconds(retryable.RetryAfter())))
	}

	c.AbortWithStatusJSON(appErr.StatusCode(), dto.ErrorResponse{
		Error: dto.ErrorBody{
			Code:      appErr.Code(),
			Message:   appErr.Message(),
			Details:   appErr.Details(),
			RequestID: c.GetString(bootstrap.CtxKeyRequestID),
		},
	})
}

func captureSentryIfInternal(c *gin.Context, err error) {
	var appErr exception.AppError
	if errors.As(err, &appErr) && appErr.StatusCode() < http.StatusInternalServerError {
		return
	}
	captureSentry(c, err)
}

func applyRequestContextToEvent(c *gin.Context, event *sentry.Event) {
	if event == nil {
		return
	}
	if event.Tags == nil {
		event.Tags = make(map[string]string)
	}
	if reqID := c.GetString(bootstrap.CtxKeyRequestID); reqID != "" {
		if _, exists := event.Tags["request_id"]; !exists {
			event.Tags["request_id"] = reqID
		}
	}
	if userID := c.GetString(bootstrap.CtxKeyUserID); userID != "" {
		if _, exists := event.Tags["user_id"]; !exists {
			event.Tags["user_id"] = userID
		}
		if event.User.ID == "" {
			event.User.ID = userID
		}
	}
	if role := c.GetString(bootstrap.CtxKeyUserRole); role != "" {
		if _, exists := event.Tags["user_role"]; !exists {
			event.Tags["user_role"] = role
		}
	}
}

func captureSentry(c *gin.Context, err error) {
	hub := sentrygin.GetHubFromContext(c)
	if hub == nil {
		hub = sentry.CurrentHub().Clone()
	}
	hub.WithScope(func(scope *sentry.Scope) {
		if reqID := c.GetString(bootstrap.CtxKeyRequestID); reqID != "" {
			scope.SetTag("request_id", reqID)
		}
		if userID := c.GetString(bootstrap.CtxKeyUserID); userID != "" {
			scope.SetTag("user_id", userID)
			scope.SetUser(sentry.User{ID: userID})
		}
		if role := c.GetString(bootstrap.CtxKeyUserRole); role != "" {
			scope.SetTag("user_role", role)
		}
		hub.CaptureException(err)
	})
}
