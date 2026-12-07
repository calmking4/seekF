package sms

import (
	"context"
	"errors"
	"fmt"
	"seekF-backend/internal/configs"
	zlog "seekF-backend/internal/pkg/zlog"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	dysmsapi20170525 "github.com/alibabacloud-go/dysmsapi-20170525/v5/client"
	util "github.com/alibabacloud-go/tea-utils/v2/service"
	"github.com/alibabacloud-go/tea/tea"
	credential "github.com/aliyun/credentials-go/credentials"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// CreateClient 创建阿里云短信客户端
func CreateClient(ctx context.Context) (*dysmsapi20170525.Client, error) {
	// 获取配置
	cfg := configs.GetConfig()

	credConfig := &credential.Config{
		Type:            tea.String("access_key"),
		AccessKeyId:     tea.String(cfg.AuthCodeConfig.AccessKeyID),
		AccessKeySecret: tea.String(cfg.AuthCodeConfig.AccessKeySecret),
	}

	cred, err := credential.NewCredential(credConfig)
	if err != nil {
		zlog.Info(ctx, "创建凭据失败: "+err.Error())
		return nil, err
	}

	config := &openapi.Config{
		Credential: cred,
		Endpoint:   tea.String("dysmsapi.aliyuncs.com"),
	}

	client, err := dysmsapi20170525.NewClient(config)
	if err != nil {
		zlog.Info(ctx, "创建短信客户端失败: "+err.Error())
		return nil, err
	}

	return client, nil
}

// SendSMS 发送短信
// telephone: 手机号
// code: 验证码
func SendSMSCode(ctx context.Context, telephone, code string) error {
	// 创建客户端
	client, err := CreateClient(ctx)
	if err != nil {
		return err
	}

	// 获取配置
	cfg := configs.GetConfig()

	// 构建请求
	req := &dysmsapi20170525.SendSmsRequest{
		PhoneNumbers:  tea.String(telephone),
		SignName:      tea.String(cfg.AuthCodeConfig.SignName),
		TemplateCode:  tea.String(cfg.AuthCodeConfig.TemplateCode),
		TemplateParam: tea.String(fmt.Sprintf(`{"code":"%s"}`, code)),
	}

	// 发送短信
	span := startSMSRequest(ctx, "dysmsapi.aliyuncs.com")
	resp, err := client.SendSmsWithOptions(req, &util.RuntimeOptions{})
	var status *int32
	if resp != nil {
		status = resp.StatusCode
	}
	finishSMSRequest(span, status, err)
	if err != nil {
		zlog.Info(ctx, "发送短信失败: "+err.Error())
		return err
	}

	// 检查发送结果
	if resp.Body.Code != nil && *resp.Body.Code != "OK" {
		zlog.Info(ctx, "发送短信失败: "+*resp.Body.Code+", "+*resp.Body.Message)
		return fmt.Errorf("发送短信失败: %s, %s", *resp.Body.Code, *resp.Body.Message)
	}

	zlog.Info(ctx, "发送短信成功，RequestId: "+*resp.Body.RequestId)
	return nil
}

// startSMSRequest 创建出站 Span，保留 SDK 的连接与超时管理。
func startSMSRequest(ctx context.Context, host string) trace.Span {
	_, span := otel.Tracer("seekf/sms").Start(ctx, "HTTP POST",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attribute.String("server.address", host), attribute.String("http.request.method", "POST")),
	)
	return span
}

// finishSMSRequest 记录 SDK 返回的 HTTP 状态，不收集短信内容及错误详情。
func finishSMSRequest(span trace.Span, status *int32, err error) {
	defer span.End()
	if status != nil {
		span.SetAttributes(attribute.Int("http.response.status_code", int(*status)))
	} else if err != nil {
		var sdkErr *tea.SDKError
		if errors.As(err, &sdkErr) && sdkErr.StatusCode != nil {
			span.SetAttributes(attribute.Int("http.response.status_code", *sdkErr.StatusCode))
		}
	}
	if err != nil {
		span.SetStatus(codes.Error, "短信网关请求失败")
	}
}
