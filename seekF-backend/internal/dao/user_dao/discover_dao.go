package userdao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	userresp "seekF-backend/internal/dto/user/user_resp"
	"seekF-backend/internal/models"
	"seekF-backend/internal/pkg/constants"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DiscoverMediaInfo 媒体展示查询结果，附带资源尺寸及媒体和封面的模糊预览编码。
type DiscoverMediaInfo struct {
	models.DiscoverMedia
	Width         int // 媒体宽度，单位像素
	Height        int // 媒体高度，单位像素
	BlurHash      string
	CoverBlurHash string
}

// DiscoverDAO 发现页帖子、媒体和互动数据访问接口。
type DiscoverDAO interface {
	// 幂等保存创作者事件并返回原记录，用于校验请求目标。
	SaveCreatorAnalyticsEvent(ctx context.Context, event *models.CreatorAnalyticsEvent) (*models.CreatorAnalyticsEvent, error)
	// 查询创作者事件采集的启用时间。
	CreatorAnalyticsTrackingStart(ctx context.Context) (time.Time, error)
	// 汇总本人作品在指定期间的核心指标。
	GetCreatorAnalyticsMetrics(ctx context.Context, creator, environment string, start, end time.Time) (userresp.CreatorAnalyticsMetrics, error)
	// 汇总本人作品在指定期间的每日点击量。
	ListCreatorClickTrend(ctx context.Context, creator string, start, end time.Time) ([]CreatorDailyCount, error)
	// 汇总本人在指定期间的每日净收益，金额单位元。
	ListCreatorRevenueTrend(ctx context.Context, creator, environment string, start, end time.Time) ([]CreatorDailyRevenue, error)
	// 锁定收藏目标，包含已软删除帖子，供取消收藏维护计数。
	FindCollectionPostForUpdate(ctx context.Context, uuid string) (*models.DiscoverPost, error)
	// 锁定收藏夹，串行处理重复取消并校验归属。
	FindFolderForUpdate(ctx context.Context, uuid string) (*models.DiscoverCollectionFolder, error)
	// 取消收藏时减少帖子计数，包含软删除记录并保证非负。
	DecrementCollectionTargetCount(ctx context.Context, postId int64) error
	// 按收藏记录分页保留失效帖子，供服务层输出占位卡片。
	ListCollectionEntries(ctx context.Context, folderId int64, viewerId string, page, pageSize int, offsetOverride ...int) ([]CollectionPostRow, error)
	// 统计收藏记录数量，包含需要展示失效占位的帖子。
	CountCollectionEntries(ctx context.Context, folderId int64) (int64, error)
	// 批量读取候选作品的当前公开状态，不能使用ES中的旧正文。
	FindPublicPostsByUuids(ctx context.Context, uuids []string, viewerId string) ([]models.DiscoverPost, error)
	// 返回作者各状态作品数量，不受当前选中状态限制。
	CountOwnWorksByStatus(ctx context.Context, userId, keyword string, visibility *int8) (map[int8]int64, error)
	// 按作者、状态及标题筛选作品并返回真实总数。
	ListOwnWorks(ctx context.Context, userId, keyword string, status, visibility *int8, page, pageSize int) ([]models.DiscoverPost, int64, error)
	// 更新作品内容与编辑版本。
	SavePost(ctx context.Context, post *models.DiscoverPost) error
	// 软删除指定作品。
	DeletePost(ctx context.Context, post *models.DiscoverPost) error
	// 清理编辑前的媒体记录。
	DeletePostMedia(ctx context.Context, postId int64) error
	// 依赖用户请求唯一键占用发布记录，返回是否创建成功。
	ClaimPublishPost(ctx context.Context, post *models.DiscoverPost) (bool, error)
	// 包含软删除记录地锁定发布请求对应帖子。
	FindPostByPublishKeyForUpdate(ctx context.Context, userId, requestKey string) (*models.DiscoverPost, error)
	// ========== 帖子 ==========
	// 保存帖子。
	CreatePost(ctx context.Context, post *models.DiscoverPost) error
	// 按 UUID 查询帖子，不存在时返回空。
	FindPostByUuid(ctx context.Context, uuid string) (*models.DiscoverPost, error)
	// 查询并锁定帖子，须使用事务连接调用。
	FindPostByUuidForUpdate(ctx context.Context, uuid string) (*models.DiscoverPost, error)
	// 按主键查询帖子，不存在时返回空。
	FindPostById(ctx context.Context, id int64) (*models.DiscoverPost, error)
	// 查询当前可见的时间流，关注子查询避免重复关系产生重复帖子。
	ListFeed(ctx context.Context, userId string, following bool, mediaType *int8, before time.Time, beforeId int64, limit int) ([]models.DiscoverPost, error)
	// 判断当前用户是否关注过博主。
	HasFollowing(ctx context.Context, userId string) (bool, error)
	// 增加帖子的评论数。
	IncrementCommentCount(ctx context.Context, postId int64) error
	// 增加帖子的浏览数。
	IncrementViewCount(ctx context.Context, postId int64) error
	// 分页查询指定用户的正常帖子。
	ListPostsByUserId(ctx context.Context, userId, viewerId string, page, pageSize int) ([]models.DiscoverPost, error)
	// 统计指定用户的正常帖子数量。
	CountPostsByUserId(ctx context.Context, userId, viewerId string) (int64, error)
	// 统计指定用户正常帖子的总获赞数。
	GetUserTotalLikes(ctx context.Context, userId, viewerId string) (int, error)

	// ========== 搜索 ==========
	// 按标题、正文、标签和作者当前昵称搜索，返回真实分页与总数。
	SearchPostsPage(ctx context.Context, keyword string, page, pageSize int, viewerId string) ([]models.DiscoverPost, int64, error)
	// 按作者当前昵称召回公开帖子，超出候选上限时由服务层回退数据库完整分页。
	SearchAuthorPostIDs(ctx context.Context, keyword, viewerId string) ([]string, error)

	// ========== 媒体 ==========
	// 保存帖子媒体信息。
	CreateMedia(ctx context.Context, media *models.DiscoverMedia) error
	// 按展示顺序查询帖子的媒体。
	FindMediaByPostId(ctx context.Context, postId int64) ([]DiscoverMediaInfo, error)
	// 批量查询帖子媒体并按帖子及展示顺序排序。
	FindMediaByPostIds(ctx context.Context, postIds []int64) ([]DiscoverMediaInfo, error)

	// ========== 点赞 ==========
	// 统计指定目标的去重点赞用户数。
	CountLikesByTargetUuid(ctx context.Context, targetUuid string) (int, error)
	// 更新帖子的实际点赞数。
	UpdatePostLikeCount(ctx context.Context, postId int64, count int) error
	// 更新评论的实际点赞数。
	UpdateCommentLikeCount(ctx context.Context, commentId int64, count int) error
	// 保存点赞记录。
	CreateLike(ctx context.Context, like *models.DiscoverLike) error
	// 删除用户对指定目标的点赞记录。
	DeleteLike(ctx context.Context, userId, targetUuid string) error
	// 查询用户对指定目标的点赞记录。
	FindLike(ctx context.Context, userId, targetUuid string) (*models.DiscoverLike, error)
	// 批量查询用户对多个目标的点赞状态
	FindLikesByUserIdAndTargetUuids(ctx context.Context, userId string, targetUuids []string) ([]models.DiscoverLike, error)
	// 分页查询用户点赞的正常帖子。
	ListLikedPosts(ctx context.Context, userId string, page, pageSize int) ([]models.DiscoverPost, error)
	// 统计用户点赞的正常帖子数量。
	CountLikedPosts(ctx context.Context, userId string) (int64, error)
	// 增加帖子的点赞数。
	IncrementLikeCount(ctx context.Context, postId int64) error
	// 减少帖子的点赞数。
	DecrementLikeCount(ctx context.Context, postId int64) error

	// ========== 评论 ==========
	// 保存评论。
	CreateComment(ctx context.Context, comment *models.DiscoverComment) error
	// 按主键查询评论，不存在时返回空。
	FindCommentById(ctx context.Context, commentId int64) (*models.DiscoverComment, error)
	// 按 UUID 查询评论，不存在时返回空。
	FindCommentByUuid(ctx context.Context, uuid string) (*models.DiscoverComment, error)
	// 检查包含软删除记录的评论是否存在。
	HasCommentIncludingDeleted(ctx context.Context, uuid string) (bool, error)
	// 查询并锁定评论，须使用事务连接调用。
	FindCommentByUuidForUpdate(ctx context.Context, uuid string) (*models.DiscoverComment, error)
	// 按时间及 ID 稳定分页读取全部评论。
	FindCommentsByPostId(ctx context.Context, postId int64, page, pageSize int) ([]models.DiscoverComment, error)
	// 按稳定顺序分页读取顶级评论或同一父评论的回复。
	FindCommentThread(ctx context.Context, postId int64, parentUuid string, page, pageSize int) ([]models.DiscoverComment, bool, error)
	// 批量统计顶级评论的回复数量。
	CountReplies(ctx context.Context, parentUuids []string) (map[string]int64, error)
	// 增加评论的点赞数。
	IncrementCommentLikeCount(ctx context.Context, commentId int64) error
	// 减少评论的点赞数。
	DecrementCommentLikeCount(ctx context.Context, commentId int64) error

	// ========== 收藏夹 ==========
	// 创建收藏夹。
	CreateFolder(ctx context.Context, folder *models.DiscoverCollectionFolder) error
	// 更新收藏夹名称、描述和公开状态。
	UpdateFolder(ctx context.Context, uuid string, name, description string, isPublic int8) error
	// 删除指定收藏夹。
	DeleteFolder(ctx context.Context, uuid string) error
	// 按 UUID 查询收藏夹，不存在时返回空。
	FindFolderByUuid(ctx context.Context, uuid string) (*models.DiscoverCollectionFolder, error)
	// 查询用户的收藏夹列表。
	ListFoldersByUserId(ctx context.Context, userId string) ([]models.DiscoverCollectionFolder, error)
	// 查询用户的默认收藏夹。
	FindDefaultFolder(ctx context.Context, userId string) (*models.DiscoverCollectionFolder, error)

	// ========== 收藏记录 ==========
	// 保存收藏记录。
	CreateCollection(ctx context.Context, col *models.DiscoverCollection) error
	// 删除用户在指定收藏夹中的目标收藏记录。
	DeleteCollection(ctx context.Context, userId string, folderId int64, targetUuid string) error
	// 查询用户在指定收藏夹中的目标收藏记录。
	FindCollectionInFolder(ctx context.Context, userId string, folderId int64, targetUuid string) (*models.DiscoverCollection, error)
	// 查询用户对指定目标的收藏记录。
	FindCollectionByUserAndTarget(ctx context.Context, userId, targetUuid string) (*models.DiscoverCollection, error)
	// 批量查询用户对多个目标的收藏状态
	FindCollectionsByUserIdAndTargetUuids(ctx context.Context, userId string, targetUuids []string) ([]models.DiscoverCollection, error)
	// 增加收藏夹的帖子数。
	IncrementFolderPostCount(ctx context.Context, folderId int64) error
	// 减少收藏夹的帖子数。
	DecrementFolderPostCount(ctx context.Context, folderId int64) error
	// 增加帖子的收藏数。
	IncrementCollectCount(ctx context.Context, postId int64) error
	// 减少帖子的收藏数。
	DecrementCollectCount(ctx context.Context, postId int64) error
	// 分页查询收藏夹中的正常帖子。
	ListCollectedPostsByFolder(ctx context.Context, folderId int64, viewerId string, page, pageSize int) ([]models.DiscoverPost, error)
	// 统计收藏夹中的正常帖子数量。
	CountCollectedPostsByFolder(ctx context.Context, folderId int64, viewerId string) (int64, error)
}

// DiscoverDAOImpl 发现页数据访问实现。
type DiscoverDAOImpl struct {
	db *gorm.DB
}

// NewDiscoverDAO 创建发现页数据访问实例。
func NewDiscoverDAO(database *gorm.DB) DiscoverDAO {
	return &DiscoverDAOImpl{db: database}
}

// ========== 帖子 ==========

// CreatePost 保存帖子。
func (d *DiscoverDAOImpl) CreatePost(ctx context.Context, post *models.DiscoverPost) error {
	return d.db.WithContext(ctx).Create(post).Error
}

// FindPostByUuid 按 UUID 查询帖子，不存在时返回空。
func (d *DiscoverDAOImpl) FindPostByUuid(ctx context.Context, uuid string) (*models.DiscoverPost, error) {
	var post models.DiscoverPost
	result := d.db.WithContext(ctx).Where("uuid = ?", uuid).First(&post)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &post, result.Error
}

// FindPostByUuidForUpdate 查询并锁定帖子，须使用事务连接调用。
func (d *DiscoverDAOImpl) FindPostByUuidForUpdate(ctx context.Context, uuid string) (*models.DiscoverPost, error) {
	var post models.DiscoverPost
	result := d.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("uuid = ?", uuid).First(&post)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &post, result.Error
}

// FindPostById 按主键查询帖子，不存在时返回空。
func (d *DiscoverDAOImpl) FindPostById(ctx context.Context, id int64) (*models.DiscoverPost, error) {
	var post models.DiscoverPost
	result := d.db.WithContext(ctx).First(&post, id)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &post, result.Error
}

// ListFeed 使用时间和主键作为边界读取公开已发布帖子，额外取一条判断是否还有内容。
func (d *DiscoverDAOImpl) ListFeed(ctx context.Context, userId string, following bool, mediaType *int8, before time.Time, beforeId int64, limit int) ([]models.DiscoverPost, error) {
	posts := make([]models.DiscoverPost, 0)
	query := WithoutHiddenAuthors(d.db.WithContext(ctx), userId, "discover_post").Where("status = 0 AND visibility = 0")
	if following {
		query = query.Where("EXISTS (SELECT 1 FROM user_follow f WHERE f.user_id=? AND f.follow_user_id=discover_post.user_id)", userId)
	}
	if mediaType != nil {
		query = query.Where("media_type = ?", *mediaType)
	}
	if !before.IsZero() {
		query = query.Where("created_at < ? OR (created_at = ? AND id < ?)", before, before, beforeId)
	}
	err := query.Order("created_at DESC, id DESC").Limit(limit).Find(&posts).Error
	return posts, err
}

// HasFollowing 只读取一条关注关系，区分尚未关注与关注作者暂无公开作品。
func (d *DiscoverDAOImpl) HasFollowing(ctx context.Context, userId string) (bool, error) {
	var follows []models.UserFollow
	err := d.db.WithContext(ctx).Select("id").Where("user_id = ?", userId).Limit(1).Find(&follows).Error
	return len(follows) > 0, err
}

// IncrementCommentCount 增加帖子的评论数。
func (d *DiscoverDAOImpl) IncrementCommentCount(ctx context.Context, postId int64) error {
	return d.db.WithContext(ctx).Model(&models.DiscoverPost{}).Where("id = ?", postId).UpdateColumn("comment_count", gorm.Expr("comment_count + 1")).Error
}

// IncrementViewCount 增加帖子的浏览数。
func (d *DiscoverDAOImpl) IncrementViewCount(ctx context.Context, postId int64) error {
	return d.db.WithContext(ctx).Model(&models.DiscoverPost{}).Where("id = ?", postId).UpdateColumn("view_count", gorm.Expr("view_count + 1")).Error
}

// ListPostsByUserId 分页查询指定用户的正常帖子。
func (d *DiscoverDAOImpl) ListPostsByUserId(ctx context.Context, userId, viewerId string, page, pageSize int) ([]models.DiscoverPost, error) {
	var posts []models.DiscoverPost
	offset := (page - 1) * pageSize
	result := WithoutHiddenAuthors(d.db.WithContext(ctx), viewerId, "discover_post").Where("user_id = ? AND status = ? AND (visibility = 0 OR user_id = ?)", userId, 0, viewerId).Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&posts)
	return posts, result.Error
}

// CountPostsByUserId 统计指定用户的正常帖子数量。
func (d *DiscoverDAOImpl) CountPostsByUserId(ctx context.Context, userId, viewerId string) (int64, error) {
	var count int64
	result := WithoutHiddenAuthors(d.db.WithContext(ctx), viewerId, "discover_post").Model(&models.DiscoverPost{}).Where("user_id = ? AND status = ? AND (visibility = 0 OR user_id = ?)", userId, 0, viewerId).Count(&count)
	return count, result.Error
}

// GetUserTotalLikes 统计指定用户正常帖子的总获赞数。
func (d *DiscoverDAOImpl) GetUserTotalLikes(ctx context.Context, userId, viewerId string) (int, error) {
	var total int
	result := WithoutHiddenAuthors(d.db.WithContext(ctx), viewerId, "discover_post").Model(&models.DiscoverPost{}).Where("user_id = ? AND status = ? AND (visibility = 0 OR user_id = ?)", userId, 0, viewerId).Select("COALESCE(SUM(like_count), 0)").Scan(&total)
	return total, result.Error
}

// ========== 搜索 ==========

// discoverSearchAuthors 按作者当前昵称进行字面包含匹配，排除已删除作者。
func (d *DiscoverDAOImpl) discoverSearchAuthors(ctx context.Context, keyword string) *gorm.DB {
	pattern := "%" + strings.NewReplacer("=", "==", "%", "=%", "_", "=_").Replace(strings.TrimSpace(keyword)) + "%"
	return d.db.WithContext(ctx).Model(&models.UserInfo{}).Select("uuid").Where("nickname LIKE ? ESCAPE '='", pattern)
}

// SearchAuthorPostIDs 读取实时昵称匹配的公开帖子，沿用当前用户主动拉黑过滤。
func (d *DiscoverDAOImpl) SearchAuthorPostIDs(ctx context.Context, keyword, viewerId string) ([]string, error) {
	ids := make([]string, 0)
	if strings.TrimSpace(keyword) == "" {
		return ids, nil
	}
	query := d.db.WithContext(ctx).Model(&models.DiscoverPost{}).Where("status = 0 AND visibility = 0")
	query = WithoutHiddenAuthors(query, viewerId, "discover_post")
	err := query.Where("user_id IN (?)", d.discoverSearchAuthors(ctx, keyword)).
		Order("created_at DESC, id DESC").Limit(constants.DiscoverSearchCandidateLimit+1).Pluck("uuid", &ids).Error
	if err != nil {
		return nil, fmt.Errorf("按作者昵称搜索帖子失败：%w", err)
	}
	return ids, nil
}

// SearchPostsPage 按内容或作者当前昵称分页搜索，权限条件作用于全部匹配分支。
func (d *DiscoverDAOImpl) SearchPostsPage(ctx context.Context, keyword string, page, pageSize int, viewerId string) ([]models.DiscoverPost, int64, error) {
	query := d.db.WithContext(ctx).Model(&models.DiscoverPost{}).Where("status = 0 AND visibility = 0")
	query = WithoutHiddenAuthors(query, viewerId, "discover_post")
	keyword = strings.TrimSpace(keyword)
	if keyword != "" {
		tag, err := json.Marshal(keyword)
		if err != nil {
			return nil, 0, fmt.Errorf("处理搜索关键词失败: %w", err)
		}
		query = query.Where("title LIKE ? OR content LIKE ? OR JSON_CONTAINS(tags, ?) OR user_id IN (?)", "%"+keyword+"%", "%"+keyword+"%", string(tag), d.discoverSearchAuthors(ctx, keyword))
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计搜索结果失败: %w", err)
	}
	posts := make([]models.DiscoverPost, 0)
	if err := query.Order("created_at DESC, id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&posts).Error; err != nil {
		return nil, 0, fmt.Errorf("查询搜索结果失败: %w", err)
	}
	return posts, total, nil
}

// ========== 媒体 ==========

// CreateMedia 保存帖子媒体信息。
func (d *DiscoverDAOImpl) CreateMedia(ctx context.Context, media *models.DiscoverMedia) error {
	return d.db.WithContext(ctx).Create(media).Error
}

// FindMediaByPostId 按展示顺序查询帖子的媒体。
func (d *DiscoverDAOImpl) FindMediaByPostId(ctx context.Context, postId int64) ([]DiscoverMediaInfo, error) {
	var mediaList []DiscoverMediaInfo
	result := d.mediaWithAssets(ctx).Where("discover_media.post_id = ?", postId).Order("discover_media.sort_order ASC").Find(&mediaList)
	return mediaList, result.Error
}

// FindMediaByPostIds 批量查询帖子媒体并按帖子及展示顺序排序。
func (d *DiscoverDAOImpl) FindMediaByPostIds(ctx context.Context, postIds []int64) ([]DiscoverMediaInfo, error) {
	if len(postIds) == 0 {
		return nil, nil
	}
	var mediaList []DiscoverMediaInfo
	result := d.mediaWithAssets(ctx).Where("discover_media.post_id IN ?", postIds).Order("discover_media.post_id ASC, discover_media.sort_order ASC").Find(&mediaList)
	return mediaList, result.Error
}

// ========== 点赞 ==========

// CountLikesByTargetUuid 统计指定目标的去重点赞用户数。
func (d *DiscoverDAOImpl) CountLikesByTargetUuid(ctx context.Context, targetUuid string) (int, error) {
	var total int64
	err := d.db.WithContext(ctx).Model(&models.DiscoverLike{}).Where("target_uuid = ?", targetUuid).Distinct("user_id").Count(&total).Error
	return int(total), err
}

// UpdatePostLikeCount 更新帖子的实际点赞数。
func (d *DiscoverDAOImpl) UpdatePostLikeCount(ctx context.Context, postId int64, count int) error {
	return d.db.WithContext(ctx).Model(&models.DiscoverPost{}).Where("id = ?", postId).UpdateColumn("like_count", count).Error
}

// UpdateCommentLikeCount 更新评论的实际点赞数。
func (d *DiscoverDAOImpl) UpdateCommentLikeCount(ctx context.Context, commentId int64, count int) error {
	return d.db.WithContext(ctx).Model(&models.DiscoverComment{}).Where("id = ?", commentId).UpdateColumn("like_count", count).Error
}

// CreateLike 保存点赞记录。
func (d *DiscoverDAOImpl) CreateLike(ctx context.Context, like *models.DiscoverLike) error {
	return d.db.WithContext(ctx).Create(like).Error
}

// DeleteLike 删除用户对指定目标的点赞记录。
func (d *DiscoverDAOImpl) DeleteLike(ctx context.Context, userId, targetUuid string) error {
	return d.db.WithContext(ctx).Where("user_id = ? AND target_uuid = ?", userId, targetUuid).Delete(&models.DiscoverLike{}).Error
}

// FindLike 查询用户对指定目标的点赞记录。
func (d *DiscoverDAOImpl) FindLike(ctx context.Context, userId, targetUuid string) (*models.DiscoverLike, error) {
	var like models.DiscoverLike
	result := d.db.WithContext(ctx).Where("user_id = ? AND target_uuid = ?", userId, targetUuid).Find(&like)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, nil
	}
	return &like, nil
}

// FindLikesByUserIdAndTargetUuids 批量查询用户对多个目标的点赞状态
func (d *DiscoverDAOImpl) FindLikesByUserIdAndTargetUuids(ctx context.Context, userId string, targetUuids []string) ([]models.DiscoverLike, error) {
	if len(targetUuids) == 0 {
		return nil, nil
	}
	var likes []models.DiscoverLike
	result := d.db.WithContext(ctx).Where("user_id = ? AND target_uuid IN ?", userId, targetUuids).Find(&likes)
	return likes, result.Error
}

// ListLikedPosts 分页查询用户点赞的正常帖子。
func (d *DiscoverDAOImpl) ListLikedPosts(ctx context.Context, userId string, page, pageSize int) ([]models.DiscoverPost, error) {
	var posts []models.DiscoverPost
	offset := (page - 1) * pageSize
	// 子查询：获取用户点赞的帖子 UUID
	likedUuids := d.db.WithContext(ctx).Model(&models.DiscoverLike{}).
		Where("user_id = ?", userId).
		Select("target_uuid")
	// 查询帖子
	result := WithoutHiddenAuthors(d.db.WithContext(ctx), userId, "discover_post").Where("status = ? AND (visibility = 0 OR user_id = ?) AND uuid IN (?)", 0, userId, likedUuids).
		Order("created_at DESC").
		Offset(offset).Limit(pageSize).
		Find(&posts)
	return posts, result.Error
}

// CountLikedPosts 统计用户点赞的正常帖子数量。
func (d *DiscoverDAOImpl) CountLikedPosts(ctx context.Context, userId string) (int64, error) {
	var count int64
	// 子查询：获取用户点赞的帖子 UUID
	likedUuids := d.db.WithContext(ctx).Model(&models.DiscoverLike{}).
		Where("user_id = ?", userId).
		Select("target_uuid")
	result := WithoutHiddenAuthors(d.db.WithContext(ctx), userId, "discover_post").Model(&models.DiscoverPost{}).
		Where("status = ? AND (visibility = 0 OR user_id = ?) AND uuid IN (?)", 0, userId, likedUuids).
		Count(&count)
	return count, result.Error
}

// IncrementLikeCount 增加帖子的点赞数。
func (d *DiscoverDAOImpl) IncrementLikeCount(ctx context.Context, postId int64) error {
	return d.db.WithContext(ctx).Model(&models.DiscoverPost{}).Where("id = ?", postId).UpdateColumn("like_count", gorm.Expr("like_count + 1")).Error
}

// DecrementLikeCount 减少帖子的点赞数。
func (d *DiscoverDAOImpl) DecrementLikeCount(ctx context.Context, postId int64) error {
	return d.db.WithContext(ctx).Model(&models.DiscoverPost{}).Where("id = ?", postId).UpdateColumn("like_count", gorm.Expr("like_count - 1")).Error
}

// ========== 评论 ==========

// CreateComment 保存评论。
func (d *DiscoverDAOImpl) CreateComment(ctx context.Context, comment *models.DiscoverComment) error {
	return d.db.WithContext(ctx).Create(comment).Error
}

// FindCommentById 按主键查询评论，不存在时返回空。
func (d *DiscoverDAOImpl) FindCommentById(ctx context.Context, commentId int64) (*models.DiscoverComment, error) {
	var comment models.DiscoverComment
	result := d.db.WithContext(ctx).Where("id = ?", commentId).First(&comment)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &comment, result.Error
}

// FindCommentByUuid 按 UUID 查询评论，不存在时返回空。
func (d *DiscoverDAOImpl) FindCommentByUuid(ctx context.Context, uuid string) (*models.DiscoverComment, error) {
	var comment models.DiscoverComment
	result := d.db.WithContext(ctx).Where("uuid = ?", uuid).First(&comment)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &comment, result.Error
}

// FindCommentByUuidForUpdate 查询并锁定评论，须使用事务连接调用。
func (d *DiscoverDAOImpl) FindCommentByUuidForUpdate(ctx context.Context, uuid string) (*models.DiscoverComment, error) {
	var comment models.DiscoverComment
	result := d.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("uuid = ?", uuid).First(&comment)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &comment, result.Error
}

// FindCommentsByPostId 按时间及 ID 稳定分页读取全部评论。
func (d *DiscoverDAOImpl) FindCommentsByPostId(ctx context.Context, postId int64, page, pageSize int) ([]models.DiscoverComment, error) {
	var comments []models.DiscoverComment
	offset := (page - 1) * pageSize
	result := d.db.WithContext(ctx).Where("post_id = ?", postId).Order("created_at ASC, id ASC").Offset(offset).Limit(pageSize).Find(&comments)
	return comments, result.Error
}

// FindCommentThread 按稳定顺序分页读取顶级评论或同一父评论的回复。
func (d *DiscoverDAOImpl) FindCommentThread(ctx context.Context, postId int64, parentUuid string, page, pageSize int) ([]models.DiscoverComment, bool, error) {
	query := d.db.WithContext(ctx).Where("post_id = ?", postId)
	if parentUuid == "" {
		query = query.Where("parent_id = '' OR parent_id IS NULL")
	} else {
		query = query.Where("parent_id = ?", parentUuid)
	}
	comments := make([]models.DiscoverComment, 0)
	err := query.Order("created_at ASC, id ASC").Offset((page - 1) * pageSize).Limit(pageSize + 1).Find(&comments).Error
	if err != nil {
		return nil, false, fmt.Errorf("查询评论分页失败: %w", err)
	}
	hasMore := len(comments) > pageSize
	if hasMore {
		comments = comments[:pageSize]
	}
	return comments, hasMore, nil
}

// CountReplies 批量统计顶级评论的回复数量。
func (d *DiscoverDAOImpl) CountReplies(ctx context.Context, parentUuids []string) (map[string]int64, error) {
	counts := make(map[string]int64)
	if len(parentUuids) == 0 {
		return counts, nil
	}
	var rows []struct {
		ParentId string
		Total    int64
	}
	err := d.db.WithContext(ctx).Model(&models.DiscoverComment{}).Select("parent_id, COUNT(*) AS total").Where("parent_id IN ?", parentUuids).Group("parent_id").Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("统计回复数量失败: %w", err)
	}
	for _, row := range rows {
		counts[row.ParentId] = row.Total
	}
	return counts, nil
}

// IncrementCommentLikeCount 增加评论的点赞数。
func (d *DiscoverDAOImpl) IncrementCommentLikeCount(ctx context.Context, commentId int64) error {
	return d.db.WithContext(ctx).Model(&models.DiscoverComment{}).Where("id = ?", commentId).UpdateColumn("like_count", gorm.Expr("like_count + 1")).Error
}

// DecrementCommentLikeCount 减少评论的点赞数。
func (d *DiscoverDAOImpl) DecrementCommentLikeCount(ctx context.Context, commentId int64) error {
	return d.db.WithContext(ctx).Model(&models.DiscoverComment{}).Where("id = ?", commentId).UpdateColumn("like_count", gorm.Expr("like_count - 1")).Error
}

// ========== 收藏夹 ==========

// CreateFolder 创建收藏夹。
func (d *DiscoverDAOImpl) CreateFolder(ctx context.Context, folder *models.DiscoverCollectionFolder) error {
	return d.db.WithContext(ctx).Create(folder).Error
}

// UpdateFolder 更新收藏夹名称、描述和公开状态。
func (d *DiscoverDAOImpl) UpdateFolder(ctx context.Context, uuid string, name, description string, isPublic int8) error {
	return d.db.WithContext(ctx).Model(&models.DiscoverCollectionFolder{}).
		Where("uuid = ?", uuid).
		Updates(map[string]interface{}{
			"name":        name,
			"description": description,
			"is_public":   isPublic,
		}).Error
}

// DeleteFolder 删除指定收藏夹。
func (d *DiscoverDAOImpl) DeleteFolder(ctx context.Context, uuid string) error {
	return d.db.WithContext(ctx).Where("uuid = ?", uuid).Delete(&models.DiscoverCollectionFolder{}).Error
}

// FindFolderByUuid 按 UUID 查询收藏夹，不存在时返回空。
func (d *DiscoverDAOImpl) FindFolderByUuid(ctx context.Context, uuid string) (*models.DiscoverCollectionFolder, error) {
	var folder models.DiscoverCollectionFolder
	result := d.db.WithContext(ctx).Where("uuid = ?", uuid).First(&folder)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &folder, result.Error
}

// ListFoldersByUserId 查询用户的收藏夹列表。
func (d *DiscoverDAOImpl) ListFoldersByUserId(ctx context.Context, userId string) ([]models.DiscoverCollectionFolder, error) {
	var folders []models.DiscoverCollectionFolder
	result := d.db.WithContext(ctx).Where("user_id = ?", userId).Order("created_at DESC").Find(&folders)
	return folders, result.Error
}

// FindDefaultFolder 查询用户的默认收藏夹。
func (d *DiscoverDAOImpl) FindDefaultFolder(ctx context.Context, userId string) (*models.DiscoverCollectionFolder, error) {
	var folder models.DiscoverCollectionFolder
	result := d.db.WithContext(ctx).Where("user_id = ? AND name = ?", userId, "默认收藏夹").First(&folder)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &folder, result.Error
}

// ========== 收藏记录 ==========

// CreateCollection 保存收藏记录。
func (d *DiscoverDAOImpl) CreateCollection(ctx context.Context, col *models.DiscoverCollection) error {
	return d.db.WithContext(ctx).Create(col).Error
}

// DeleteCollection 删除用户在指定收藏夹中的目标收藏记录。
func (d *DiscoverDAOImpl) DeleteCollection(ctx context.Context, userId string, folderId int64, targetUuid string) error {
	return d.db.WithContext(ctx).Where("user_id = ? AND folder_id = ? AND target_uuid = ?", userId, folderId, targetUuid).
		Delete(&models.DiscoverCollection{}).Error
}

// FindCollectionInFolder 查询用户在指定收藏夹中的目标收藏记录。
func (d *DiscoverDAOImpl) FindCollectionInFolder(ctx context.Context, userId string, folderId int64, targetUuid string) (*models.DiscoverCollection, error) {
	var col models.DiscoverCollection
	result := d.db.WithContext(ctx).Where("user_id = ? AND folder_id = ? AND target_uuid = ?", userId, folderId, targetUuid).Find(&col)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, nil
	}
	return &col, result.Error
}

// FindCollectionByUserAndTarget 查询用户对指定目标的收藏记录。
func (d *DiscoverDAOImpl) FindCollectionByUserAndTarget(ctx context.Context, userId, targetUuid string) (*models.DiscoverCollection, error) {
	var col models.DiscoverCollection
	result := d.db.WithContext(ctx).Where("user_id = ? AND target_uuid = ?", userId, targetUuid).Find(&col)
	if result.RowsAffected == 0 {
		return nil, nil
	}
	return &col, result.Error
}

// FindCollectionsByUserIdAndTargetUuids 批量查询用户对多个目标的收藏状态
func (d *DiscoverDAOImpl) FindCollectionsByUserIdAndTargetUuids(ctx context.Context, userId string, targetUuids []string) ([]models.DiscoverCollection, error) {
	if len(targetUuids) == 0 {
		return nil, nil
	}
	var collections []models.DiscoverCollection
	result := d.db.WithContext(ctx).Where("user_id = ? AND target_uuid IN ?", userId, targetUuids).Find(&collections)
	return collections, result.Error
}

// IncrementFolderPostCount 增加收藏夹的帖子数。
func (d *DiscoverDAOImpl) IncrementFolderPostCount(ctx context.Context, folderId int64) error {
	return d.db.WithContext(ctx).Model(&models.DiscoverCollectionFolder{}).Where("id = ?", folderId).UpdateColumn("post_count", gorm.Expr("post_count + 1")).Error
}

// DecrementFolderPostCount 减少收藏夹的帖子数。
func (d *DiscoverDAOImpl) DecrementFolderPostCount(ctx context.Context, folderId int64) error {
	return d.db.WithContext(ctx).Model(&models.DiscoverCollectionFolder{}).Where("id = ?", folderId).UpdateColumn("post_count", gorm.Expr("GREATEST(post_count - 1, 0)")).Error
}

// IncrementCollectCount 增加帖子的收藏数。
func (d *DiscoverDAOImpl) IncrementCollectCount(ctx context.Context, postId int64) error {
	return d.db.WithContext(ctx).Model(&models.DiscoverPost{}).Where("id = ?", postId).UpdateColumn("collect_count", gorm.Expr("collect_count + 1")).Error
}

// DecrementCollectCount 减少帖子的收藏数。
func (d *DiscoverDAOImpl) DecrementCollectCount(ctx context.Context, postId int64) error {
	return d.db.WithContext(ctx).Model(&models.DiscoverPost{}).Where("id = ?", postId).UpdateColumn("collect_count", gorm.Expr("collect_count - 1")).Error
}

// ListCollectedPostsByFolder 分页查询收藏夹中的正常帖子。
func (d *DiscoverDAOImpl) ListCollectedPostsByFolder(ctx context.Context, folderId int64, viewerId string, page, pageSize int) ([]models.DiscoverPost, error) {
	var posts []models.DiscoverPost
	offset := (page - 1) * pageSize
	// 子查询：获取该收藏夹中的帖子 UUID
	collectedUuids := d.db.WithContext(ctx).Model(&models.DiscoverCollection{}).
		Where("folder_id = ?", folderId).
		Select("target_uuid")
	result := WithoutHiddenAuthors(d.db.WithContext(ctx), viewerId, "discover_post").Where("status = ? AND (visibility = 0 OR user_id = ?) AND uuid IN (?)", 0, viewerId, collectedUuids).
		Order("created_at DESC").
		Offset(offset).Limit(pageSize).
		Find(&posts)
	return posts, result.Error
}

// CountCollectedPostsByFolder 统计收藏夹中的正常帖子数量。
func (d *DiscoverDAOImpl) CountCollectedPostsByFolder(ctx context.Context, folderId int64, viewerId string) (int64, error) {
	var count int64
	collectedUuids := d.db.WithContext(ctx).Model(&models.DiscoverCollection{}).
		Where("folder_id = ?", folderId).
		Select("target_uuid")
	result := WithoutHiddenAuthors(d.db.WithContext(ctx), viewerId, "discover_post").Model(&models.DiscoverPost{}).
		Where("status = ? AND (visibility = 0 OR user_id = ?) AND uuid IN (?)", 0, viewerId, collectedUuids).
		Count(&count)
	return count, result.Error
}

// ========== 作品管理与发布幂等 ==========

// SavePost 更新作品内容与编辑版本。
func (d *DiscoverDAOImpl) SavePost(ctx context.Context, post *models.DiscoverPost) error {
	return d.db.WithContext(ctx).Save(post).Error
}

// DeletePost 软删除指定作品，保留业务记录供审计和幂等重试识别。
func (d *DiscoverDAOImpl) DeletePost(ctx context.Context, post *models.DiscoverPost) error {
	return d.db.WithContext(ctx).Delete(post).Error
}

// DeletePostMedia 清理编辑前的媒体记录。
func (d *DiscoverDAOImpl) DeletePostMedia(ctx context.Context, postId int64) error {
	return d.db.WithContext(ctx).Where("post_id = ?", postId).Delete(&models.DiscoverMedia{}).Error
}

// ClaimPublishPost 依赖唯一键占用发布记录，冲突时不覆盖原帖子。
func (d *DiscoverDAOImpl) ClaimPublishPost(ctx context.Context, post *models.DiscoverPost) (bool, error) {
	result := d.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(post)
	return result.RowsAffected == 1, result.Error
}

// FindPostByPublishKeyForUpdate 查询并锁定发布对应帖子，软删除记录也用于防重。
func (d *DiscoverDAOImpl) FindPostByPublishKeyForUpdate(ctx context.Context, userId, requestKey string) (*models.DiscoverPost, error) {
	var post models.DiscoverPost
	err := d.db.WithContext(ctx).Unscoped().Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND publish_request_key = ?", userId, requestKey).First(&post).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &post, err
}

// mediaWithAssets 从资源表读取媒体原尺寸以及媒体和封面的模糊预览编码。
func (d *DiscoverDAOImpl) mediaWithAssets(ctx context.Context) *gorm.DB {
	return d.db.WithContext(ctx).Model(&models.DiscoverMedia{}).
		Select("discover_media.*, COALESCE(a.width, 0) AS width, COALESCE(a.height, 0) AS height, COALESCE(a.blur_hash, '') AS blur_hash, COALESCE(cover.blur_hash, '') AS cover_blur_hash").
		Joins("LEFT JOIN file_asset a ON a.id = discover_media.asset_id").
		Joins("LEFT JOIN discover_post p ON p.id = discover_media.post_id").
		Joins("LEFT JOIN file_asset cover ON cover.id = p.cover_asset_id AND cover.state = 1")
}

// ListOwnWorks 按作者、作品状态及搜索条件分页查询，软删除记录由GORM排除。
func (d *DiscoverDAOImpl) ListOwnWorks(ctx context.Context, userId, keyword string, status, visibility *int8, page, pageSize int) ([]models.DiscoverPost, int64, error) {
	query := d.db.WithContext(ctx).Model(&models.DiscoverPost{}).Where("user_id = ?", userId)
	state := int8(0)
	if status != nil {
		state = *status
	}
	query = query.Where("status = ?", state)
	if visibility != nil {
		query = query.Where("visibility = ?", *visibility)
	}
	if keyword != "" {
		query = query.Where("title LIKE ?", "%"+keyword+"%")
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("统计作者作品失败: %w", err)
	}
	var posts []models.DiscoverPost
	err := query.Order("created_at DESC, id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&posts).Error
	return posts, total, err
}

// CountOwnWorksByStatus 按作者、标题和公开范围统计所有状态，补齐无记录状态的零值。
func (d *DiscoverDAOImpl) CountOwnWorksByStatus(ctx context.Context, userId, keyword string, visibility *int8) (map[int8]int64, error) {
	query := d.db.WithContext(ctx).Model(&models.DiscoverPost{}).Where("user_id = ? AND status IN (0,1,2,3)", userId)
	if keyword != "" {
		query = query.Where("title LIKE ?", "%"+keyword+"%")
	}
	if visibility != nil {
		query = query.Where("visibility = ?", *visibility)
	}
	var rows []struct {
		Status int8
		Total  int64
	}
	if err := query.Select("status, COUNT(*) AS total").Group("status").Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("统计作品状态数量失败: %w", err)
	}
	counts := map[int8]int64{0: 0, 1: 0, 2: 0, 3: 0}
	for _, row := range rows {
		counts[row.Status] = row.Total
	}
	return counts, nil
}

// FindPublicPostsByUuids 统一过滤已下架、私密及软删除作品，返回当前数据库内容。
func (d *DiscoverDAOImpl) FindPublicPostsByUuids(ctx context.Context, uuids []string, viewerId string) ([]models.DiscoverPost, error) {
	var posts []models.DiscoverPost
	if len(uuids) == 0 {
		return posts, nil
	}
	query := d.db.WithContext(ctx).Where("uuid IN ? AND status=0 AND visibility=0", uuids)
	query = WithoutHiddenAuthors(query, viewerId, "discover_post")
	err := query.Find(&posts).Error
	return posts, err
}

// FindCollectionPostForUpdate 锁定收藏原帖子，软删除目标仍允许减少收藏计数。
func (d *DiscoverDAOImpl) FindCollectionPostForUpdate(ctx context.Context, uuid string) (*models.DiscoverPost, error) {
	var post models.DiscoverPost
	err := d.db.WithContext(ctx).Unscoped().Clauses(clause.Locking{Strength: "UPDATE"}).Where("uuid = ?", uuid).First(&post).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &post, err
}

// FindFolderForUpdate 锁定未删除收藏夹，供服务层校验所有者并处理幂等。
func (d *DiscoverDAOImpl) FindFolderForUpdate(ctx context.Context, uuid string) (*models.DiscoverCollectionFolder, error) {
	var folder models.DiscoverCollectionFolder
	err := d.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("uuid = ?", uuid).First(&folder).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &folder, err
}

// DecrementCollectionTargetCount 更新取消收藏后的目标计数，原帖失效不影响移除收藏。
func (d *DiscoverDAOImpl) DecrementCollectionTargetCount(ctx context.Context, postId int64) error {
	return d.db.WithContext(ctx).Unscoped().Model(&models.DiscoverPost{}).Where("id = ?", postId).UpdateColumn("collect_count", gorm.Expr("GREATEST(collect_count - 1, 0)")).Error
}

// CollectionPostRow 收藏记录关联帖子与查看者权限的查询结果，不对应表字段。
type CollectionPostRow struct {
	models.DiscoverPost
	CollectionUuid  string    `gorm:"column:collection_uuid"`
	CollectedAt     time.Time `gorm:"column:collected_at"`
	IsAuthorBlocked bool      `gorm:"column:is_author_blocked"`
}

// ListCollectionEntries 从收藏记录出发关联帖子，保留下架、软删除及已不存在的目标。
func (d *DiscoverDAOImpl) ListCollectionEntries(ctx context.Context, folderId int64, viewerId string, page, pageSize int, offsetOverride ...int) ([]CollectionPostRow, error) {
	rows := make([]CollectionPostRow, 0)
	offset := (page - 1) * pageSize
	if len(offsetOverride) > 0 && offsetOverride[0] >= 0 {
		offset = offsetOverride[0]
	}
	err := d.db.WithContext(ctx).Table("discover_collection AS c").
		Select("p.*, c.target_uuid AS collection_uuid, c.created_at AS collected_at, EXISTS(SELECT 1 FROM user_block b WHERE b.user_id = ? AND b.blocked_user_id = p.user_id COLLATE utf8mb4_unicode_ci) AS is_author_blocked", viewerId).
		Joins("LEFT JOIN discover_post AS p ON p.uuid = c.target_uuid").Where("c.folder_id = ?", folderId).
		Order("COALESCE(p.created_at, c.created_at) DESC, c.id DESC").Offset(offset).Limit(pageSize).Scan(&rows).Error
	return rows, err
}

// CountCollectionEntries 统计收藏夹中的原收藏记录，与占位分页使用同一范围。
func (d *DiscoverDAOImpl) CountCollectionEntries(ctx context.Context, folderId int64) (int64, error) {
	var count int64
	err := d.db.WithContext(ctx).Model(&models.DiscoverCollection{}).Where("folder_id = ?", folderId).Count(&count).Error
	return count, err
}

// ========== 创作者数据中心 ==========

// CreatorDailyCount 保存每日点击查询结果，不属于数据库模型。
type CreatorDailyCount struct {
	Date  string
	Count int64
}

// CreatorDailyRevenue 保存每日创作者净收益查询结果，单位元。
type CreatorDailyRevenue struct {
	Date   string
	Amount decimal.Decimal
}

// SaveCreatorAnalyticsEvent 幂等保存事件，重复请求返回原记录供Service核对业务目标。
func (d *DiscoverDAOImpl) SaveCreatorAnalyticsEvent(ctx context.Context, event *models.CreatorAnalyticsEvent) (*models.CreatorAnalyticsEvent, error) {
	if err := d.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(event).Error; err != nil {
		return nil, err
	}
	var saved models.CreatorAnalyticsEvent
	err := d.db.WithContext(ctx).Where("actor_id = ? AND request_key = ?", event.ActorId, event.RequestKey).Take(&saved).Error
	return &saved, err
}

// CreatorAnalyticsTrackingStart 读取迁移时固定的事件采集启用时间。
func (d *DiscoverDAOImpl) CreatorAnalyticsTrackingStart(ctx context.Context) (time.Time, error) {
	var event models.CreatorAnalyticsEvent
	err := d.db.WithContext(ctx).Where("kind = ? AND actor_id = ? AND request_key = ?", constants.CreatorAnalyticsStarted, "", "tracking-start").Take(&event).Error
	return event.CreatedAt, err
}

// GetCreatorAnalyticsMetrics 查询本人作品在半开日期区间内的有效互动及粉丝净增。
func (d *DiscoverDAOImpl) GetCreatorAnalyticsMetrics(ctx context.Context, creator, environment string, start, end time.Time) (userresp.CreatorAnalyticsMetrics, error) {
	var result userresp.CreatorAnalyticsMetrics
	queries := []struct {
		query  *gorm.DB
		target *int64
	}{
		{d.db.WithContext(ctx).Table("discover_click AS a").Joins("JOIN discover_post AS p ON p.uuid = a.post_uuid").Where("p.user_id = ? AND p.deleted_at IS NULL AND a.click_day >= ? AND a.click_day < ?", creator, start.Format("2006-01-02"), end.Format("2006-01-02")), &result.Clicks},
		{d.db.WithContext(ctx).Table("discover_like AS a").Joins("JOIN discover_post AS p ON p.uuid = a.target_uuid").Where("p.user_id = ? AND p.deleted_at IS NULL AND a.created_at >= ? AND a.created_at < ?", creator, start, end), &result.Likes},
		{d.db.WithContext(ctx).Table("discover_collection AS a").Joins("JOIN discover_post AS p ON p.uuid = a.target_uuid").Where("p.user_id = ? AND p.deleted_at IS NULL AND a.created_at >= ? AND a.created_at < ?", creator, start, end), &result.Collections},
		{d.db.WithContext(ctx).Table("discover_comment AS a").Joins("JOIN discover_post AS p ON p.id = a.post_id").Where("p.user_id = ? AND p.deleted_at IS NULL AND a.deleted_at IS NULL AND a.created_at >= ? AND a.created_at < ?", creator, start, end), &result.Comments},
		{d.db.WithContext(ctx).Model(&models.SupportOrder{}).Where("creator_id = ? AND environment = ? AND status = ? AND refund_status <> ? AND paid_at >= ? AND paid_at < ?", creator, environment, constants.SupportOrderPaid, constants.SupportRefundSucceeded, start, end), &result.Supports},
	}
	for _, item := range queries {
		if err := item.query.Count(item.target).Error; err != nil {
			return result, err
		}
	}
	if err := d.db.WithContext(ctx).Model(&models.CreatorAnalyticsEvent{}).Where("creator_id = ? AND kind = ? AND created_at >= ? AND created_at < ?", creator, constants.CreatorAnalyticsFollower, start, end).Select("COALESCE(SUM(delta), 0)").Scan(&result.NetFollowers).Error; err != nil {
		return result, err
	}
	err := d.db.WithContext(ctx).Table("creator_analytics_event AS a").Joins("JOIN discover_post AS p ON p.uuid = a.target_uuid").Where("a.creator_id = ? AND a.kind = ? AND p.deleted_at IS NULL AND a.created_at >= ? AND a.created_at < ?", creator, constants.CreatorAnalyticsShare, start, end).Count(&result.Shares).Error
	return result, err
}

// ListCreatorClickTrend 按北京时间去重日期汇总本人未删除作品的点击量。
func (d *DiscoverDAOImpl) ListCreatorClickTrend(ctx context.Context, creator string, start, end time.Time) ([]CreatorDailyCount, error) {
	var rows []CreatorDailyCount
	err := d.db.WithContext(ctx).Table("discover_click AS a").Joins("JOIN discover_post AS p ON p.uuid = a.post_uuid").Where("p.user_id = ? AND p.deleted_at IS NULL AND a.click_day >= ? AND a.click_day < ?", creator, start.Format("2006-01-02"), end.Format("2006-01-02")).Select("DATE_FORMAT(a.click_day, '%Y-%m-%d') AS date, COUNT(*) AS count").Group("a.click_day").Order("a.click_day").Scan(&rows).Error
	return rows, err
}

// ListCreatorRevenueTrend 按流水日期汇总入账份额减退款冲销，不将提现或冻结算作收益。
func (d *DiscoverDAOImpl) ListCreatorRevenueTrend(ctx context.Context, creator, environment string, start, end time.Time) ([]CreatorDailyRevenue, error) {
	var rows []CreatorDailyRevenue
	err := d.db.WithContext(ctx).Model(&models.SupportLedger{}).Where("creator_id = ? AND environment = ? AND kind IN ? AND created_at >= ? AND created_at < ?", creator, environment, []string{constants.SupportLedgerIncome, constants.SupportLedgerRefund}, start, end).Select("DATE_FORMAT(created_at, '%Y-%m-%d') AS date, SUM(CASE WHEN kind = ? THEN amount ELSE -amount END) AS amount", constants.SupportLedgerIncome).Group("DATE_FORMAT(created_at, '%Y-%m-%d')").Order("date").Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("查询收益趋势失败: %w", err)
	}
	return rows, nil
}

// HasCommentIncludingDeleted 检查稳定评论ID，防止重放任务恢复已删除的AI回复。
func (d *DiscoverDAOImpl) HasCommentIncludingDeleted(ctx context.Context, uuid string) (bool, error) {
	var count int64
	err := d.db.WithContext(ctx).Unscoped().Model(&models.DiscoverComment{}).Where("uuid = ?", uuid).Count(&count).Error
	return count > 0, err
}
