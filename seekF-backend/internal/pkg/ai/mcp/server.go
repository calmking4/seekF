package mcp

import (
	"context"
	"sync"

	"seekF-backend/internal/pkg/ai/mcp/tool"
	"seekF-backend/internal/pkg/zlog"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

var (
	mcpServer         *server.MCPServer
	weatherTool       *tool.WeatherTool
	exchangeRateTool  *tool.ExchangeRateTool
	webSearchTool     *tool.WebSearchTool
	discoverPostsTool *tool.DiscoverPostsTool
	initOnce          sync.Once
)

// InitMCPServer 初始化MCP服务器实例并注册天气工具
func InitMCPServer() error {
	var initErr error
	initOnce.Do(func() {
		weatherTool = tool.NewWeatherTool()
		exchangeRateTool = tool.NewExchangeRateTool()
		webSearchTool = tool.NewWebSearchTool()
		discoverPostsTool = tool.NewDiscoverPostsTool()

		mcpServer = server.NewMCPServer(
			"seekF-weather",
			"1.0.0",
			server.WithToolCapabilities(false),
			server.WithRecovery(),
		)

		mcpServer.AddTool(weatherTool.GetWeatherTool(), weatherTool.HandleWeatherRequest)
		mcpServer.AddTool(exchangeRateTool.GetExchangeRateTool(), exchangeRateTool.HandleExchangeRateRequest)
		mcpServer.AddTool(webSearchTool.GetWebSearchTool(), webSearchTool.HandleWebSearchRequest)
		mcpServer.AddTool(discoverPostsTool.GetDiscoverPostsTool(), discoverPostsTool.HandleDiscoverPostsRequest)

		zlog.Info(context.Background(), "MCP服务器初始化完成，包含天气、汇率、网页搜索和帖子搜索工具")
	})
	return initErr
}

// GetMCPServer 获取MCP服务器实例，如果尚未初始化则先进行初始化
func GetMCPServer() *server.MCPServer {
	if mcpServer == nil {
		if err := InitMCPServer(); err != nil {
			zlog.Error(context.Background(), "初始化MCP服务器失败: "+err.Error())
			return nil
		}
	}
	return mcpServer
}

// TraceToolHandler 从MCP请求元数据恢复父Span，并将子进程的执行上下文传给工具。
func TraceToolHandler(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if meta := request.Params.Meta; meta != nil {
			traceContext := propagation.TraceContext{}
			carrier := propagation.MapCarrier{}
			for _, key := range traceContext.Fields() {
				if value, ok := meta.AdditionalFields[key].(string); ok {
					carrier[key] = value
				}
			}
			ctx = traceContext.Extract(ctx, carrier)
		}
		ctx, span := startToolSpan(ctx, request.Params.Name, trace.SpanKindServer)
		defer span.End()

		result, err := next(ctx, request)
		if err != nil || (result != nil && result.IsError) {
			span.SetStatus(codes.Error, "MCP工具执行失败")
		}
		return result, err
	}
}

// startToolSpan 用工具名和调用端标识MCP工具调用Span。
func startToolSpan(ctx context.Context, name string, kind trace.SpanKind) (context.Context, trace.Span) {
	const method = "tools/call"
	spanName := method + " " + name + " (" + kind.String() + ")"
	return otel.Tracer("seekf/mcp").Start(ctx, spanName,
		trace.WithSpanKind(kind),
		trace.WithAttributes(
			attribute.String("mcp.method.name", method),
			attribute.String("gen_ai.tool.name", name),
		),
	)
}
