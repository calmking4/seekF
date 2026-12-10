package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	userdao "seekF-backend/internal/dao/user_dao"
	"seekF-backend/internal/models"
	"seekF-backend/internal/pkg/db"
	"seekF-backend/internal/pkg/zlog"

	"github.com/mark3labs/mcp-go/mcp"
)

// DiscoverPostItem 帖子结构化数据（供前端渲染）
type DiscoverPostItem struct {
	IsUnavailable    bool     `json:"is_unavailable,omitempty"`
	IsBlockedBy      bool     `json:"is_blocked_by"`
	SupportOnly      int8     `json:"support_only"`
	CanPlay          bool     `json:"can_play"`
	SupportExpiresAt string   `json:"support_expires_at"`
	ID               string   `json:"id"`
	Src              string   `json:"src"`
	MediaType        int8     `json:"media_type"`
	CoverUrl         string   `json:"cover_url"`
	Title            string   `json:"title"`
	Avatar           string   `json:"avatar"`
	Nickname         string   `json:"nickname"`
	Content          string   `json:"content"`
	Tags             []string `json:"tags"`
	LikeCount        int      `json:"like_count"`
	CommentCount     int      `json:"comment_count"`
	MatchedMediaId   int64    `json:"matched_media_id,omitempty"`
}

// DiscoverTextSearchToolName 是按文字搜索平台帖子的工具名称。
const DiscoverTextSearchToolName = "search_discover_posts_by_text"

// DiscoverTextSearchTool 按文字搜索公开帖子。
type DiscoverTextSearchTool struct {
	discoverDAO userdao.DiscoverDAO
	userInfoDAO userdao.UserInfoDAO
}

// NewDiscoverTextSearchTool 创建文字搜帖工具。
func NewDiscoverTextSearchTool() *DiscoverTextSearchTool {
	return &DiscoverTextSearchTool{
		discoverDAO: userdao.NewDiscoverDAO(db.GormDB),
		userInfoDAO: userdao.NewUserInfoDAO(db.GormDB),
	}
}

// GetDiscoverTextSearchTool 获取文字搜帖工具定义。
func (t *DiscoverTextSearchTool) GetDiscoverTextSearchTool() mcp.Tool {
	return mcp.NewTool(
		DiscoverTextSearchToolName,
		mcp.WithDescription("查询平台发现页的帖子。当用户询问有什么新鲜帖子、推荐帖子、社区动态、特定话题/标签的帖子时使用此工具。搜索会同时匹配帖子标题、正文内容和标签。"),
		mcp.WithString("keyword",
			mcp.Description("搜索关键词，会匹配帖子标题、正文和标签。如：'旅行'、'美食'、'编程'。留空则返回最新帖子。"),
		),
		mcp.WithString("limit",
			mcp.Description("返回帖子数量，默认5，最大10。"),
		),
	)
}

// HandleDiscoverTextSearchRequest 查询匹配文字的帖子并返回摘要和结构化卡片。
func (t *DiscoverTextSearchTool) HandleDiscoverTextSearchRequest(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	arguments, ok := request.Params.Arguments.(map[string]any)
	if !ok {
		return mcp.NewToolResultText("参数解析失败"), nil
	}
	viewer, _ := arguments["_viewer_id"].(string)
	if viewer == "" {
		return mcp.NewToolResultText("缺少用户身份，无法查询帖子"), nil
	}

	// 解析 keyword 参数
	keyword := ""
	if kw, ok := arguments["keyword"].(string); ok {
		keyword = strings.TrimSpace(kw)
	}

	// 解析 limit 参数，默认5，最大10
	limit := 5
	if lv, ok := arguments["limit"]; ok {
		switch v := lv.(type) {
		case float64:
			limit = int(v)
		case string:
			fmt.Sscanf(v, "%d", &limit)
		}
		if limit < 1 {
			limit = 1
		}
		if limit > 10 {
			limit = 10
		}
	}

	posts, _, err := t.discoverDAO.SearchPostsPage(ctx, keyword, 1, limit, viewer)
	if err != nil {
		zlog.Error(ctx, "搜索帖子失败: "+err.Error())
		return mcp.NewToolResultText("查询帖子失败，请稍后重试"), nil
	}

	if len(posts) == 0 {
		return mcp.NewToolResultText("未找到相关帖子"), nil
	}

	// 批量拉取媒体与用户，避免对每个帖子单独查库（N+1）
	postIDs := make([]int64, len(posts))
	userUUIDs := make([]string, 0, len(posts))
	seenUser := make(map[string]struct{}, len(posts))
	for i, post := range posts {
		postIDs[i] = post.Id
		if post.UserId == "" {
			continue
		}
		if _, ok := seenUser[post.UserId]; ok {
			continue
		}
		seenUser[post.UserId] = struct{}{}
		userUUIDs = append(userUUIDs, post.UserId)
	}

	blockedBy, err := userdao.NewBlockDAO(db.GormDB.WithContext(ctx)).BlockedByAuthors(ctx, viewer, userUUIDs)
	if err != nil {
		return mcp.NewToolResultText("查询帖子访问权限失败"), nil
	}

	firstMediaURLByPostID := make(map[int64]string, len(posts))
	mediaRows, mErr := t.discoverDAO.FindMediaByPostIds(ctx, postIDs)
	if mErr != nil {
		zlog.Error(ctx, "批量加载帖子媒体失败: "+mErr.Error())
	} else {
		for _, row := range mediaRows {
			if _, exists := firstMediaURLByPostID[row.PostId]; !exists {
				firstMediaURLByPostID[row.PostId] = row.Url
			}
		}
	}

	userByUUID := make(map[string]*models.UserInfo, len(userUUIDs))
	if len(userUUIDs) > 0 {
		users, uErr := t.userInfoDAO.FindUsersByUuids(ctx, userUUIDs)
		if uErr != nil {
			zlog.Error(ctx, "批量加载用户信息失败: "+uErr.Error())
		} else {
			for i := range users {
				u := &users[i]
				userByUUID[u.Uuid] = u
			}
		}
	}

	// 构建文本摘要（给 AI 模型）和结构化数据（给前端）
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("找到 %d 个相关帖子：\n\n", len(posts)))

	postItems := make([]DiscoverPostItem, 0, len(posts))
	for i, post := range posts {
		// 获取首图 URL
		src := firstMediaURLByPostID[post.Id]
		// 不向模型或结构化结果提供助力作品媒体地址。
		if post.SupportOnly == 1 {
			src = ""
		}
		if blockedBy[post.UserId] {
			src = ""
			post = models.DiscoverPost{Uuid: post.Uuid, UserId: post.UserId, Title: "已被拉黑"}
		}

		// 获取用户信息
		var avatar, nickname string
		if u := userByUUID[post.UserId]; u != nil {
			avatar = u.Avatar
			nickname = u.Nickname
		}

		// 解析标签
		var tags []string
		if len(post.Tags) > 0 {
			if jerr := json.Unmarshal(post.Tags, &tags); jerr != nil {
				zlog.Error(ctx, "反序列化帖子标签失败: "+jerr.Error())
			}
		}

		// 截断正文摘要
		contentSnippet := post.Content
		if post.SupportOnly == 1 {
			contentSnippet = ""
		}
		if len(contentSnippet) > 100 {
			contentSnippet = contentSnippet[:100] + "..."
		}

		// 文本摘要
		tagStr := ""
		if len(tags) > 0 {
			tagStr = "，标签：" + strings.Join(tags, "、")
		}
		sb.WriteString(fmt.Sprintf("%d. %s\n   %s%s\n   点赞：%d，评论：%d\n\n",
			i+1, post.Title, contentSnippet, tagStr, post.LikeCount, post.CommentCount))

		// 结构化数据
		postItems = append(postItems, DiscoverPostItem{
			IsBlockedBy:  blockedBy[post.UserId],
			SupportOnly:  post.SupportOnly,
			ID:           post.Uuid,
			Src:          src,
			MediaType:    post.MediaType,
			CoverUrl:     post.CoverUrl,
			Title:        post.Title,
			Avatar:       avatar,
			Nickname:     nickname,
			Content:      contentSnippet,
			Tags:         tags,
			LikeCount:    post.LikeCount,
			CommentCount: post.CommentCount,
		})
	}

	// 返回 TextContent（AI 摘要）+ StructuredContent（前端结构化数据）
	return mcp.NewToolResultStructured(postItems, sb.String()), nil
}
