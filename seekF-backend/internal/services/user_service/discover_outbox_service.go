package userservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"seekF-backend/internal/configs"
	userdao "seekF-backend/internal/dao/user_dao"
	"seekF-backend/internal/models"
	"seekF-backend/internal/pkg/ai/img_search"
	"seekF-backend/internal/pkg/constants"
	"seekF-backend/internal/pkg/db"
	mykafka "seekF-backend/internal/pkg/kafka"
	redispkg "seekF-backend/internal/pkg/redis"
	"seekF-backend/internal/pkg/upload/oss"
	"seekF-backend/internal/pkg/zlog"

	"github.com/qdrant/go-client/qdrant"
	"github.com/segmentio/kafka-go"
	"gorm.io/gorm"
)

// ErrDiscoverEventInvalid 表示消息没有对应的持久化事件，应记录异常后跳过。
var ErrDiscoverEventInvalid = errors.New("发现页事件无效")

// DiscoverEventWriter 由 *kafka.Writer 实现，提供同步确认的 Kafka 消息投递。
type DiscoverEventWriter interface {
	WriteMessages(context.Context, ...kafka.Message) error
}

// DiscoverEventReader 由 *kafka.Reader 实现，供消费者读取消息并在处理完成后显式提交 Kafka 位点。
type DiscoverEventReader interface {
	FetchMessage(context.Context) (kafka.Message, error)
	CommitMessages(context.Context, ...kafka.Message) error
}

// discoverEventConsumer 发现页事件消费者，负责持久化事件的投递、消费和重试。
type discoverEventConsumer struct {
	target   int8
	database *gorm.DB
	writer   DiscoverEventWriter
	reader   DiscoverEventReader
	search   userdao.ESDiscoverDAO
}

var discoverCons *discoverEventConsumer
var discoverFeedCons *discoverEventConsumer

// InitDiscoverFeedConsumer 初始化关注分发消费者，复用现有数据库与Kafka生命周期。
func InitDiscoverFeedConsumer() {
	discoverFeedCons = &discoverEventConsumer{database: db.GormDB, writer: mykafka.KafkaServiceInstance.DiscoverFeedWriter, reader: mykafka.KafkaServiceInstance.DiscoverFeedReader, target: constants.DiscoverTargetFeed}
}

// InitDiscoverConsumer 初始化发现页消费者，Kafka和数据库沿用项目全局连接。
func InitDiscoverConsumer(searchDAO userdao.ESDiscoverDAO) {
	discoverCons = &discoverEventConsumer{
		database: db.GormDB,
		writer:   mykafka.KafkaServiceInstance.DiscoverWriter,
		reader:   mykafka.KafkaServiceInstance.DiscoverReader,
		search:   searchDAO,
	}
}

// discoverEventMessage Kafka只携带事件ID，正文与权限状态从数据库读取。
type discoverEventMessage struct {
	EventId int64 `json:"event_id"`
}

// discoverRetryDelay 返回失败退避时间，最大60秒，避免故障期间持续冲击依赖。
func discoverRetryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if attempt >= 7 {
		return 60 * time.Second
	}
	return time.Duration(1<<uint(attempt-1)) * time.Second
}

// setDiscoverEventFailure 保存有限长度的错误和下次重试时间。
func setDiscoverEventFailure(event *models.DiscoverOutbox, err error) {
	event.RetryCount++
	detail := []rune(err.Error())
	if len(detail) > 1000 {
		detail = detail[:1000]
	}
	event.LastError = string(detail)
	event.NextAttemptAt = time.Now().Add(discoverRetryDelay(event.RetryCount))
}

// PublishDue 每轮最多处理50个事件，不同进程依靠行锁避免同时领取。
func (s *discoverEventConsumer) PublishDue(ctx context.Context) error {
	var events []models.DiscoverOutbox
	var err error
	if s.target == constants.DiscoverTargetFeed {
		events, err = userdao.NewDiscoverDistributionDAO(s.database.WithContext(ctx)).ListDue(ctx, 50)
	} else {
		events, err = userdao.NewDiscoverOutboxDAO(s.database.WithContext(ctx)).ListDue(ctx, 50)
	}
	if err != nil {
		return fmt.Errorf("读取待投递发现页事件失败: %w", err)
	}
	for _, event := range events {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.publishEvent(ctx, event.Id); err != nil {
			zlog.Warn(ctx, fmt.Sprintf("投递发现页事件失败，eventId=%d，postUuid=%s: %s", event.Id, event.PostUuid, err.Error()))
		}
	}
	return nil
}

// publishEvent 只锁事件行并限制外部调用耗时，发送与状态提交之间中断允许重复投递。
func (s *discoverEventConsumer) publishEvent(ctx context.Context, id int64) error {
	var sendErr error
	err := s.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		dao := userdao.NewDiscoverOutboxDAO(tx)
		event, err := dao.LockEvent(ctx, id, true)
		if err != nil {
			return err
		}
		if event == nil || event.Status == constants.DiscoverEventCompleted || event.NextAttemptAt.After(time.Now()) {
			return nil
		}
		if event.Target != s.target {
			return fmt.Errorf("事件投递目标不匹配: %w", ErrDiscoverEventInvalid)
		}
		data, err := json.Marshal(discoverEventMessage{EventId: event.Id})
		if err != nil {
			return fmt.Errorf("编码发现页事件失败: %w", err)
		}
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if s.writer == nil {
			sendErr = fmt.Errorf("发现页Kafka投递器未初始化")
		} else {
			sendErr = s.writer.WriteMessages(attempt, kafka.Message{Key: []byte(event.PostUuid), Value: data})
			if sendErr != nil {
				sendErr = fmt.Errorf("发送发现页事件到Kafka失败: %w", sendErr)
			}
		}
		if sendErr != nil {
			setDiscoverEventFailure(event, sendErr)
		} else {
			now := time.Now()
			event.Status = constants.DiscoverEventPublished
			event.PublishedAt = &now
			// 已投递但五分钟仍未完成时再次投递，补偿消费中断及消息保留期等故障。
			event.NextAttemptAt = now.Add(5 * time.Minute)
		}
		return dao.Save(attempt, event)
	})
	if err != nil {
		return fmt.Errorf("保存发现页投递状态失败，eventId=%d: %w", id, err)
	}
	return sendErr
}

// ProcessEvent 按事件ID幂等处理，读取最新作品并使用ES外部版本防止并发旧写覆盖。
func (s *discoverEventConsumer) ProcessEvent(ctx context.Context, id int64) error {
	if s.target == constants.DiscoverTargetFeed {
		return s.processFeedEvent(ctx, id)
	}
	err := s.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		dao := userdao.NewDiscoverOutboxDAO(tx)
		event, err := dao.LockEvent(ctx, id, false)
		if err != nil {
			return err
		}
		if event == nil {
			return fmt.Errorf("事件不存在，eventId=%d: %w", id, ErrDiscoverEventInvalid)
		}
		if event.Target != constants.DiscoverTargetSearch {
			return fmt.Errorf("搜索消费者收到其他目标事件: %w", ErrDiscoverEventInvalid)
		}
		if event.Status == constants.DiscoverEventCompleted {
			return nil
		}
		post, err := dao.CurrentPost(ctx, event.PostUuid)
		if err != nil {
			return fmt.Errorf("读取当前作品失败: %w", err)
		}
		if post == nil {
			return fmt.Errorf("事件对应作品记录缺失，postUuid=%s", event.PostUuid)
		}
		if s.search == nil {
			return fmt.Errorf("发现页搜索同步器未初始化")
		}
		attempt, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := s.search.SyncPost(attempt, post); err != nil {
			return err
		}
		now := time.Now()
		event.Status = constants.DiscoverEventCompleted
		event.ProcessedAt = &now
		event.LastError = ""
		return dao.Save(attempt, event)
	})
	if err != nil && !errors.Is(err, ErrDiscoverEventInvalid) && ctx.Err() == nil {
		failureErr := s.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			dao := userdao.NewDiscoverOutboxDAO(tx)
			event, lockErr := dao.LockEvent(ctx, id, false)
			if lockErr != nil {
				return lockErr
			}
			if event == nil || event.Status == constants.DiscoverEventCompleted {
				return nil
			}
			setDiscoverEventFailure(event, err)
			return dao.Save(ctx, event)
		})
		if failureErr != nil {
			return fmt.Errorf("处理事件失败且记录重试失败，eventId=%d: %w", id, errors.Join(err, failureErr))
		}
	}
	return err
}

// waitDiscoverRetry 使用可取消的定时器等待，停机时不阻塞后台任务退出。
func waitDiscoverRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// consume 处理成功后才提交位点，失败持续重试当前消息，不越过未处理的消息。
func (s *discoverEventConsumer) consume(ctx context.Context) {
	if s.reader == nil {
		zlog.Error(ctx, "发现页Kafka消费者未初始化")
		return
	}
	kafkaConfig := configs.GetConfig().KafkaConfig
	taskName, topic := "帖子搜索索引同步", kafkaConfig.DiscoverTopic
	if s.target == constants.DiscoverTargetFeed {
		taskName, topic = "关注流分发", kafkaConfig.DiscoverFeedTopic
	}
	for ctx.Err() == nil {
		message, err := s.reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			zlog.Warn(ctx, fmt.Sprintf("读取发现页%s任务失败，Kafka主题=%s: %v", taskName, topic, err))
			if !waitDiscoverRetry(ctx, time.Second) {
				return
			}
			continue
		}
		var payload discoverEventMessage
		invalid := json.Unmarshal(message.Value, &payload) != nil || payload.EventId <= 0
		if invalid {
			zlog.Error(ctx, fmt.Sprintf("发现页Kafka消息格式错误，partition=%d，offset=%d", message.Partition, message.Offset))
		}
		for attempt := 1; !invalid && ctx.Err() == nil; attempt++ {
			err = s.ProcessEvent(ctx, payload.EventId)
			if err == nil {
				break
			}
			if errors.Is(err, ErrDiscoverEventInvalid) {
				zlog.Error(ctx, err.Error())
				break
			}
			zlog.Warn(ctx, "消费发现页事件失败，eventId="+strconv.FormatInt(payload.EventId, 10)+": "+err.Error())
			if !waitDiscoverRetry(ctx, discoverRetryDelay(attempt)) {
				return
			}
		}
		if ctx.Err() != nil {
			return
		}
		for ctx.Err() == nil {
			if err := s.reader.CommitMessages(ctx, message); err == nil {
				break
			} else {
				zlog.Warn(ctx, "提交发现页Kafka位点失败: "+err.Error())
			}
			if !waitDiscoverRetry(ctx, time.Second) {
				return
			}
		}
	}
}

// StartDiscoverPublisher 启动发现页Outbox后台投递器。
func StartDiscoverPublisher() {
	if discoverCons == nil {
		zlog.Error(context.Background(), "发现页事件消费者未初始化，请先调用InitDiscoverConsumer")
		return
	}
	s := discoverCons
	ctx := context.Background()
	go func() {
		for ctx.Err() == nil {
			if err := s.PublishDue(ctx); err != nil {
				zlog.Warn(ctx, err.Error())
			}
			if !waitDiscoverRetry(ctx, time.Second) {
				return
			}
		}
	}()
}

// StartDiscoverConsumer 启动发现页Kafka消费者，处理完成后提交位点。
func StartDiscoverConsumer() {
	if discoverCons == nil {
		zlog.Error(context.Background(), "发现页事件消费者未初始化，请先调用InitDiscoverConsumer")
		return
	}
	go discoverCons.consume(context.Background())
}

// StartDiscoverImageIndexer 消费帖子变更产生的图片索引任务。
func StartDiscoverImageIndexer(ctx context.Context) {
	cfg := configs.GetConfig()
	collection := cfg.DiscoverImageSearchConfig.Collection
	if cfg.AIModelConfig.QwenApiKey == "" || collection == "" {
		return
	}
	go func() {
		var collectionReady bool
		var lastWarnAt time.Time
		for ctx.Err() == nil {
			err := db.GormDB.WithContext(ctx).Connection(func(conn *gorm.DB) error {
				// 单个工作实例消费，限制后台任务对百炼在线查询配额的占用。
				const lock = "seekf_discover_image_index"
				var acquired int
				if err := conn.Raw("SELECT GET_LOCK(?, 0)", lock).Scan(&acquired).Error; err != nil || acquired != 1 {
					return err
				}
				defer func() {
					releaseCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					defer cancel()
					if err := conn.WithContext(releaseCtx).Exec("DO RELEASE_LOCK(?)", lock).Error; err != nil {
						zlog.Warn(ctx, "释放图片索引任务锁失败: "+err.Error())
					}
				}()
				dao := userdao.NewDiscoverOutboxDAO(conn)
				if !collectionReady {
					indexCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
					err := imgsearch.EnsureCollection(indexCtx, collection, cfg.DiscoverImageSearchConfig.Model)
					cancel()
					if err != nil {
						return err
					}
					collectionReady = true
				}
				events, err := dao.ListDueImages(ctx, 1)
				if err != nil || len(events) == 0 {
					return err
				}
				event := &events[0]
				if err := syncDiscoverImages(ctx, conn, dao, event, collection); err != nil {
					event.Status, event.ProcessedAt = constants.DiscoverEventPending, nil
					setDiscoverEventFailure(event, err)
					zlog.Warn(ctx, "同步帖子图片索引失败，postUuid="+event.PostUuid+": "+err.Error())
					return dao.Save(ctx, event)
				}
				return nil
			})
			if err == nil {
				lastWarnAt = time.Time{}
			} else if ctx.Err() == nil && time.Since(lastWarnAt) >= constants.DiscoverImageIndexerWarnInterval {
				lastWarnAt = time.Now()
				zlog.Warn(ctx, "处理图片索引任务失败，集合="+collection+": "+err.Error())
			}
			if !waitDiscoverRetry(ctx, time.Second) {
				return
			}
		}
	}()
}

// syncDiscoverImages 在事务外编码图片，并在写索引前锁定帖子复核版本。
func syncDiscoverImages(ctx context.Context, conn *gorm.DB, dao userdao.DiscoverOutboxDAO, event *models.DiscoverOutbox, collection string) error {
	post, err := dao.CurrentPost(ctx, event.PostUuid)
	if err != nil {
		return err
	}
	var points []*qdrant.PointStruct
	var kept []*qdrant.PointId
	if post.CanIndexImages() {
		media, err := userdao.NewDiscoverDAO(conn).FindMediaByPostId(ctx, post.Id)
		if err != nil {
			return err
		}
		ids := make([]*qdrant.PointId, 0, len(media))
		for _, item := range media {
			if item.Type == 0 {
				ids = append(ids, qdrant.NewIDNum(uint64(item.Id)))
			}
		}
		indexCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		existing, err := db.GetQdrant().GetPointsWithPayload(indexCtx, collection, ids)
		cancel()
		if err != nil {
			return err
		}
		indexedAssets := make(map[uint64]int64, len(existing))
		for _, point := range existing {
			if point.Payload["post_uuid"].GetStringValue() == post.Uuid {
				indexedAssets[point.Id.GetNum()] = point.Payload["asset_id"].GetIntegerValue()
			}
		}
		for _, item := range media {
			if item.Type != 0 {
				continue
			}
			if assetId, ok := indexedAssets[uint64(item.Id)]; ok && assetId == item.AssetId {
				kept = append(kept, qdrant.NewIDNum(uint64(item.Id)))
				continue
			}
			point, err := encodeDiscoverImage(ctx, item, post.Uuid)
			if errors.Is(err, imgsearch.ErrInvalidEmbeddingImage) {
				zlog.Warn(ctx, fmt.Sprintf("跳过无法索引的帖子图片，postUuid=%s，mediaId=%d: %v", post.Uuid, item.Id, err))
				continue
			}
			if err != nil {
				return err
			}
			points = append(points, point)
			kept = append(kept, point.Id)
		}
	}
	return conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txDAO := userdao.NewDiscoverOutboxDAO(tx)
		current, err := txDAO.CurrentPostForUpdate(ctx, event.PostUuid)
		if err != nil {
			return err
		}
		if current.CanIndexImages() && (!post.CanIndexImages() || current.Version != post.Version) {
			return fmt.Errorf("帖子在生成图片向量时发生变更")
		}
		if !current.CanIndexImages() {
			points, kept = nil, nil
		}
		indexCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		index := db.GetQdrant()
		if err := index.UpsertPoints(indexCtx, collection, points); err != nil {
			return err
		}
		filter := &qdrant.Filter{Must: []*qdrant.Condition{qdrant.NewMatchKeyword("post_uuid", event.PostUuid)}}
		if len(kept) > 0 {
			filter.MustNot = []*qdrant.Condition{qdrant.NewHasID(kept...)}
		}
		if err := index.DeletePointsByFilter(indexCtx, collection, filter); err != nil {
			return err
		}
		now := time.Now()
		event.Status, event.ProcessedAt, event.LastError = constants.DiscoverEventCompleted, &now, ""
		return txDAO.Save(ctx, event)
	})
}

// encodeDiscoverImage 通过 OSS 读取配图并生成关联帖子和媒体的向量点。
func encodeDiscoverImage(ctx context.Context, media userdao.DiscoverMediaInfo, postUuid string) (*qdrant.PointStruct, error) {
	key := oss.ObjectKeyFromURL(media.Url)
	if !oss.IsCategoryObjectKey(key, oss.DiscoverImage) {
		return nil, imgsearch.ErrInvalidEmbeddingImage
	}
	ctx, cancel := context.WithTimeout(ctx, 16*time.Second)
	defer cancel()
	vector, err := discoverAssetImageVector(ctx, media.AssetId, key)
	if err != nil {
		return nil, err
	}
	return &qdrant.PointStruct{
		Id: qdrant.NewIDNum(uint64(media.Id)), Vectors: qdrant.NewVectors(vector...),
		Payload: qdrant.NewValueMap(map[string]any{"post_uuid": postUuid, "media_id": media.Id, "asset_id": media.AssetId}),
	}, nil
}

// discoverAssetImageVector 复用同模型下已编码的资源向量，缓存不可用时从OSS重新编码。
func discoverAssetImageVector(ctx context.Context, assetId int64, objectKey string) ([]float32, error) {
	model := configs.GetConfig().DiscoverImageSearchConfig.Model
	cacheKey := fmt.Sprintf("discover:image:vector:%s:%d", model, assetId)
	cache := redispkg.GetClient()
	if cache != nil && assetId > 0 {
		cacheCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		data, err := cache.Get(cacheCtx, cacheKey).Bytes()
		cancel()
		var vector []float32
		if err == nil && json.Unmarshal(data, &vector) == nil && len(vector) == constants.DiscoverImageVectorSize {
			return vector, nil
		}
	}
	source, err := oss.OpenResource(ctx, objectKey, "")
	if err != nil {
		return nil, err
	}
	defer source.Body.Close()
	vector, err := imgsearch.EmbedImage(ctx, source.Body)
	if err != nil {
		return nil, err
	}
	if cache != nil && assetId > 0 {
		if data, err := json.Marshal(vector); err == nil {
			cacheCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
			if err := cache.Set(cacheCtx, cacheKey, data, constants.DiscoverImageVectorCacheTTL).Err(); err != nil {
				zlog.Debug(ctx, "缓存图片向量失败: "+err.Error())
			}
			cancel()
		}
	}
	return vector, nil
}
