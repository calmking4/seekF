package db

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	"seekF-backend/internal/configs"
	"seekF-backend/internal/pkg/zlog"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/plugin/opentelemetry/tracing"
)

var GormDB *gorm.DB

// mysqlLogger 实现 GORM 的 logger.Interface 和 gorm.ParamsFilter。
// 沿用 GORM 的日志格式，并将调用上下文传给 Zap。
type mysqlLogger struct {
	logger.Config
}

// gormWriter 实现 GORM 的 logger.Writer，将日志正文和请求上下文传给 zlog.SlowSQL。
type gormWriter struct {
	ctx context.Context
}

// Printf 将完整的 GORM 日志文本写入 msg 字段。
func (w gormWriter) Printf(format string, args ...any) {
	// GORM 日志格式的第一个参数是调用位置。
	if source := gormLogSource(); source != "" && len(args) > 0 {
		args[0] = source
	}
	zlog.SlowSQL(w.ctx, fmt.Sprintf(format, args...))
}

// LogMode 返回指定日志级别的副本，供 GORM 会话使用。
func (l mysqlLogger) LogMode(level logger.LogLevel) logger.Interface {
	l.LogLevel = level
	return l
}

// Info 转发 GORM 的信息日志。
func (l mysqlLogger) Info(ctx context.Context, message string, args ...any) {
	l.withContext(ctx).Info(ctx, message, args...)
}

// Warn 转发 GORM 的告警日志。
func (l mysqlLogger) Warn(ctx context.Context, message string, args ...any) {
	l.withContext(ctx).Warn(ctx, message, args...)
}

// Error 转发 GORM 的错误日志。
func (l mysqlLogger) Error(ctx context.Context, message string, args ...any) {
	l.withContext(ctx).Error(ctx, message, args...)
}

// Trace 使用 GORM 的阈值和格式记录查询日志。
func (l mysqlLogger) Trace(ctx context.Context, begin time.Time, query func() (string, int64), err error) {
	l.withContext(ctx).Trace(ctx, begin, query, err)
}

// ParamsFilter 保留 SQL 占位符，排除绑定参数。
func (l mysqlLogger) ParamsFilter(_ context.Context, sql string, _ ...any) (string, []any) {
	return sql, nil
}

// withContext 为当前日志调用绑定上下文，隔离并发查询的链路字段。
func (l mysqlLogger) withContext(ctx context.Context) logger.Interface {
	return logger.New(gormWriter{ctx: ctx}, l.Config)
}

// gormLogSource 跳过日志适配器和 GORM 内部栈帧，保留业务调用位置。
func gormLogSource() string {
	var pcs [16]uintptr
	// 跳过 Callers、当前函数、Printf、GORM 日志方法和适配器方法。
	frames := runtime.CallersFrames(pcs[:runtime.Callers(5, pcs[:])])
	for {
		frame, more := frames.Next()
		if frame.PC != 0 && !strings.HasPrefix(frame.Function, "gorm.io/gorm.") &&
			!strings.HasPrefix(frame.Function, "gorm.io/gorm/") &&
			!strings.HasSuffix(frame.File, ".gen.go") {
			return fmt.Sprintf("%s:%d", frame.File, frame.Line)
		}
		if !more {
			return ""
		}
	}
}

// InitMySQL 显式创建并检查MySQL连接池，失败由启动入口处理。
func InitMySQL() error {
	if GormDB != nil {
		return nil
	}
	conf := configs.GetConfig()
	if conf == nil {
		return fmt.Errorf("配置未初始化，无法初始化MySQL")
	}
	user := conf.User
	password := conf.MysqlConfig.Password
	host := conf.MysqlConfig.Host
	port := conf.MysqlConfig.Port
	appName := conf.AppName
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local&timeout=5s", user, password, host, port, appName)
	// dsn := fmt.Sprintf("%s@unix(/var/run/mysqld/mysqld.sock)/%s?charset=utf8mb4&parseTime=True&loc=Local&timeout=5s", user, appName) //linux连接数据库

	sqlLogger := mysqlLogger{Config: logger.Config{
		SlowThreshold:             200 * time.Millisecond,
		LogLevel:                  logger.Warn,
		IgnoreRecordNotFoundError: true,
	}}
	database, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		SkipDefaultTransaction: true, // 禁用默认事务，提高性能
		Logger:                 sqlLogger,
	})
	if err != nil {
		if database != nil {
			if pool, poolErr := database.DB(); poolErr == nil {
				_ = pool.Close()
			}
		}
		return fmt.Errorf("初始化MySQL失败: %w", err)
	}

	// GORM 的 Scan 使用独立的 SQL 记录器，也需要过滤绑定参数。
	logger.RecorderParamsFilter = sqlLogger.ParamsFilter

	// 注册数据库操作追踪，导出的查询文本保留SQL参数占位符。
	if err := database.Use(tracing.NewPlugin(tracing.WithoutQueryVariables(), tracing.WithoutMetrics())); err != nil {
		zlog.Warn(context.Background(), "注册MySQL链路追踪失败: "+err.Error())
	}
	GormDB = database
	zlog.Info(context.Background(), "MySQL初始化完成")
	return nil
}
