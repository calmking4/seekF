package imgsearch

import (
	"context"
	"fmt"
	"io"
	"time"

	"seekF-backend/internal/configs"
	userdao "seekF-backend/internal/dao/user_dao"
	"seekF-backend/internal/models"
	"seekF-backend/internal/pkg/constants"
	"seekF-backend/internal/pkg/db"

	"github.com/qdrant/go-client/qdrant"
)

// PostMatch 记录通过可见性校验的帖子和命中的配图。
type PostMatch struct {
	Post  models.DiscoverPost
	Media userdao.DiscoverMediaInfo
}

// EnsureCollection 建立图片集合并绑定向量模型，兼容初始模型写入的旧集合。
func EnsureCollection(ctx context.Context, collection, model string) error {
	if collection == "" || model == "" {
		return fmt.Errorf("缺少图片索引集合或模型配置")
	}
	index := db.GetQdrant()
	if err := index.EnsureDenseCollection(ctx, collection, constants.DiscoverImageVectorSize); err != nil {
		return err
	}
	bound, err := checkCollectionModel(ctx, collection, model)
	if err != nil {
		return err
	}
	if !bound {
		count, err := index.CountPoints(ctx, collection)
		if err != nil {
			return err
		}
		if count != 0 && model != constants.DiscoverImageLegacyModel {
			return fmt.Errorf("图片索引集合已有初始模型的向量，请为模型%s配置新集合", model)
		}
		marker := make([]float32, constants.DiscoverImageVectorSize)
		marker[0] = 1
		if err := index.UpsertPoints(ctx, collection, []*qdrant.PointStruct{{
			Id: qdrant.NewIDNum(constants.DiscoverImageModelPointID), Vectors: qdrant.NewVectors(marker...),
			Payload: qdrant.NewValueMap(map[string]any{"embedding_model": model}),
		}}); err != nil {
			return err
		}
	}
	return index.EnsureKeywordPayloadIndex(ctx, collection, "post_uuid")
}

// SearchPosts 召回图片候选并核对帖子公开范围、媒体和拉黑关系。
func SearchPosts(ctx context.Context, userId string, image io.Reader, discoverDAO userdao.DiscoverDAO, blockDAO userdao.BlockDAO) ([]PostMatch, error) {
	if userId == "" {
		return nil, fmt.Errorf("缺少搜索用户身份")
	}
	cfg := configs.GetConfig()
	if cfg == nil {
		return nil, fmt.Errorf("未加载图片搜索配置")
	}
	collection, model := cfg.DiscoverImageSearchConfig.Collection, cfg.DiscoverImageSearchConfig.Model
	if collection == "" || model == "" {
		return nil, fmt.Errorf("缺少图片索引集合或模型配置")
	}
	ctx, cancel := context.WithTimeout(ctx, 16*time.Second)
	defer cancel()
	bound, err := checkCollectionModel(ctx, collection, model)
	if err != nil {
		return nil, err
	}
	if !bound {
		return nil, fmt.Errorf("图片索引集合尚未绑定向量模型")
	}
	vector, err := EmbedImage(ctx, image)
	if err != nil {
		return nil, err
	}
	filter := &qdrant.Filter{MustNot: []*qdrant.Condition{qdrant.NewHasID(qdrant.NewIDNum(constants.DiscoverImageModelPointID))}}
	points, err := db.GetQdrant().QueryDensePoints(ctx, collection, vector, constants.DiscoverImageCandidateLimit, constants.DiscoverImageMinScore, filter)
	if err != nil {
		return nil, fmt.Errorf("检索帖子图片索引失败: %w", err)
	}
	if len(points) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(points))
	for _, point := range points {
		ids = append(ids, point.Payload["post_uuid"].GetStringValue())
	}
	posts, err := discoverDAO.FindPublicPostsByUuids(ctx, ids, userId)
	if err != nil {
		return nil, err
	}
	postIds := make([]int64, 0, len(posts))
	authors := make([]string, 0, len(posts))
	visible := make(map[string]models.DiscoverPost, len(posts))
	for _, post := range posts {
		if post.CanIndexImages() {
			visible[post.Uuid] = post
			postIds = append(postIds, post.Id)
			authors = append(authors, post.UserId)
		}
	}
	if len(postIds) == 0 {
		return nil, nil
	}
	blocked, err := blockDAO.BlockedByAuthors(ctx, userId, authors)
	if err != nil {
		return nil, err
	}
	media, err := discoverDAO.FindMediaByPostIds(ctx, postIds)
	if err != nil {
		return nil, err
	}
	mediaByID := make(map[int64]userdao.DiscoverMediaInfo, len(media))
	for _, item := range media {
		mediaByID[item.Id] = item
	}
	matches := make([]PostMatch, 0, constants.DiscoverImageResultLimit)
	for _, point := range points {
		id := point.Payload["post_uuid"].GetStringValue()
		post, ok := visible[id]
		if !ok || blocked[post.UserId] {
			continue
		}
		item, ok := mediaByID[point.Payload["media_id"].GetIntegerValue()]
		if !ok || item.PostId != post.Id || item.Type != 0 || item.AssetId != point.Payload["asset_id"].GetIntegerValue() {
			continue
		}
		matches = append(matches, PostMatch{Post: post, Media: item})
		delete(visible, id)
		if len(matches) == constants.DiscoverImageResultLimit {
			break
		}
	}
	return matches, nil
}

// checkCollectionModel 检查图片集合是否绑定到当前模型。
func checkCollectionModel(ctx context.Context, collection, model string) (bool, error) {
	points, err := db.GetQdrant().GetPointsWithPayload(ctx, collection, []*qdrant.PointId{qdrant.NewIDNum(constants.DiscoverImageModelPointID)})
	if err != nil {
		return false, fmt.Errorf("读取图片索引集合的模型标识失败: %w", err)
	}
	if len(points) == 0 {
		return false, nil
	}
	if current := points[0].Payload["embedding_model"].GetStringValue(); current != model {
		return false, fmt.Errorf("图片索引集合绑定的模型为%s，当前配置为%s，请切换集合", current, model)
	}
	return true, nil
}
