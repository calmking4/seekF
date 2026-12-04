package middlewares

import (
	"seekF-backend/internal/pkg/observability"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/otel/trace"
)

// HTTPTracingMiddleware 为业务路由创建HTTP入口Span。
func HTTPTracingMiddleware() gin.HandlerFunc {
	return otelgin.Middleware(observability.DefaultTraceServiceName,
		otelgin.WithFilter(shouldObserveHTTPRequest),
		// 对公网请求独立采样，避免客户端通过traceparent控制链路标识和采样。
		otelgin.WithSpanStartOptions(trace.WithNewRoot()),
	)
}
