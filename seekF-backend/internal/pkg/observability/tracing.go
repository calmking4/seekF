package observability

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"seekF-backend/internal/configs"
	"seekF-backend/internal/pkg/zlog"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.37.0"
	"go.opentelemetry.io/otel/trace"
)

// DefaultTraceServiceName 是后端默认的追踪服务名。
const DefaultTraceServiceName = "seekf-backend"

var traceProvider *sdktrace.TracerProvider

// httpSpanNameFormatterKey 是出站 Span 命名规则在上下文中的键。
type httpSpanNameFormatterKey struct{}

// InitTracing 按TOML配置初始化追踪和异步OTLP导出。
func InitTracing(ctx context.Context, cfg configs.TracingConfig) error {
	endpoint := strings.TrimSpace(cfg.Endpoint)
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return errors.New("OTLP链路导出地址必须包含http或https协议及主机名")
	}

	ratio := 1.0
	if cfg.SampleRatio != nil {
		ratio = *cfg.SampleRatio
	}
	if !(ratio >= 0 && ratio <= 1) {
		return errors.New("链路采样比例必须在0到1之间")
	}

	serviceName := strings.TrimSpace(cfg.ServiceName)
	if serviceName == "" {
		serviceName = DefaultTraceServiceName
	}
	traceResource := resource.NewWithAttributes(semconv.SchemaURL, semconv.ServiceName(serviceName))
	exporter, err := otlptracegrpc.New(ctx, otlptracegrpc.WithEndpointURL(endpoint))
	if err != nil {
		return err
	}
	traceProvider = sdktrace.NewTracerProvider(
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))),
		sdktrace.WithResource(traceResource),
		sdktrace.WithBatcher(exporter),
	)
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		zlog.Warn(context.Background(), "OpenTelemetry链路处理异常: "+err.Error())
	}))
	otel.SetTextMapPropagator(propagation.TraceContext{})
	otel.SetTracerProvider(traceProvider)
	return nil
}

// ShutdownTracing 在限定时间内导出已结束的Span并关闭OTLP连接。
func ShutdownTracing() {
	if traceProvider == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := traceProvider.Shutdown(ctx); err != nil {
		zlog.Warn(ctx, "关闭OpenTelemetry链路追踪失败: "+err.Error())
	}
}

// TraceHTTPTransport 包装现有 Transport，将出站请求关联到本地链路。
func TraceHTTPTransport(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return otelhttp.NewTransport(outboundHTTPTransport{base: base},
		otelhttp.WithPropagators(propagation.NewCompositeTextMapPropagator()),
		otelhttp.WithSpanNameFormatter(outboundHTTPSpanName),
	)
}

// WithHTTPSpanNameFormatter 为沿用此上下文的 HTTP 请求指定 Span 名，返回空字符串时使用默认名。
func WithHTTPSpanNameFormatter(ctx context.Context, formatter func(*http.Request) string) context.Context {
	return context.WithValue(ctx, httpSpanNameFormatterKey{}, formatter)
}

// outboundHTTPSpanName 优先使用请求上下文提供的名称。
func outboundHTTPSpanName(_ string, req *http.Request) string {
	formatter, _ := req.Context().Value(httpSpanNameFormatterKey{}).(func(*http.Request) string)
	if formatter != nil {
		if name := formatter(req); name != "" {
			return name
		}
	}
	return "HTTP " + req.Method
}

// outboundHTTPTransport 实现 http.RoundTripper，包装底层传输并记录出站请求的链路信息。
type outboundHTTPTransport struct {
	base http.RoundTripper
}

// RoundTrip 仅在 Span 中记录目标源地址，排除签名参数和资源路径。
func (t outboundHTTPTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if span := trace.SpanFromContext(req.Context()); span.IsRecording() {
		target := url.URL{Scheme: req.URL.Scheme, Host: req.URL.Host}
		span.SetAttributes(attribute.String("url.full", target.String()))
	}
	return t.base.RoundTrip(req)
}
