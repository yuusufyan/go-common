package fiber

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/sirupsen/logrus"
	"github.com/yuusufyan/go-common/pkg/logger"
)

// Logger returns a middleware that logs HTTP requests using the structured logger
// The status of a request that ends in an error follows the mapping of utils.NewErrorHandler.
func Logger(log logger.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()

		// Process request
		err := c.Next()

		// Execution time
		latency := time.Since(start)

		// The error handler has not written the response yet when err != nil.
		status := statusCode(c, err)

		// Get Trace ID and Request ID from context (set by Telemetry middleware)
		entry := log.WithCtx(c.Context()).WithFields(logrus.Fields{
			"method":     c.Method(),
			"path":       c.Path(),
			"status":     status,
			"latency_ms": latency.Milliseconds(),
			"ip":         c.IP(),
			"user_agent": c.Get(fiber.HeaderUserAgent),
		})

		switch {
		case status >= 500:
			if err != nil {
				entry.WithError(err).Error("HTTP Request Failed")
			} else {
				entry.Error("HTTP Request Failed")
			}
		case status >= 400:
			if err != nil {
				entry.WithError(err).Warn("HTTP Request Warning")
			} else {
				entry.Warn("HTTP Request Warning")
			}
		default:
			entry.Info("HTTP Request")
		}

		return err
	}
}
