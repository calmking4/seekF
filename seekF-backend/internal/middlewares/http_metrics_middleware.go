package middlewares

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// webSocketResponseWriter 实现 gin.ResponseWriter，通过 Status 报告已成功劫持的 WebSocket 握手状态。
type webSocketResponseWriter struct {
	gin.ResponseWriter
}

// Status 返回Gorilla已经在线路上写入的协议切换状态。
func (w webSocketResponseWriter) Status() int {
	return http.StatusSwitchingProtocols
}

// HTTPMetricsRecorder 定义请求统计接口，避免中间件依赖具体业务指标包。
type HTTPMetricsRecorder interface {
	Record(ctx context.Context, method, route string, status int, durationSeconds float64)
}

// HTTPMetricsMiddleware 记录最终响应状态和完整耗时，应安装在Recovery与认证中间件之前。
func HTTPMetricsMiddleware(recorder HTTPMetricsRecorder) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !shouldObserveHTTPRequest(c.Request) {
			c.Next()
			return
		}
		startedAt := time.Now()
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		recorder.Record(c.Request.Context(), normalizedMethod(c.Request.Method), route, c.Writer.Status(), time.Since(startedAt).Seconds())
	}
}

// MarkWebSocketUpgrade 在升级成功后同步观测中间件读取的握手状态。
func MarkWebSocketUpgrade(c *gin.Context) {
	// Gorilla直接向劫持的连接写入101，Gin的状态字段不会同步更新。
	c.Writer = webSocketResponseWriter{ResponseWriter: c.Writer}
}

// shouldObserveHTTPRequest 排除指标采集和性能诊断端点。
func shouldObserveHTTPRequest(req *http.Request) bool {
	path := req.URL.Path
	return path != "/metrics" && path != "/debug/pprof" && !strings.HasPrefix(path, "/debug/pprof/")
}

// normalizedMethod 收敛自定义HTTP方法，防止未知请求造成标签无限增长。
func normalizedMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
		http.MethodHead, http.MethodOptions, http.MethodConnect, http.MethodTrace:
		return method
	default:
		return "OTHER"
	}
}
