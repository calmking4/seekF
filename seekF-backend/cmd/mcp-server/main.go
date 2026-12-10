package main

import (
	"context"
	"fmt"
	"os"
	"seekF-backend/internal/configs"
	"seekF-backend/internal/pkg/db"

	"seekF-backend/internal/pkg/ai/mcp"
	"seekF-backend/internal/pkg/observability"
	"seekF-backend/internal/pkg/zlog"

	"github.com/mark3labs/mcp-go/server"
)

// main 初始化MCP工具依赖并通过stdio提供服务。
func main() {
	if err := configs.InitConfig(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := zlog.InitLogger(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ctx := context.Background()
	if err := observability.InitTracing(ctx, configs.GetConfig().TracingConfig); err != nil {
		zlog.Warn(ctx, "初始化MCP链路追踪失败: "+err.Error())
	}
	defer observability.ShutdownTracing()
	if err := db.InitMySQL(); err != nil {
		zlog.Fatal(ctx, err.Error())
	}
	if err := db.InitQdrant(ctx); err != nil {
		zlog.Warn(ctx, "初始化MCP图片搜索向量连接失败: "+err.Error())
	}

	// 初始化日志
	zlog.Info(ctx, "MCP Server (stdio) 正在启动...")

	mcpServer := mcp.GetMCPServer()

	// 使用 stdio 传输启动服务器
	// 从 stdin 读取 JSON-RPC 消息，将响应写入 stdout
	stdioServer := server.NewStdioServer(mcpServer)

	zlog.Info(ctx, "MCP Server (stdio) 开始监听 stdin/stdout...")

	// 启动服务器（阻塞运行）
	if err := stdioServer.Listen(ctx, os.Stdin, os.Stdout); err != nil {
		observability.ShutdownTracing()
		fmt.Fprintf(os.Stderr, "MCP Server 启动失败: %v\n", err)
		os.Exit(1)
	}
}
