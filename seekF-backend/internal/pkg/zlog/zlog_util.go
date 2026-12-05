package zlog

import (
	"context"
	"fmt"
	"log"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"seekF-backend/internal/configs"
	"time"

	rotatelogs "github.com/lestrrat-go/file-rotatelogs"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var logger = zap.NewNop()
var slowSQLLogger = zap.NewNop() // 慢SQL专用logger

// InitLogger 显式初始化日志，控制台输出到stderr以保留MCP的stdio协议。
func InitLogger() error {
	conf := configs.GetConfig()
	if conf == nil {
		return fmt.Errorf("配置未初始化，无法初始化日志")
	}
	encoderConfig := zap.NewProductionEncoderConfig()
	// 设置日志记录中时间格式
	encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder
	// 日志encoder还是JSONEncoder，把日志行格式化成JSON格式
	encoder := zapcore.NewJSONEncoder(encoderConfig)
	logDir := conf.LogDir

	// 确保日志目录存在
	if err := os.MkdirAll(logDir, 0755); err != nil {
		log.Printf("创建日志目录失败: %v", err)
	}

	// 使用 file-rotatelogs 实现按天日志轮转
	fileWriteSyncer := getFileLogWriter(logDir, conf)
	core := zapcore.NewTee(
		zapcore.NewCore(encoder, zapcore.AddSync(os.Stderr), zapcore.DebugLevel),
		zapcore.NewCore(encoder, fileWriteSyncer, zapcore.DebugLevel),
	)
	logger = zap.New(core)

	// 初始化慢SQL专用logger
	slowSQLCore := zapcore.NewTee(
		zapcore.NewCore(encoder, zapcore.AddSync(os.Stderr), zapcore.InfoLevel),
		zapcore.NewCore(encoder, getSlowSQLLogWriter(logDir, conf), zapcore.InfoLevel),
	)
	slowSQLLogger = zap.New(slowSQLCore)
	return nil
}

// getFileLogWriter 创建按天轮转的应用日志输出器。
func getFileLogWriter(logDir string, conf *configs.Config) (writeSyncer zapcore.WriteSyncer) {
	// 配置轮转参数
	maxAge := time.Duration(conf.MaxAge) * 24 * time.Hour        // 保留天数
	rotationTime := time.Duration(conf.RotationTime) * time.Hour // 轮转间隔

	// 生成带日期的文件名模式: ./logs/app.%Y%m%d.log
	pattern := filepath.Join(logDir, "app.%Y%m%d.log")

	writer, err := rotatelogs.New(
		pattern,
		rotatelogs.WithMaxAge(maxAge), // 清理超过 maxAge 的旧日志
		rotatelogs.WithRotationTime(rotationTime), // 轮转间隔
	)
	if err != nil {
		// 轮转日志初始化失败，回退到控制台，避免程序崩溃
		log.Printf("初始化日志轮转失败: %v，回退到仅输出到控制台", err)
		return zapcore.AddSync(os.Stderr)
	}

	return zapcore.AddSync(writer)
}

// getSlowSQLLogWriter 创建按天轮转的慢SQL日志输出器。
func getSlowSQLLogWriter(logDir string, conf *configs.Config) (writeSyncer zapcore.WriteSyncer) {
	// 配置轮转参数
	maxAge := time.Duration(conf.MaxAge) * 24 * time.Hour        // 保留天数
	rotationTime := time.Duration(conf.RotationTime) * time.Hour // 轮转间隔

	// 生成慢SQL日志文件名: ./logs/slowsql.%Y%m%d.log
	pattern := filepath.Join(logDir, "slowsql.%Y%m%d.log")

	writer, err := rotatelogs.New(
		pattern,
		rotatelogs.WithMaxAge(maxAge),
		rotatelogs.WithRotationTime(rotationTime),
	)
	if err != nil {
		log.Printf("初始化慢SQL日志轮转失败: %v，回退到仅输出到控制台", err)
		return zapcore.AddSync(os.Stderr)
	}

	return zapcore.AddSync(writer)
}

// logFields 为日志补充有效的链路标识和调用位置。
func logFields(ctx context.Context, fields []zap.Field) []zap.Field {
	fields = fields[:len(fields):len(fields)]
	if span := trace.SpanContextFromContext(ctx); span.IsValid() {
		fields = append(fields,
			zap.String("trace_id", span.TraceID().String()),
			zap.String("span_id", span.SpanID().String()),
		)
	}

	pc, file, line, ok := runtime.Caller(2) // 回溯两层，拿到写日志的调用方的函数信息
	if !ok {
		return fields
	}
	funcName := runtime.FuncForPC(pc).Name()
	funcName = path.Base(funcName) // Base函数返回路径的最后一个元素，只保留函数名

	return append(fields, zap.String("func", funcName), zap.String("file", file), zap.Int("line", line))
}

// Info 记录业务信息。
func Info(ctx context.Context, message string, fields ...zap.Field) {
	logger.Info(message, logFields(ctx, fields)...)
}

// Warn 记录需要关注的异常和降级。
func Warn(ctx context.Context, message string, fields ...zap.Field) {
	logger.Warn(message, logFields(ctx, fields)...)
}

// Error 记录操作失败。
func Error(ctx context.Context, message string, fields ...zap.Field) {
	logger.Error(message, logFields(ctx, fields)...)
}

// Fatal 记录致命错误并退出进程。
func Fatal(ctx context.Context, message string, fields ...zap.Field) {
	logger.Fatal(message, logFields(ctx, fields)...)
}

// Debug 记录调试信息。
func Debug(ctx context.Context, message string, fields ...zap.Field) {
	logger.Debug(message, logFields(ctx, fields)...)
}

// SlowSQL 记录慢SQL日志，输出到 slowsql.日期.log
func SlowSQL(ctx context.Context, message string, fields ...zap.Field) {
	slowSQLLogger.Info(message, logFields(ctx, fields)...)
}
