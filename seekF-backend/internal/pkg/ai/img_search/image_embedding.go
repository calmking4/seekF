package imgsearch

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"time"

	"seekF-backend/internal/configs"
	"seekF-backend/internal/pkg/constants"
)

// ErrInvalidEmbeddingImage 表示输入不是受支持的搜索图片。
var ErrInvalidEmbeddingImage = errors.New("请上传大小不超过10MB的JPEG或PNG图片")

var imageEmbeddingClient = &http.Client{
	Timeout: 12 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// EmbedImage 通过百炼在线接口提取单张图片的向量。
func EmbedImage(ctx context.Context, source io.Reader) ([]float32, error) {
	data, err := io.ReadAll(io.LimitReader(source, constants.DiscoverImageQueryMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取搜索图片失败: %w", err)
	}
	if len(data) > constants.DiscoverImageQueryMaxBytes {
		return nil, ErrInvalidEmbeddingImage
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > constants.DiscoverImageMaxPixels/cfg.Height {
		return nil, ErrInvalidEmbeddingImage
	}
	config := configs.GetConfig()
	if config == nil || config.AIModelConfig.QwenApiKey == "" {
		return nil, fmt.Errorf("图片向量服务缺少百炼凭证")
	}
	search := config.DiscoverImageSearchConfig
	if search.Model == "" || search.EmbeddingURL == "" {
		return nil, fmt.Errorf("图片向量服务缺少模型或接口配置")
	}
	body, err := json.Marshal(map[string]any{
		"model": search.Model,
		"input": map[string]any{"contents": []map[string]string{
			{"image": "data:image/" + format + ";base64," + base64.StdEncoding.EncodeToString(data)},
		}},
		"parameters": map[string]any{"dimension": constants.DiscoverImageVectorSize, "enable_fusion": true},
	})
	if err != nil {
		return nil, fmt.Errorf("编码图片向量请求失败: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, search.EmbeddingURL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("创建图片向量请求失败: %w", err)
	}
	if req.URL.Scheme != "https" || req.URL.Hostname() == "" {
		return nil, fmt.Errorf("图片向量接口必须使用有效的HTTPS地址")
	}
	req.Header.Set("Authorization", "Bearer "+config.AIModelConfig.QwenApiKey)
	req.Header.Set("Content-Type", "application/json")
	res, err := imageEmbeddingClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("调用百炼图片向量接口失败: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("百炼图片向量接口返回状态%d", res.StatusCode)
	}
	var result struct {
		Output struct {
			Embeddings []struct {
				Embedding []float32 `json:"embedding"`
			} `json:"embeddings"`
		} `json:"output"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&result); err != nil {
		return nil, fmt.Errorf("解析图片向量响应失败: %w", err)
	}
	if len(result.Output.Embeddings) != 1 || len(result.Output.Embeddings[0].Embedding) != constants.DiscoverImageVectorSize {
		return nil, fmt.Errorf("百炼图片向量响应维度不匹配")
	}
	vector := result.Output.Embeddings[0].Embedding
	var norm float64
	for _, value := range vector {
		norm += float64(value) * float64(value)
	}
	if norm == 0 || math.IsNaN(norm) || math.IsInf(norm, 0) {
		return nil, fmt.Errorf("百炼返回无效图片向量")
	}
	return vector, nil
}
