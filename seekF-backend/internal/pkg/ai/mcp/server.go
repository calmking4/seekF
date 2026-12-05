package mcp

import (
	"context"
	"sync"

	"seekF-backend/internal/pkg/ai/mcp/tool"
	"seekF-backend/internal/pkg/zlog"

	"github.com/mark3labs/mcp-go/server"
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
