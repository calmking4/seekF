package observability

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"seekF-backend/internal/configs"
	"seekF-backend/internal/pkg/zlog"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.37.0"
)

// DefaultTraceServiceName 是后端默认的追踪服务名。
const DefaultTraceServiceName = "seekf-backend"

var traceProvider *sdktrace.TracerProvider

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
