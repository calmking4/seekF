package user

import (
	"mime"
	"net/http"
	userreq "seekF-backend/internal/dto/user/user_req"
	userresp "seekF-backend/internal/dto/user/user_resp"
	"seekF-backend/internal/pkg/resp"
	userservice "seekF-backend/internal/services/user_service"

	"github.com/gin-gonic/gin"
)

type KnowledgeController struct {
	knowledgeService userservice.KnowledgeService
}

func NewKnowledgeController(knowledgeService userservice.KnowledgeService) *KnowledgeController {
	return &KnowledgeController{
		knowledgeService: knowledgeService,
	}
}

// AddDocument 添加文档
func (c *KnowledgeController) AddDocument(ctx *gin.Context) {
	userId := ctx.GetString("Uuid")
	if userId == "" {
		resp.Error(ctx, "获取用户信息失败", http.StatusBadRequest)
		return
	}

	var req userreq.AddKnowledgeRequest
	if err := ctx.ShouldBind(&req); err != nil {
		resp.Error(ctx, "参数错误", http.StatusBadRequest)
		return
	}

	if req.FileName == "" || req.FileUrl == "" || req.FileType == "" {
		resp.Error(ctx, "缺少必要参数", http.StatusBadRequest)
		return
	}

	docInfo, err := c.knowledgeService.AddDocument(ctx.Request.Context(), userId, req.FileName, req.FileUrl, req.FileType)
	if err != nil {
		resp.Error(ctx, err.Error(), http.StatusBadRequest)
		return
	}

	resp.Success(ctx, "已提交导入", userresp.AddKnowledgeRespond{
		Uuid:     docInfo.Uuid,
		ChunkCnt: docInfo.ChunkCnt,
		Status:   docInfo.Status,
	})
}

// ListDocuments 获取文档列表
func (c *KnowledgeController) ListDocuments(ctx *gin.Context) {
	userId := ctx.GetString("Uuid")
	if userId == "" {
		resp.Error(ctx, "获取用户信息失败", http.StatusBadRequest)
		return
	}

	list, err := c.knowledgeService.ListDocuments(ctx.Request.Context(), userId)
	if err != nil {
		resp.Error(ctx, err.Error(), http.StatusBadRequest)
		return
	}

	var items []userresp.KnowledgeDocItem
	for _, doc := range list {
		items = append(items, userresp.KnowledgeDocItem{
			Uuid:        doc.Uuid,
			FileName:    doc.FileName,
			FileUrl:     doc.FileUrl,
			FileType:    doc.FileType,
			ChunkCnt:    doc.ChunkCnt,
			CreatedAt:   doc.CreatedAt,
			Status:      doc.Status,
			ImportError: doc.ImportError,
		})
	}

	resp.Success(ctx, "获取成功", userresp.ListKnowledgeRespond{
		List: items,
	})
}

// RetryDocument 重新排队失败的导入任务。
func (c *KnowledgeController) RetryDocument(ctx *gin.Context) {
	var req userreq.RemoveKnowledgeRequest
	if err := ctx.ShouldBind(&req); err != nil || req.Uuid == "" {
		resp.Error(ctx, "文档参数错误", http.StatusBadRequest)
		return
	}
	if err := c.knowledgeService.RetryDocument(ctx.Request.Context(), ctx.GetString("Uuid"), req.Uuid); err != nil {
		resp.Error(ctx, err.Error(), http.StatusBadRequest)
		return
	}
	resp.Success(ctx, "已重新提交导入", nil)
}

// DownloadDocument 下载当前用户拥有的知识文档原件。
func (c *KnowledgeController) DownloadDocument(ctx *gin.Context) {
	stream, filename, err := c.knowledgeService.OpenDocument(ctx.Request.Context(), ctx.GetString("Uuid"), ctx.Query("uuid"))
	if err != nil {
		resp.Error(ctx, "获取知识文档原文件失败", http.StatusNotFound)
		return
	}
	defer stream.Body.Close()
	ctx.DataFromReader(http.StatusOK, stream.Length, "application/octet-stream", stream.Body, map[string]string{
		"Content-Disposition": mime.FormatMediaType("attachment", map[string]string{"filename": filename}),
		"Cache-Control":       "private, no-store",
	})
}

// RemoveDocument 删除文档
func (c *KnowledgeController) RemoveDocument(ctx *gin.Context) {
	userId := ctx.GetString("Uuid")
	if userId == "" {
		resp.Error(ctx, "获取用户信息失败", http.StatusBadRequest)
		return
	}

	var req userreq.RemoveKnowledgeRequest
	if err := ctx.ShouldBind(&req); err != nil {
		resp.Error(ctx, "参数错误", http.StatusBadRequest)
		return
	}

	if req.Uuid == "" {
		resp.Error(ctx, "uuid不能为空", http.StatusBadRequest)
		return
	}

	err := c.knowledgeService.RemoveDocument(ctx.Request.Context(), userId, req.Uuid)
	if err != nil {
		resp.Error(ctx, err.Error(), http.StatusBadRequest)
		return
	}

	resp.Success(ctx, "删除成功", nil)
}

// GetDocumentContent 获取文档内容
func (c *KnowledgeController) GetDocumentContent(ctx *gin.Context) {
	userId := ctx.GetString("Uuid")
	if userId == "" {
		resp.Error(ctx, "获取用户信息失败", http.StatusBadRequest)
		return
	}

	var req userreq.GetKnowledgeContentRequest
	if err := ctx.ShouldBind(&req); err != nil {
		resp.Error(ctx, "参数错误", http.StatusBadRequest)
		return
	}

	content, err := c.knowledgeService.GetDocumentContent(ctx.Request.Context(), userId, req.Uuid, req.ChunkNumbers)
	if err != nil {
		resp.Error(ctx, err.Error(), http.StatusBadRequest)
		return
	}

	resp.Success(ctx, "获取成功", content)
}
