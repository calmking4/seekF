package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	userdao "seekF-backend/internal/dao/user_dao"
	"seekF-backend/internal/pkg/ai/img_search"
	"seekF-backend/internal/pkg/db"
	"seekF-backend/internal/pkg/upload/oss"
	"seekF-backend/internal/pkg/zlog"

	"github.com/mark3labs/mcp-go/mcp"
)

// DiscoverImageSearchToolName 是按图片搜索平台帖子的工具名称。
const DiscoverImageSearchToolName = "search_discover_posts_by_image"

// DiscoverImageSearchTool 按聊天图片搜索公开帖子。
type DiscoverImageSearchTool struct {
	discoverDAO userdao.DiscoverDAO
	blockDAO    userdao.BlockDAO
	userInfoDAO userdao.UserInfoDAO
}

// NewDiscoverImageSearchTool 创建图片搜帖工具。
func NewDiscoverImageSearchTool() *DiscoverImageSearchTool {
	return &DiscoverImageSearchTool{
		discoverDAO: userdao.NewDiscoverDAO(db.GormDB),
		blockDAO:    userdao.NewBlockDAO(db.GormDB),
		userInfoDAO: userdao.NewUserInfoDAO(db.GormDB),
	}
}

// GetDiscoverImageSearchTool 获取图片搜帖工具定义。
func (t *DiscoverImageSearchTool) GetDiscoverImageSearchTool() mcp.Tool {
	return mcp.NewTool(
		DiscoverImageSearchToolName,
		mcp.WithDescription("当用户要求根据聊天图片查找 seekF 站内相关帖子时使用。图片由聊天后台提供。普通识图或描述图片无需调用。"),
		mcp.WithNumber("image_index", mcp.Description("只有用户指定某一张图片时才传入从1开始的序号。省略时逐张搜索所有图片。")),
	)
}

// HandleDiscoverImageSearchRequest 查询匹配图片的帖子并返回摘要和结构化卡片。
func (t *DiscoverImageSearchTool) HandleDiscoverImageSearchRequest(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	arguments, ok := request.Params.Arguments.(map[string]any)
	if !ok {
		return mcp.NewToolResultText("参数解析失败"), nil
	}
	viewer, _ := arguments["_viewer_id"].(string)
	if viewer == "" {
		return mcp.NewToolResultText("缺少用户身份，无法查询帖子"), nil
	}
	image, _ := arguments["_image_object_key"].(string)
	if image == "" {
		return mcp.NewToolResultText("请指定要搜索的图片序号，或上传一张图片"), nil
	}
	posts, err := t.searchPosts(ctx, viewer, image)
	if err != nil {
		zlog.Error(ctx, "按聊天图片搜索帖子失败: "+err.Error())
		return mcp.NewToolResultText("图片搜索失败，请确认图片为JPEG或PNG，或稍后重试"), nil
	}
	if len(posts) == 0 {
		return mcp.NewToolResultText("未找到相关帖子"), nil
	}
	var summary strings.Builder
	summary.WriteString("按图片找到以下公开帖子，按配图相关度排序：\n")
	for i, post := range posts {
		fmt.Fprintf(&summary, "%d. %s\n", i+1, post.Title)
	}
	return mcp.NewToolResultStructured(posts, summary.String()), nil
}

// searchPosts 读取已校验的聊天图片并组装命中帖子的工具卡片。
func (t *DiscoverImageSearchTool) searchPosts(ctx context.Context, viewer, objectKey string) ([]DiscoverPostItem, error) {
	if !oss.IsCategoryObjectKey(objectKey, oss.MessageImage) {
		return nil, fmt.Errorf("当前消息没有可用于搜索的图片")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	source, err := oss.OpenResource(ctx, objectKey, "")
	if err != nil {
		return nil, err
	}
	defer source.Body.Close()
	matches, err := imgsearch.SearchPosts(ctx, viewer, source.Body, t.discoverDAO, t.blockDAO)
	if err != nil || len(matches) == 0 {
		return nil, err
	}
	authorIDs := make([]string, 0, len(matches))
	for _, match := range matches {
		authorIDs = append(authorIDs, match.Post.UserId)
	}
	authors, err := t.userInfoDAO.FindUsersByUuids(ctx, authorIDs)
	if err != nil {
		return nil, err
	}
	authorIndex := make(map[string]int, len(authors))
	for i, author := range authors {
		authorIndex[author.Uuid] = i
	}
	items := make([]DiscoverPostItem, 0, len(matches))
	for _, match := range matches {
		post := match.Post
		item := DiscoverPostItem{
			ID: post.Uuid, Src: match.Media.Url, MediaType: post.MediaType, MatchedMediaId: match.Media.Id,
			Title: post.Title, LikeCount: post.LikeCount, CommentCount: post.CommentCount, CanPlay: true,
		}
		if index, ok := authorIndex[post.UserId]; ok {
			item.Avatar, item.Nickname = authors[index].Avatar, authors[index].Nickname
		}
		if len(post.Tags) > 0 {
			if err := json.Unmarshal(post.Tags, &item.Tags); err != nil {
				zlog.Warn(ctx, "解析图片搜索帖子标签失败，postUuid="+post.Uuid+": "+err.Error())
			}
		}
		items = append(items, item)
	}
	return items, nil
}
