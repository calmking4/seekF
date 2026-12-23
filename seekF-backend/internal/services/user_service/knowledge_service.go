package userservice

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"seekF-backend/internal/configs"
	userdao "seekF-backend/internal/dao/user_dao"
	"seekF-backend/internal/models"
	"seekF-backend/internal/pkg/ai/rag"
	"seekF-backend/internal/pkg/constants"
	"seekF-backend/internal/pkg/db"
	"seekF-backend/internal/pkg/observability"
	"seekF-backend/internal/pkg/upload/oss"
	"seekF-backend/internal/pkg/util"
	"seekF-backend/internal/pkg/zlog"

	"gorm.io/gorm"
)

// httpClient 带超时的 HTTP 客户端
var httpClient = &http.Client{
	Timeout: 30 * time.Second,
	Transport: observability.TraceHTTPTransport(&http.Transport{
		MaxIdleConns:        100,
		IdleConnTimeout:     90 * time.Second,
		MaxIdleConnsPerHost: 10,
	}),
}

// maxDownloadSize 最大下载大小 10MB
const maxDownloadSize = 10 * 1024 * 1024

// 知识库后台轮询、执行与租约超时。
const (
	knowledgeImportPollInterval = 2 * time.Second
	knowledgeImportTimeout      = 8 * time.Minute
	knowledgeImportLease        = 10 * time.Minute
)

var errKnowledgeImportCancelled = errors.New("知识文档导入已取消")

// SearchResult 保存命中分块正文、文档信息及检索分数。
type SearchResult struct {
	Text        string
	Score       float32
	DocUUID     string
	FileName    string
	ChunkIndex  int
	RerankScore *float64
}

type KnowledgeService interface {
	AddDocument(ctx context.Context, userId, fileName, fileURL, fileType string) (*DocInfo, error)
	ListDocuments(ctx context.Context, userId string) ([]DocInfo, error)
	RemoveDocument(ctx context.Context, userId, uuid string) error
	// 重新排队失败的导入任务。
	RetryDocument(ctx context.Context, userId, uuid string) error
	// 读取用户拥有的知识文档原文件。
	OpenDocument(ctx context.Context, userId, uuid string) (*oss.ResourceStream, string, error)
	Search(ctx context.Context, userId, query string, topK int) ([]SearchResult, error)
	// 获取文档正文，可按指定分块生成高亮预览。
	GetDocumentContent(ctx context.Context, userId, uuid string, chunkNumbers []int) (*KnowledgeDocumentContent, error)
}

type KnowledgeServiceImpl struct {
	knowledgeDAO      userdao.KnowledgeDAO
	knowledgeChunkDAO userdao.KnowledgeChunkDAO
}

// DocInfo 文档信息
type DocInfo struct {
	Uuid        string
	FileName    string
	FileUrl     string
	FileType    string
	ChunkCnt    int
	CreatedAt   string
	Status      string
	ImportError string
}

func NewKnowledgeService(knowledgeDAO userdao.KnowledgeDAO, knowledgeChunkDAO userdao.KnowledgeChunkDAO) KnowledgeService {
	return &KnowledgeServiceImpl{
		knowledgeDAO:      knowledgeDAO,
		knowledgeChunkDAO: knowledgeChunkDAO,
	}
}

// StartKnowledgeImports 启动受服务退出信号管理的持久化导入任务处理器。
func StartKnowledgeImports(ctx context.Context) {
	service := &KnowledgeServiceImpl{}
	go service.runKnowledgeImports(ctx)
}

// collectionName 获取用户专属的向量集合名称
func (s *KnowledgeServiceImpl) collectionName(userId string) string {
	return "knowledge_" + userId
}

// AddDocument 校验上传归属并持久化待处理导入任务。
func (s *KnowledgeServiceImpl) AddDocument(ctx context.Context, userId, fileName, fileURL, fileType string) (*DocInfo, error) {
	fileName = path.Base(strings.ReplaceAll(fileName, "\\", "/"))
	if knowledgeFileType(fileName) != fileType || fileType == "" || len([]rune(fileName)) > 255 || strings.ContainsFunc(fileName, unicode.IsControl) {
		return nil, fmt.Errorf("知识文档文件名或格式无效")
	}
	var doc *models.Knowledge
	err := db.GormDB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		asset, err := userdao.NewFileDAO(tx).FindAssetForUpdate(ctx, fileURL)
		if err != nil {
			return err
		}
		if asset == nil || asset.UserId != userId || asset.State != 1 || asset.Category != string(oss.KnowledgeDoc) ||
			!oss.IsCategoryObjectKey(asset.ObjectKey, oss.KnowledgeDoc) || knowledgeFileType(asset.ObjectKey) != fileType ||
			asset.Size <= 0 || asset.Size > constants.KnowledgeMaxFileBytes {
			return fmt.Errorf("知识文档上传记录不存在、无权访问或格式无效")
		}
		dao := userdao.NewKnowledgeDAO(tx)
		doc, err = dao.FindImportBySource(ctx, userId, asset.ObjectKey)
		if err != nil || doc != nil {
			return err
		}
		doc = &models.Knowledge{
			Uuid: "K" + util.GetNowAndLenRandomString(11), UserId: userId, FileName: fileName, FileUrl: asset.URL,
			FileType: fileType, SourceKey: asset.ObjectKey, ImportStatus: constants.KnowledgePending,
		}
		return dao.Create(ctx, doc)
	})
	if err != nil {
		return nil, err
	}
	info := knowledgeDocInfo(*doc)
	return &info, nil
}

// ListDocuments 获取用户知识文档及导入状态。
func (s *KnowledgeServiceImpl) ListDocuments(ctx context.Context, userId string) ([]DocInfo, error) {
	docs, err := s.knowledgeDAO.FindByUserId(ctx, userId)
	if err != nil {
		return nil, err
	}
	result := make([]DocInfo, 0, len(docs))
	for _, doc := range docs {
		result = append(result, knowledgeDocInfo(doc))
	}
	return result, nil
}

// knowledgeDocInfo 将文档记录转换成接口数据。
func knowledgeDocInfo(doc models.Knowledge) DocInfo {
	return DocInfo{Uuid: doc.Uuid, FileName: doc.FileName, FileUrl: doc.FileUrl, FileType: doc.FileType,
		ChunkCnt: doc.ChunkCount, CreatedAt: doc.CreatedAt.Format("2006-01-02 15:04:05"),
		Status: doc.ImportStatus, ImportError: doc.ImportError}
}

// RemoveDocument 隐藏文档并安排后台安全清理。
func (s *KnowledgeServiceImpl) RemoveDocument(ctx context.Context, userId, uuid string) error {
	return changeKnowledgeImport(ctx, userId, uuid, func(_ *models.Knowledge) (map[string]any, error) {
		return map[string]any{"import_status": constants.KnowledgeDeleting}, nil
	})
}

// RetryDocument 重新排队失败的导入任务并保留已取得的结果。
func (s *KnowledgeServiceImpl) RetryDocument(ctx context.Context, userId, uuid string) error {
	return changeKnowledgeImport(ctx, userId, uuid, func(doc *models.Knowledge) (map[string]any, error) {
		if doc.ImportStatus != constants.KnowledgeFailed {
			return nil, fmt.Errorf("仅失败的导入任务可以重试")
		}
		return map[string]any{"import_status": constants.KnowledgePending, "import_error": "", "lease_until": nil}, nil
	})
}

// OpenDocument 验证归属后使用服务端凭据读取原始知识文档。
func (s *KnowledgeServiceImpl) OpenDocument(ctx context.Context, userId, uuid string) (*oss.ResourceStream, string, error) {
	doc, err := s.knowledgeDAO.FindByUuid(ctx, uuid)
	if err != nil {
		return nil, "", err
	}
	if doc == nil || doc.UserId != userId || doc.ImportStatus == constants.KnowledgeDeleting {
		return nil, "", fmt.Errorf("文档不存在或无权访问")
	}
	key := doc.SourceKey
	if key == "" {
		key = oss.ObjectKeyFromURL(doc.FileUrl)
	}
	if !oss.IsCategoryObjectKey(key, oss.KnowledgeDoc) {
		return nil, "", fmt.Errorf("知识文档原文件地址无效")
	}
	stream, err := oss.OpenResource(ctx, key, "")
	if err != nil {
		return nil, "", fmt.Errorf("读取知识文档原文件失败: %w", err)
	}
	return stream, doc.FileName, nil
}

// changeKnowledgeImport 锁定并验证当前用户拥有文档后更新任务。
func changeKnowledgeImport(ctx context.Context, userId, uuid string, change func(*models.Knowledge) (map[string]any, error)) error {
	return db.GormDB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		dao := userdao.NewKnowledgeDAO(tx)
		doc, err := dao.Lock(ctx, uuid)
		if err != nil {
			return err
		}
		if doc == nil || doc.UserId != userId {
			return fmt.Errorf("文档不存在或无权操作")
		}
		values, err := change(doc)
		if err != nil {
			return err
		}
		return dao.UpdateImport(ctx, uuid, values)
	})
}

// Search 在知识库中搜索相关内容，使用混合检索（Dense + Sparse 向量）
func (s *KnowledgeServiceImpl) Search(ctx context.Context, userId, query string, topK int) ([]SearchResult, error) {
	ragInst := rag.GetRAG()
	if ragInst == nil {
		return nil, fmt.Errorf("知识库服务未初始化")
	}
	collectionName := s.collectionName(userId)

	// 1. 混合检索，获取 docUUID 和 chunkIdx
	readyIDs, err := s.knowledgeDAO.ListReadyUUIDs(ctx, userId)
	if err != nil {
		return nil, fmt.Errorf("查询可检索文档失败: %w", err)
	}
	if len(readyIDs) == 0 {
		return nil, nil
	}
	vectorResults, err := ragInst.HybridSearch(ctx, collectionName, query, topK, readyIDs)
	if err != nil {
		return nil, err
	}

	if len(vectorResults) == 0 {
		return nil, nil
	}

	// 2. 收集所有 docUUID，一次性批量查询
	docUUIDSet := make(map[string]struct{})
	for _, vr := range vectorResults {
		docUUIDSet[vr.DocUUID] = struct{}{}
	}
	docUUIDs := make([]string, 0, len(docUUIDSet))
	for uuid := range docUUIDSet {
		docUUIDs = append(docUUIDs, uuid)
	}

	docs, err := s.knowledgeDAO.FindByUserAndUUIDs(ctx, userId, docUUIDs)
	if err != nil {
		return nil, fmt.Errorf("查询候选文档失败: %w", err)
	}
	docNames := make(map[string]string, len(docs))
	docUUIDs = docUUIDs[:0]
	for _, doc := range docs {
		docNames[doc.Uuid] = doc.FileName
		docUUIDs = append(docUUIDs, doc.Uuid)
	}

	// 3. 批量读取归属已确认的文档分块。
	chunks, err := s.knowledgeChunkDAO.FindByDocUUIDs(ctx, docUUIDs)
	if err != nil {
		return nil, fmt.Errorf("查询分块文本失败: %w", err)
	}

	// 4. 构建索引 map: "docUUID:chunkIdx" -> content
	chunkTexts := make(map[string]string, len(chunks))
	for _, chunk := range chunks {
		key := fmt.Sprintf("%s:%d", chunk.DocUUID, chunk.ChunkIdx)
		chunkTexts[key] = chunk.Content
	}

	// 5. 组装结果
	var results []SearchResult
	for _, vr := range vectorResults {
		key := fmt.Sprintf("%s:%d", vr.DocUUID, vr.ChunkIdx)
		text, ok := chunkTexts[key]
		if !ok {
			zlog.Warn(ctx, "未找到分块文本: "+key)
			continue
		}
		results = append(results, SearchResult{
			Text: text, Score: vr.Score,
			DocUUID: vr.DocUUID, FileName: docNames[vr.DocUUID], ChunkIndex: vr.ChunkIdx,
		})
	}

	return results, nil
}

// downloadFile 从URL下载文件内容（带超时和大小限制）
func (s *KnowledgeServiceImpl) downloadFile(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", err
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	// 限制下载大小，防止内存耗尽
	limitedReader := io.LimitReader(resp.Body, maxDownloadSize)
	body, err := io.ReadAll(limitedReader)
	if err != nil {
		return "", err
	}

	// 检查是否超出限制
	if int64(len(body)) >= maxDownloadSize {
		return "", fmt.Errorf("文件大小超过限制（最大 10MB）")
	}

	content := string(body)
	return content, nil
}

// KnowledgeDocumentContent 返回原始文档或包含高亮信息的分段预览。
type KnowledgeDocumentContent struct {
	Content  string            `json:"content"`
	Segments []rag.TextSegment `json:"segments,omitempty"`
}

// GetDocumentContent 获取原始文档，并在指定分块时生成高亮预览。
func (s *KnowledgeServiceImpl) GetDocumentContent(ctx context.Context, userId, uuid string, chunkNumbers []int) (*KnowledgeDocumentContent, error) {
	if len(chunkNumbers) > constants.KnowledgeContextLimit {
		return nil, fmt.Errorf("最多可高亮%d个文档分块", constants.KnowledgeContextLimit)
	}
	doc, err := s.knowledgeDAO.FindByUuid(ctx, uuid)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, fmt.Errorf("知识库文档不存在")
	}
	if doc.UserId != userId {
		return nil, fmt.Errorf("无权限访问")
	}

	if doc.ImportStatus != constants.KnowledgeReady {
		return nil, fmt.Errorf("文档尚未完成导入")
	}
	var content string
	if doc.ParsedText != nil {
		content = *doc.ParsedText
	} else {
		content, err = s.downloadFile(ctx, doc.FileUrl)
		if err != nil {
			return nil, fmt.Errorf("获取文件内容失败: %w", err)
		}
	}
	if len(chunkNumbers) == 0 {
		return &KnowledgeDocumentContent{Content: content}, nil
	}
	indices := make([]int, len(chunkNumbers))
	for i, number := range chunkNumbers {
		indices[i] = number - 1
	}
	chunks, err := s.knowledgeChunkDAO.FindByDocUUIDsAndChunkIdx(ctx, uuid, indices)
	if err != nil {
		return nil, fmt.Errorf("查询命中分块失败: %w", err)
	}
	if len(chunks) == 0 {
		return &KnowledgeDocumentContent{Content: content}, nil
	}
	matches := make(map[int]string, len(chunks))
	for _, chunk := range chunks {
		matches[chunk.ChunkIdx] = chunk.Content
	}
	previewText := content
	if doc.ParsedText == nil && doc.FileType == "md" {
		previewText = rag.NormalizeMarkdown(previewText)
	}
	splitter := rag.NewTextSplitter(constants.KnowledgeChunkSize, constants.KnowledgeChunkOverlap)
	if segments := splitter.HighlightChunks(previewText, matches); len(segments) > 0 {
		return &KnowledgeDocumentContent{Segments: segments}, nil
	}

	return &KnowledgeDocumentContent{Content: content}, nil
}

// runKnowledgeImports 连续处理任务，空闲时按间隔查询数据库。
func (s *KnowledgeServiceImpl) runKnowledgeImports(ctx context.Context) {
	timer := time.NewTicker(knowledgeImportPollInterval)
	defer timer.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		doc, err := claimKnowledgeImport(ctx)
		if err != nil {
			zlog.Error(ctx, "认领知识文档任务失败: "+err.Error())
		}
		if err == nil && doc != nil {
			s.executeKnowledgeImport(ctx, doc)
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}

// claimKnowledgeImport 为一个待处理任务分配租约，避免多实例重复执行。
func claimKnowledgeImport(ctx context.Context) (*models.Knowledge, error) {
	var doc *models.Knowledge
	err := db.GormDB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		dao := userdao.NewKnowledgeDAO(tx)
		now := time.Now().Truncate(time.Millisecond)
		var err error
		doc, err = dao.LockNextImport(ctx, now)
		if err != nil || doc == nil {
			return err
		}
		lease := now.Add(knowledgeImportLease)
		doc.LeaseUntil = &lease
		switch {
		case doc.ImportStatus == constants.KnowledgeDeleting:
		case doc.ParsedText != nil:
			doc.ImportStatus = constants.KnowledgeIndexing
		default:
			doc.ImportStatus = constants.KnowledgeParsing
		}
		return dao.UpdateImport(ctx, doc.Uuid, map[string]any{"lease_until": lease, "import_status": doc.ImportStatus})
	})
	return doc, err
}

// executeKnowledgeImport 执行导入或删除，保存失败信息供用户重试。
func (s *KnowledgeServiceImpl) executeKnowledgeImport(parent context.Context, doc *models.Knowledge) {
	ctx, cancel := context.WithTimeout(parent, knowledgeImportTimeout)
	defer cancel()
	if doc.ImportStatus == constants.KnowledgeDeleting {
		if err := s.cleanKnowledgeImport(ctx, doc); err != nil {
			zlog.Error(ctx, "清理知识文档失败 "+doc.Uuid+": "+err.Error())
		}
		return
	}
	err := s.indexKnowledgeImport(ctx, doc)
	if err == nil {
		return
	}
	saveCtx, stop := context.WithTimeout(context.WithoutCancel(parent), knowledgeImportPollInterval)
	defer stop()
	saveErr := withKnowledgeImportLease(saveCtx, doc, func(tx *gorm.DB, current *models.Knowledge) error {
		values := map[string]any{"lease_until": nil}
		if parent.Err() == nil && current.ImportStatus != constants.KnowledgeDeleting {
			message := []rune(err.Error())
			if len(message) > 240 {
				message = message[:240]
			}
			values["import_status"] = constants.KnowledgeFailed
			values["import_error"] = string(message)
			if errors.Is(err, rag.ErrDocumentParserTaskFailed) {
				values["parser_task_id"] = ""
			}
		}
		return userdao.NewKnowledgeDAO(tx).UpdateImport(saveCtx, doc.Uuid, values)
	})
	if saveErr != nil && !errors.Is(saveErr, errKnowledgeImportCancelled) {
		zlog.Error(saveCtx, "保存知识文档导入状态失败 "+doc.Uuid+": "+saveErr.Error())
	}
	if !errors.Is(err, errKnowledgeImportCancelled) {
		zlog.Warn(ctx, "知识文档导入失败 "+doc.Uuid+": "+err.Error())
	}
}

// indexKnowledgeImport 保存解析结果并幂等生成文档分块与索引。
func (s *KnowledgeServiceImpl) indexKnowledgeImport(ctx context.Context, doc *models.Knowledge) error {
	if doc.ParsedText == nil {
		content, err := parseKnowledgeImport(ctx, doc)
		if err != nil {
			return err
		}
		content = strings.TrimSpace(content)
		if !utf8.ValidString(content) || content == "" || len(content) > 8<<20 {
			return fmt.Errorf("文档没有有效文本或解析文本超过大小限制")
		}
		doc.ParsedText = &content
		if err := updateActiveKnowledgeImport(ctx, doc, map[string]any{"parsed_text": content, "import_status": constants.KnowledgeIndexing}); err != nil {
			return err
		}
	}
	r := rag.GetRAG()
	if r == nil {
		return fmt.Errorf("知识库服务未初始化")
	}
	chunks := r.GetSplitter().SplitText(*doc.ParsedText)
	if len(chunks) == 0 {
		return fmt.Errorf("文档没有可供检索的文本")
	}
	collection := s.collectionName(doc.UserId)
	if err := r.EnsureCollection(ctx, collection); err != nil {
		return fmt.Errorf("初始化知识库索引失败: %w", err)
	}
	if err := updateActiveKnowledgeImport(ctx, doc, map[string]any{"import_status": constants.KnowledgeIndexing}); err != nil {
		return err
	}
	if err := r.UpsertChunks(ctx, collection, chunks, doc.Uuid); err != nil {
		return fmt.Errorf("写入知识库索引失败: %w", err)
	}
	segments := make([]models.KnowledgeChunk, len(chunks))
	for index, chunk := range chunks {
		segments[index] = models.KnowledgeChunk{DocUUID: doc.Uuid, ChunkIdx: index, Content: chunk}
	}
	return withKnowledgeImportLease(ctx, doc, func(tx *gorm.DB, current *models.Knowledge) error {
		if current.ImportStatus == constants.KnowledgeDeleting {
			return errKnowledgeImportCancelled
		}
		chunkDAO := userdao.NewKnowledgeChunkDAO(tx)
		if err := chunkDAO.DeleteByDocUUID(ctx, doc.Uuid); err != nil {
			return err
		}
		if err := chunkDAO.BatchCreate(ctx, segments); err != nil {
			return err
		}
		return userdao.NewKnowledgeDAO(tx).UpdateImport(ctx, doc.Uuid, map[string]any{
			"import_status": constants.KnowledgeReady, "chunk_count": len(segments), "lease_until": nil, "import_error": "",
		})
	})
}

// withKnowledgeImportLease 只有当前任务租约持有者可以提交状态。
func withKnowledgeImportLease(ctx context.Context, doc *models.Knowledge, action func(*gorm.DB, *models.Knowledge) error) error {
	return db.GormDB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		current, err := userdao.NewKnowledgeDAO(tx).Lock(ctx, doc.Uuid)
		if err != nil {
			return err
		}
		if current == nil || current.LeaseUntil == nil || !current.LeaseUntil.Equal(*doc.LeaseUntil) ||
			!current.LeaseUntil.After(time.Now()) {
			return errKnowledgeImportCancelled
		}
		return action(tx, current)
	})
}

// updateActiveKnowledgeImport 在文档仍处于活动状态时更新导入记录。
func updateActiveKnowledgeImport(ctx context.Context, doc *models.Knowledge, values map[string]any) error {
	return withKnowledgeImportLease(ctx, doc, func(tx *gorm.DB, current *models.Knowledge) error {
		if current.ImportStatus == constants.KnowledgeDeleting {
			return errKnowledgeImportCancelled
		}
		return userdao.NewKnowledgeDAO(tx).UpdateImport(ctx, doc.Uuid, values)
	})
}

// cleanKnowledgeImport 删除索引、原文件和数据库记录，失败后由租约机制再次尝试。
func (s *KnowledgeServiceImpl) cleanKnowledgeImport(ctx context.Context, doc *models.Knowledge) error {
	if doc.ParsedText != nil || doc.ChunkCount > 0 {
		r := rag.GetRAG()
		if r == nil {
			return fmt.Errorf("知识库服务未初始化")
		}
		collection := s.collectionName(doc.UserId)
		if err := r.EnsureCollection(ctx, collection); err != nil {
			return err
		}
		if err := r.DeleteChunks(ctx, collection, doc.Uuid); err != nil {
			return err
		}
	}
	if doc.SourceKey != "" {
		if err := oss.DeleteFile(ctx, doc.SourceKey); err != nil {
			return err
		}
	}
	return withKnowledgeImportLease(ctx, doc, func(tx *gorm.DB, _ *models.Knowledge) error {
		if err := userdao.NewKnowledgeChunkDAO(tx).DeleteByDocUUID(ctx, doc.Uuid); err != nil {
			return err
		}
		if doc.SourceKey != "" {
			fileDAO := userdao.NewFileDAO(tx)
			asset, err := fileDAO.FindAssetForUpdate(ctx, doc.FileUrl)
			if err != nil {
				return err
			}
			if asset != nil {
				asset.State = 2
				if err := fileDAO.SaveAsset(ctx, asset); err != nil {
					return err
				}
			}
		}
		return userdao.NewKnowledgeDAO(tx).Delete(ctx, doc.Uuid)
	})
}

// parseKnowledgeImport 选择在线解析服务，恢复已有的 Lite 任务时直接查询其结果。
func parseKnowledgeImport(ctx context.Context, doc *models.Knowledge) (string, error) {
	key := strings.TrimSpace(configs.GetConfig().GlmApiKey)
	if key == "" {
		return "", fmt.Errorf("知识库未配置智谱 API 凭证")
	}
	if doc.ParserTaskID == "" {
		if err := submitKnowledgeImport(ctx, doc, key); err != nil {
			return "", err
		}
		if doc.ParserTaskID == "" {
			signedURL, err := oss.SignResourceURL(ctx, doc.SourceKey)
			if err != nil {
				return "", fmt.Errorf("签发 OCR 文件访问地址失败")
			}
			return rag.OCRDocument(ctx, key, signedURL, doc.Uuid, 0)
		}
	}
	for delay := time.Second; ; delay = min(delay*2, 15*time.Second) {
		if err := updateActiveKnowledgeImport(ctx, doc, map[string]any{"import_status": constants.KnowledgeParsing}); err != nil {
			return "", err
		}
		content, ready, err := rag.LiteDocumentResult(ctx, key, doc.ParserTaskID)
		if ready || err != nil {
			return content, err
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", fmt.Errorf("等待智谱 Lite 解析超时: %w", ctx.Err())
		case <-timer.C:
		}
	}
}

// submitKnowledgeImport 验证文件内容，提交 Lite 或选中在线 OCR。
func submitKnowledgeImport(ctx context.Context, doc *models.Knowledge, key string) error {
	stream, err := oss.OpenResource(ctx, doc.SourceKey, "")
	if err != nil {
		return fmt.Errorf("读取知识文档原文件失败")
	}
	defer stream.Body.Close()
	if stream.Length <= 0 || stream.Length > constants.KnowledgeMaxFileBytes {
		return fmt.Errorf("知识文档大小无效或超过50 MB")
	}
	tmp, err := os.CreateTemp("", "seekf-knowledge-*")
	if err != nil {
		return fmt.Errorf("创建知识文档临时文件失败: %w", err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	size, err := io.Copy(tmp, io.LimitReader(stream.Body, constants.KnowledgeMaxFileBytes+1))
	if err != nil {
		return fmt.Errorf("下载知识文档失败: %w", err)
	}
	if size != stream.Length || size > constants.KnowledgeMaxFileBytes {
		return fmt.Errorf("知识文档大小校验失败")
	}
	if err := validateKnowledgeFile(tmp, size, doc.FileType); err != nil {
		return err
	}
	if doc.FileType == "pdf" {
		scanned, pages, err := rag.PDFNeedsOCR(ctx, tmp, size)
		if err != nil {
			return err
		}
		if scanned {
			if pages > constants.KnowledgeOCRMaxPages {
				return fmt.Errorf("扫描 PDF 超过100页，请拆分后重新导入")
			}
			return nil
		}
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("读取暂存知识文档失败: %w", err)
	}
	taskID, err := rag.SubmitLiteDocument(ctx, key, doc.FileName, doc.FileType, tmp)
	if err != nil {
		return err
	}
	doc.ParserTaskID = taskID
	return updateActiveKnowledgeImport(ctx, doc, map[string]any{"parser_task_id": taskID})
}

// knowledgeFileType 返回知识库允许导入的扩展名。
func knowledgeFileType(filename string) string {
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(filename)), ".")
	switch ext {
	case "pdf", "docx", "doc", "pptx", "ppt", "txt", "md", "xlsx", "xls", "csv":
		return ext
	default:
		return ""
	}
}

// validateKnowledgeFile 用文件头或包结构核对用户声明的格式。
func validateKnowledgeFile(source io.ReaderAt, size int64, format string) error {
	header := make([]byte, min(size, 1024))
	if _, err := source.ReadAt(header, 0); err != nil {
		return fmt.Errorf("读取知识文档文件头失败: %w", err)
	}
	valid := false
	switch format {
	case "pdf":
		valid = bytes.Contains(header, []byte("%PDF-"))
	case "doc", "ppt", "xls":
		valid = bytes.HasPrefix(header, []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1})
	case "docx", "pptx", "xlsx":
		bundle, err := zip.NewReader(source, size)
		if err == nil {
			main := map[string]string{"docx": "word/document.xml", "pptx": "ppt/presentation.xml", "xlsx": "xl/workbook.xml"}[format]
			for _, file := range bundle.File {
				if file.Name == main {
					valid = true
					break
				}
			}
		}
	case "txt", "md", "csv":
		valid = bytes.IndexByte(header, 0) < 0 ||
			bytes.HasPrefix(header, []byte{0xff, 0xfe}) || bytes.HasPrefix(header, []byte{0xfe, 0xff})
	}
	if !valid {
		return fmt.Errorf("文件实际内容与 .%s 格式不匹配", format)
	}
	return nil
}
