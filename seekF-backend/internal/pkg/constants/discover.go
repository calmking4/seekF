package constants

import "time"

// 帖子搜索候选规模。
const (
	// 单路搜索最多合并10000条候选，超出后使用数据库完整分页。
	DiscoverSearchCandidateLimit = 10000
)

// 帖子发布与审核状态。
const (
	// 帖子状态：已发布、已下架、审核中、未通过。
	DiscoverPostPublished int8 = 0
	DiscoverPostOffline   int8 = 1
	DiscoverPostPending   int8 = 2
	DiscoverPostRejected  int8 = 3
)

// 推荐召回、翻页快照与用户兴趣窗口。
const (
	// 每种召回最多200条候选，合并后不超过600条。
	DiscoverRankingPoolLimit = 200
	// 一轮推荐或热榜翻页顺序保留30分钟。
	DiscoverRankingSessionTTL = 30 * time.Minute
	// 用户兴趣使用最近30天互动。
	DiscoverInterestWindow = 30 * 24 * time.Hour
)

// 热榜分钟桶、聚合周期及 Redis 操作时限。
const (
	// 热榜统计最近60个分钟桶，包含当前分钟。
	DiscoverHotMinutes = 60
	// 分钟桶从该分钟开始保留2小时。
	DiscoverHotBucketTTL = 2 * time.Hour
	// 首屏在同一个两分钟周期内共享榜单。
	DiscoverHotRefresh = 2 * time.Minute
	// 单次热榜 Redis 操作最多等待1秒。
	DiscoverHotRedisTimeout = time.Second
)

// 推荐候选的互动统计窗口。
const (
	// 以最近7天互动计算推荐候选的活跃度。
	DiscoverActivityWindow = 7 * 24 * time.Hour
)

// 互动排名权重。
const (
	// 点击权重，同一用户同一帖子在窗口内计一次。
	DiscoverClickWeight = 1.0
	// 当前有效点赞权重。
	DiscoverLikeWeight = 3.0
	// 当前有效收藏权重，同一用户多收藏夹计一次。
	DiscoverCollectWeight = 5.0
	// 有效评论用户权重，同一用户多条评论计一次。
	DiscoverCommentWeight = 4.0
)

// 不感兴趣反馈范围。
const (
	// 表示对单条帖子不感兴趣。
	DiscoverFeedbackPost = "post"
	// 表示对作者全部帖子不感兴趣，仅影响推荐。
	DiscoverFeedbackAuthor = "author"
)

// 创作者数据中心事件类型。
const (
	// 关注关系增减事件，增量为1或-1。
	CreatorAnalyticsFollower = "follower"
	// 成功分享事件，增量为1。
	CreatorAnalyticsShare = "share"
	// 数据中心埋点启用标记，不参与指标汇总。
	CreatorAnalyticsStarted = "started"
)

// 发现页后台事件处理目标。
const (
	// 搜索同步目标，兼容历史事件默认值。
	DiscoverTargetSearch int8 = 0
	// 关注收件箱分发目标。
	DiscoverTargetFeed int8 = 1
	// 帖子图片索引同步目标。
	DiscoverTargetImageSearch int8 = 2
)

// 帖子图片向量索引与搜索限制。
const (
	DiscoverImageVectorSize = 1024
	// 图片索引集合保留的模型标识点，媒体ID从1开始。
	DiscoverImageModelPointID uint64 = 0
	// 无模型标识的历史集合使用的初始模型。
	DiscoverImageLegacyModel = "qwen3-vl-embedding"
	// 已编码资源向量的缓存有效期。
	DiscoverImageVectorCacheTTL = 7 * 24 * time.Hour
	DiscoverImageQueryMaxBytes  = 10 * 1024 * 1024
	// 每次发现页图片搜索最多接收三张图片。
	DiscoverImageQueryLimit     = 3
	DiscoverImageMaxPixels      = 32 * 1000 * 1000
	DiscoverImageCandidateLimit = 100
	DiscoverImageResultLimit    = 20
	// AI聊天当前服务端上传并保存的图片类型，允许后续按会话引用。
	DiscoverSearchChatImageType = "ai_image"
	// 首版余弦分数下限，样本验收后标定。
	DiscoverImageMinScore float32 = 0.65
)

// 关注流默认分发策略。
const (
	// 未配置时作者升级为永久拉模式的粉丝阈值，单位人。
	DiscoverDistributionThreshold = 500
	// 未配置时收件箱候选保留窗口，单位天。
	DiscoverDistributionDays = 30
	// 新关注作者的推送作品可通过读取补充的时长，单位小时。
	DiscoverRecentFollowWindow = 24 * time.Hour
)

// 作者及作品的关注流分发方式，作者只升级不降级，作品保留发布时的模式。
const (
	// 普通作者作品写入粉丝收件箱。
	DiscoverFeedPush int8 = 0
	// 大作者及迁移前历史作品在读取时拉取。
	DiscoverFeedPull int8 = 1
)

// Redis关注收件箱的容量与操作时限，索引及完整性标记不设置过期时间。
const (
	// 每位用户最多保留200条近期帖子索引，新增时淘汰最旧成员。
	DiscoverInboxCapacity = 200
	// 请求内Redis读取或重建发布最多等待100毫秒。
	DiscoverInboxReadTimeout = 100 * time.Millisecond
	// 一次最多500人的分发写入最多等待2秒。
	DiscoverInboxWriteTimeout = 2 * time.Second
	// 重建锁最多保留10秒，防止进程中断后长期占用。
	DiscoverInboxBuildTimeout = 10 * time.Second
	// 收件箱键使用用户哈希标签，使同用户的相关键位于同一Redis分片。
	DiscoverInboxKeyPrefix = "discover:inbox:v1:"
)

// 帖子浏览量更新协程池。
const (
	// 浏览量更新的共用工作协程数量。
	DiscoverViewWorkers = 4
	// 浏览量更新队列的最大等待任务数。
	DiscoverViewQueueSize = 256
	// 单次浏览量更新超时。
	DiscoverViewTimeout = 5 * time.Second
)

// 图片索引后台任务日志。
const (
	// 后台任务连续失败时，告警至少间隔30秒。
	DiscoverImageIndexerWarnInterval = 30 * time.Second
)

// 发现页后台事件状态。
const (
	// 事件尚待投递Kafka。
	DiscoverEventPending int8 = 0
	// 事件已投递Kafka，尚待搜索同步或关注分发完成。
	DiscoverEventPublished int8 = 1
	// 事件处理已完成，重复消费直接跳过。
	DiscoverEventCompleted int8 = 2
)
