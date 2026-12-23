package rag

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	pdf "github.com/Detective-XH/gopdf"
	"seekF-backend/internal/pkg/constants"
	"seekF-backend/internal/pkg/observability"
)

// 文档解析请求和结果限制。
const (
	documentAPI          = "https://open.bigmodel.cn/api/paas/v4"
	documentResultLimit  = 8 << 20
	documentArchiveLimit = 32 << 20
)

// ErrDocumentParserTaskFailed 表示远端任务已终止，重试时应重新提交。
var ErrDocumentParserTaskFailed = errors.New("智谱文件解析任务已失败或过期")

var documentHTTP = &http.Client{Timeout: 4 * time.Minute, Transport: observability.TraceHTTPTransport(http.DefaultTransport)}

// PDFNeedsOCR 逐页检查可用文本与图片覆盖范围，识别含明显扫描页的 PDF。
func PDFNeedsOCR(ctx context.Context, source io.ReaderAt, size int64) (bool, int, error) {
	doc, err := pdf.NewReader(source, size)
	if err != nil {
		return false, 0, fmt.Errorf("打开 PDF 失败: %w", err)
	}
	pages := doc.NumPage()
	if pages < 1 {
		return false, 0, fmt.Errorf("PDF 没有可解析的页面")
	}
	for _, page := range doc.Pages() {
		if err := ctx.Err(); err != nil {
			return false, pages, err
		}
		summary, err := page.ExtractionSummary()
		if err != nil || summary.ImageCoverage < 0.5 {
			continue
		}
		// 有些扫描页只带独立的页码文字，仍然需要识别图片中的正文。
		if !summary.HasText {
			return true, pages, nil
		}
		for _, warning := range summary.Warnings {
			if warning.Code == pdf.WarningSparseText {
				return true, pages, nil
			}
		}
	}
	return false, pages, nil
}

// SubmitLiteDocument 以流式表单将原文件交给智谱 Lite。
func SubmitLiteDocument(ctx context.Context, key, filename, format string, source io.Reader) (string, error) {
	reader, writer := io.Pipe()
	defer reader.Close()
	form := multipart.NewWriter(writer)
	go func() {
		err := form.WriteField("tool_type", "lite")
		if err == nil {
			err = form.WriteField("file_type", strings.ToUpper(format))
		}
		if err == nil {
			var part io.Writer
			part, err = form.CreateFormFile("file", filename)
			if err == nil {
				_, err = io.Copy(part, source)
			}
		}
		if err == nil {
			err = form.Close()
		}
		_ = writer.CloseWithError(err)
	}()

	var result struct {
		Success *bool  `json:"success"`
		TaskID  string `json:"task_id"`
	}
	if err := requestDocumentAPI(ctx, key, http.MethodPost, "/files/parser/create", form.FormDataContentType(), reader, &result); err != nil {
		return "", err
	}
	if (result.Success != nil && !*result.Success) || result.TaskID == "" || len(result.TaskID) > 128 {
		return "", fmt.Errorf("智谱 Lite 未返回有效任务标识")
	}
	return result.TaskID, nil
}

// LiteDocumentResult 查询异步解析状态并读取完整结果。
func LiteDocumentResult(ctx context.Context, key, taskID string) (string, bool, error) {
	var result struct {
		Status  string `json:"status"`
		URL     string `json:"parsing_result_url"`
		Content string `json:"content"`
	}
	endpoint := "/files/parser/result/" + url.PathEscape(taskID) + "/download_link"
	if err := requestDocumentAPI(ctx, key, http.MethodGet, endpoint, "", nil, &result); err != nil {
		var httpError documentHTTPError
		if errors.As(err, &httpError) && (httpError.code == http.StatusNotFound || httpError.code == http.StatusGone) {
			return "", false, ErrDocumentParserTaskFailed
		}
		return "", false, err
	}
	switch result.Status {
	case "processing":
		return "", false, nil
	case "succeeded":
		if result.URL == "" {
			return result.Content, true, nil
		}
		content, err := readLiteDocumentResult(ctx, result.URL)
		return content, true, err
	case "failed":
		return "", false, ErrDocumentParserTaskFailed
	default:
		return "", false, fmt.Errorf("智谱 Lite 返回未知任务状态")
	}
}

// OCRDocument 在线识别整份 PDF 并按解析响应返回正文。
func OCRDocument(ctx context.Context, key, signedURL, documentID string, pages int) (string, error) {
	if pages > constants.KnowledgeOCRMaxPages {
		return "", fmt.Errorf("扫描 PDF 超过100页，请拆分后重新导入")
	}
	body, err := json.Marshal(map[string]string{"model": "glm-ocr", "file": signedURL, "request_id": documentID})
	if err != nil {
		return "", fmt.Errorf("编码 OCR 请求失败: %w", err)
	}
	var result struct {
		Markdown string `json:"md_results"`
		Text     string `json:"text"`
	}
	if err := requestDocumentAPI(ctx, key, http.MethodPost, "/layout_parsing", "application/json", bytes.NewReader(body), &result); err != nil {
		return "", err
	}
	if strings.TrimSpace(result.Markdown) != "" {
		return result.Markdown, nil
	}
	return result.Text, nil
}

type documentHTTPError struct {
	code int
}

// Error 返回智谱接口的 HTTP 状态。
func (e documentHTTPError) Error() string {
	return fmt.Sprintf("智谱文档服务请求失败（HTTP %d）", e.code)
}

// requestDocumentAPI 向智谱接口发起有界请求并解码响应。
func requestDocumentAPI(ctx context.Context, key, method, endpoint, contentType string, source io.Reader, result any) error {
	req, err := http.NewRequestWithContext(ctx, method, documentAPI+endpoint, source)
	if err != nil {
		return fmt.Errorf("创建智谱文档请求失败: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := documentHTTP.Do(req)
	if err != nil {
		return fmt.Errorf("连接智谱文档服务失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return documentHTTPError{code: resp.StatusCode}
	}
	data, err := readDocumentBytes(resp.Body, documentArchiveLimit)
	if err != nil {
		return err
	}
	var envelope struct {
		Error *struct {
			Code json.RawMessage `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return fmt.Errorf("解析智谱文档响应失败: %w", err)
	}
	if envelope.Error != nil {
		return fmt.Errorf("智谱文档服务返回错误（代码 %s）", envelope.Error.Code)
	}
	if err := json.Unmarshal(data, result); err != nil {
		return fmt.Errorf("解析智谱文档结果失败: %w", err)
	}
	return nil
}

// readLiteDocumentResult 读取智谱签发的纯文本或 ZIP 解析结果。
func readLiteDocumentResult(ctx context.Context, resultURL string) (string, error) {
	parsed, err := url.Parse(resultURL)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return "", fmt.Errorf("智谱解析结果下载地址无效")
	}
	// 智谱可能返回 UFile 的 HTTP 签名地址。沿用签名，以 HTTPS 读取文档结果。
	if parsed.Scheme == "http" && parsed.Host == "file-extract.cn-wlcb.ufileos.com" {
		parsed.Scheme = "https"
	}
	if parsed.Scheme != "https" {
		return "", fmt.Errorf("智谱解析结果下载地址无效")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "", fmt.Errorf("创建解析结果下载请求失败")
	}
	client := *documentHTTP
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("下载智谱解析结果失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载智谱解析结果失败（HTTP %d）", resp.StatusCode)
	}
	data, err := readDocumentBytes(resp.Body, documentArchiveLimit)
	if err != nil {
		return "", err
	}
	if !bytes.HasPrefix(data, []byte{'P', 'K', 3, 4}) {
		if len(data) > documentResultLimit || !utf8.Valid(data) {
			return "", fmt.Errorf("智谱解析文本过大或编码无效")
		}
		return string(data), nil
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("读取智谱解析压缩包失败: %w", err)
	}
	for _, extension := range []string{".md", ".txt"} {
		for _, entry := range archive.File {
			if strings.EqualFold(path.Ext(entry.Name), extension) && !entry.FileInfo().IsDir() {
				file, err := entry.Open()
				if err != nil {
					return "", fmt.Errorf("打开智谱解析结果失败: %w", err)
				}
				content, err := readDocumentBytes(file, documentResultLimit)
				file.Close()
				return string(content), err
			}
		}
	}
	return "", fmt.Errorf("智谱解析结果中没有文本文件")
}

// readDocumentBytes 读取内容并拒绝超过限制的结果。
func readDocumentBytes(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("读取文档结果失败: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("文档解析结果超过大小限制")
	}
	return data, nil
}
