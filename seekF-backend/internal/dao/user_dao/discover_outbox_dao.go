package userdao

import (
	"context"
	"errors"
	"time"

	"seekF-backend/internal/models"
	"seekF-backend/internal/pkg/constants"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DiscoverOutboxDAO 负责事件及当前帖子查询，事务由Service管理。
type DiscoverOutboxDAO interface {
	// 保存文字搜索同步及Service指定的关注分发和图片索引事件。
	Create(ctx context.Context, post *models.DiscoverPost, distribute, syncImages bool) error
	// 返回到期的待投递或长时间未处理事件，后续仍须加锁复核。
	ListDue(ctx context.Context, limit int) ([]models.DiscoverOutbox, error)
	// 查询到期的图片索引任务。
	ListDueImages(ctx context.Context, limit int) ([]models.DiscoverOutbox, error)
	// 在事务内锁定事件，投递器跳过其他实例正在处理的行。
	LockEvent(ctx context.Context, id int64, skipLocked bool) (*models.DiscoverOutbox, error)
	// 保存事件投递、重试或处理状态。
	Save(ctx context.Context, event *models.DiscoverOutbox) error
	// 查询包含软删除状态的最新作品，消费者不得使用事件携带的旧正文。
	CurrentPost(ctx context.Context, uuid string) (*models.DiscoverPost, error)
	// 锁定包含软删除状态的作品，防止旧分发任务与重新审核同时修改收件箱。
	CurrentPostForUpdate(ctx context.Context, uuid string) (*models.DiscoverPost, error)
	// 检查索引是否还有未完成同步，搜索期间有积压则使用当前数据库。
	HasIncomplete(ctx context.Context) (bool, error)
}

// DiscoverOutboxDAOImpl 实现对应业务的数据访问。
type DiscoverOutboxDAOImpl struct {
	db *gorm.DB
}

// NewDiscoverOutboxDAO 构造绑定指定数据库或业务事务的事件DAO。
func NewDiscoverOutboxDAO(database *gorm.DB) DiscoverOutboxDAO {
	return &DiscoverOutboxDAOImpl{db: database}
}

// Create 保存文字搜索同步及Service指定的关注分发和图片索引事件。
func (d *DiscoverOutboxDAOImpl) Create(ctx context.Context, post *models.DiscoverPost, distribute, syncImages bool) error {
	now := time.Now()
	event := models.DiscoverOutbox{
		PostUuid:      post.Uuid,
		PostVersion:   post.Version,
		NextAttemptAt: now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := d.db.WithContext(ctx).Create(&event).Error; err != nil {
		return err
	}
	if syncImages {
		event.Id = 0
		event.Target = constants.DiscoverTargetImageSearch
		if err := d.db.WithContext(ctx).Create(&event).Error; err != nil {
			return err
		}
	}
	if !distribute {
		return nil
	}
	// 仅业务确认可公开发布的帖子创建关注分发任务，待审及下架只同步搜索状态。
	event.Id = 0
	event.Target = constants.DiscoverTargetFeed
	return d.db.WithContext(ctx).Create(&event).Error
}

// ListDue 返回到期的待投递或长时间未处理事件，后续仍须加锁复核。
func (d *DiscoverOutboxDAOImpl) ListDue(ctx context.Context, limit int) ([]models.DiscoverOutbox, error) {
	var events []models.DiscoverOutbox
	err := d.db.WithContext(ctx).Where("target = ? AND status IN (0,1) AND next_attempt_at <= ?", constants.DiscoverTargetSearch, time.Now()).Order("next_attempt_at ASC,id ASC").Limit(limit).Find(&events).Error
	return events, err
}

// ListDueImages 查询到期的图片索引任务。
func (d *DiscoverOutboxDAOImpl) ListDueImages(ctx context.Context, limit int) ([]models.DiscoverOutbox, error) {
	var events []models.DiscoverOutbox
	err := d.db.WithContext(ctx).
		Where("target = ? AND status = ? AND next_attempt_at <= ?", constants.DiscoverTargetImageSearch, constants.DiscoverEventPending, time.Now()).
		Order("next_attempt_at ASC,id ASC").Limit(limit).Find(&events).Error
	return events, err
}

// LockEvent 在事务内锁定事件，投递器跳过其他实例正在处理的行。
func (d *DiscoverOutboxDAOImpl) LockEvent(ctx context.Context, id int64, skipLocked bool) (*models.DiscoverOutbox, error) {
	var event models.DiscoverOutbox
	lock := clause.Locking{Strength: "UPDATE"}
	if skipLocked {
		lock.Options = "SKIP LOCKED"
	}
	err := d.db.WithContext(ctx).Clauses(lock).First(&event, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &event, err
}

// Save 保存事件投递、重试或处理状态。
func (d *DiscoverOutboxDAOImpl) Save(ctx context.Context, event *models.DiscoverOutbox) error {
	return d.db.WithContext(ctx).Save(event).Error
}

// CurrentPost 查询包含软删除状态的最新作品，消费者不得使用事件携带的旧正文。
func (d *DiscoverOutboxDAOImpl) CurrentPost(ctx context.Context, uuid string) (*models.DiscoverPost, error) {
	var post models.DiscoverPost
	err := d.db.WithContext(ctx).Unscoped().Where("uuid = ?", uuid).First(&post).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &post, err
}

// CurrentPostForUpdate 锁定包含软删除状态的作品，防止旧分发任务与重新审核同时修改收件箱。
func (d *DiscoverOutboxDAOImpl) CurrentPostForUpdate(ctx context.Context, uuid string) (*models.DiscoverPost, error) {
	var post models.DiscoverPost
	err := d.db.WithContext(ctx).Unscoped().Clauses(clause.Locking{Strength: "UPDATE"}).Where("uuid=?", uuid).First(&post).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &post, err
}

// HasIncomplete 检查索引是否还有未完成同步，搜索期间有积压则使用当前数据库。
func (d *DiscoverOutboxDAOImpl) HasIncomplete(ctx context.Context) (bool, error) {
	var events []models.DiscoverOutbox
	err := d.db.WithContext(ctx).Select("id").Where("target = ? AND status IN (0,1)", constants.DiscoverTargetSearch).Limit(1).Find(&events).Error
	return len(events) > 0, err
}
