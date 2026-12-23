# 发现页信息流

发现页的五个频道共用 `POST /user/discover/feed`。首屏传空 `cursor`，继续滚动时传上次的 `next_cursor`。服务端返回 `list`、`has_more`、`next_cursor` 和 `has_following`。所有频道都要求登录，并按请求时的帖子状态、公开范围和拉黑关系筛选作品。

| 频道 | 请求参数 | 内容与顺序 |
| --- | --- | --- |
| 推荐 | `source=recommended` | 根据当前用户的互动兴趣、关注关系和候选活跃度排序 |
| 图文 | `source=all`，`media_type=0` | 公开图文，按发布时间倒序 |
| 视频 | `source=all`，`media_type=1` | 公开视频，按发布时间倒序 |
| 热榜 | `source=hot` | 最近 60 个分钟桶内累计热度最高的公开作品，包含图文和视频 |
| 关注 | `source=following` | 已关注作者的公开作品，按发布时间倒序，可用 `author_uuid` 只看一位作者 |

图文、视频和关注使用发布时间、帖子 ID 作为翻页边界，同一时间发布的帖子按 ID 倒序。推荐与热榜使用排名快照和候选偏移量翻页。

## 各频道依赖的表和技术

| 频道 | 参与选帖、排序或分发的 MySQL 表 | 数据如何进入列表 |
| --- | --- | --- |
| 图文、视频 | `discover_post`、`user_block` | MySQL 按 `media_type` 和可见性过滤，按 `(created_at, id)` 倒序做游标分页。 |
| 推荐 | `discover_post`、`discover_click`、`discover_like`、`discover_collection`、`discover_comment`、`user_follow`、`discover_feedback`、`user_block` | MySQL 聚合互动并召回候选，Go 按标签兴趣、活跃度、新鲜度和关注关系打分，Redis 保存当前用户的候选顺序。 |
| 热榜 | `discover_post`、`user_block` 用于回表和可见性校验。四张互动表 `discover_click`、`discover_like`、`discover_collection`、`discover_comment` 提供计分记录。 | 互动提交后更新 Redis 分钟 ZSet，首屏用 Lua 和 `ZUNIONSTORE` 生成排名快照，然后按帖子 UUID 批量查 MySQL。 |
| 关注 | `discover_post`、`user_follow`、`user_info`、`user_block`、`discover_outbox` | 单作者直接查 MySQL。全部作者合并 MySQL 拉取结果与 Redis 收件箱。收件箱由 Kafka 消费者按 Outbox 任务写入。 |

### 表中存放的数据

| MySQL 表 | 与 Feed 有关的数据 |
| --- | --- |
| `discover_post` | 帖子 ID、UUID、作者、发布状态、公开范围、发布时间、媒体类型、标签和关注分发模式。推荐从 `tags` 读取标签，图文和视频用 `media_type` 区分。 |
| `discover_click` | 用户、帖子 UUID、北京时间点击日期和点击时间。同一用户对同一帖子每天最多一条。 |
| `discover_like`、`discover_collection` | 用户对目标的点赞和收藏记录、目标 UUID 和互动时间。收藏可分属多个收藏夹，计分时按用户和帖子去重。 |
| `discover_comment` | 评论人、帖子 ID、评论时间和删除状态。评论通过 `post_id` 关联 `discover_post.id`，其余三类互动通过帖子 UUID 关联。 |
| `user_follow` | 用户与作者的关注关系。推荐用它召回候选和加分，关注流用它选帖和分发，`last_seen_post_id` 记录该用户对这位作者的已查看边界。 |
| `discover_feedback` | 当前用户对某篇帖子或某位作者的「不感兴趣」记录，用于推荐频道。 |
| `user_block` | 拉黑关系。当前用户拉黑的作者从列表中排除。关注流的 Redis 混合查询也排除反向拉黑的作者。其余查询返回的反向拉黑帖子在组装卡片时显示为占位。 |
| `user_info` | 作者昵称、头像以及关注分发模式。 |
| `discover_outbox` | 待投递或重试的分发任务，包含帖子 UUID、版本和处理状态。 |

各频道组装卡片时还会批量读取 `discover_media` 和 `file_asset` 补齐媒体与封面，通过 `user_info` 补齐作者资料，并从 `discover_like`、`discover_collection` 读取当前用户的按钮状态。助力专享作品的观看资格从 `support_entitlement` 查询。

## 图文和视频

两个频道共用 MySQL 查询，分别按 `discover_post.media_type` 的 `0`、`1` 取公开作品。服务端使用上一页末项的 `created_at` 和 `id` 查询更早的作品。

## 推荐

1. **计算兴趣。** MySQL 用 `UNION ALL` 合并当前用户最近 30 天的点击、有效点赞、收藏和评论，关联帖子的标签。Go 累加并归一化标签权重，取权重最高的 10 个标签用于召回。
2. **召回候选。** MySQL 分别查询按时间排序的作品、近 7 天活跃作品，以及命中兴趣标签或由已关注作者发布的作品。近 7 天活跃度由四张互动表按用户去重后加权得到，标签匹配使用 `JSON_CONTAINS`。
3. **排序和分页。** Go 合并去重后按活跃度、兴趣匹配、新鲜度和关注关系打分，并尽量错开相邻的相同作者和首标签。首屏将候选 UUID 的顺序写入 Redis。

推荐首屏会保存一轮候选顺序，后续页继续使用这一顺序。每页都会应用当前的帖子和作者级「不感兴趣」反馈，过滤后继续向后取候选。缺少兴趣和关注信号，或首屏无法生成排名时，使用仍包含负反馈过滤的时间流。排名会话有效期为 30 分钟，过期后需刷新。

## 热榜

每种媒体类型每分钟使用一个 Redis ZSet。成员是帖子 UUID，分数是这一分钟的有效互动得分。主动点击计 1 分、帖子点赞计 3 分、收藏计 5 分、评论计 4 分。作者对自己作品的互动、对评论点赞和 AI 助手评论不计分。点击按北京时间每天去重。同一用户对同一帖子的多次有效评论、多个收藏夹的收藏各计一次，分数归到最近一条有效记录所在的分钟。取消点赞或收藏时，从原互动分钟撤回旧分，仍有有效收藏时改用剩余收藏中最近的一条。

**时间过去本身不会让累计 ZSet 分数下降。** 榜单每次生成时，只聚合当前分钟和之前 59 分钟的桶。比如同一帖子在 12:00 得到 30 分、12:40 得到 10 分，13:01 重新聚合时只计后面的 10 分。每个桶保留 2 小时，是否计入热榜由聚合窗口决定。

互动先提交 MySQL，成功后由 Go 服务直接更新 Redis，用 Lua 扣除旧分钟桶的分数、写入新分钟桶的分数。Redis 写失败会记录日志，已提交的互动照常返回，榜单可能缺少这次更新。热榜从开始接收新互动时积累分数，冷启动或互动较少时可能出现空榜。

首屏先找当前两分钟周期内可复用的快照。缓存未命中时，同一 Go 进程的 `singleflight` 按周期和媒体类型合并快照生成。同组请求共用一次 Redis 复查、`ZUNIONSTORE` 聚合、非正分过滤和快照发布。每个请求拿到候选顺序后，各自批量查 MySQL 核查当前权限并组装结果。

快照最多包含 200 条候选。首屏为本轮浏览保存 30 分钟的会话，后续页沿用该快照和候选偏移量。新榜单发布后，已打开的会话继续按原顺序取候选，同时过滤已下架或当前不可见的帖子。首屏读取或聚合出错时使用时间流，分页会话或快照过期后需刷新。

## 关注

关注流按时间展示当前关注作者的公开作品。选择某个关注作者时，直接从 MySQL 查询该作者的作品，并检查当前关注关系和可见权限。

### 新帖怎么写入收件箱

公开作品满足分发条件时，服务端在保存作品的同一 MySQL 事务中写入 `discover_outbox`。后台投递器将任务投递到 Kafka 的 `discover_feed_events`。消费者读取作品当前版本，通过 `user_follow` 查粉丝，再把普通作者的新帖写入粉丝的 Redis ZSet。成员是帖子 ID，分数是发布时间，每个收件箱保留最多 200 条帖子索引。分发和任务状态更新成功后，消费者才提交 Kafka 位点。

作者分发模式保存在 `user_info.feed_mode`，单篇作品的分发模式保存在 `discover_post.feed_mode`。达到配置的粉丝阈值时使用拉取模式。当前配置的阈值是 500 人，收件箱链路覆盖最近 30 天。

### 查看全部关注作者

服务端从 Redis 收件箱取普通作者的新帖索引，再从 MySQL 补充拉取模式作者的作品，以及最近 24 小时内新关注作者在收件箱覆盖范围内的作品。MySQL 合并三路候选、去重并按发布时间和 ID 排序。Redis 收件箱未就绪时会尝试重建。Redis 不可用、候选不足、翻到收件箱覆盖范围以外，或查询期间收件箱发生变化时，从 MySQL 查询完整关注流，包括更早的历史作品。

关注栏单独统计有未查看作品的作者数。查看某位作者后，服务端确认到这一轮返回的作品边界，确认期间新发布的作品仍保留为未查看。

## 源码入口

| 职责 | 源码 |
| --- | --- |
| 频道路由、时间流和排名分页、热榜聚合 | [discover_feed_service.go](../internal/services/user_service/discover_feed_service.go) |
| 推荐兴趣和候选 SQL | [discover_ranking_dao.go](../internal/dao/user_dao/discover_ranking_dao.go) |
| 互动入库和热榜更新 | [discover_interaction_service.go](../internal/services/user_service/discover_interaction_service.go)、[discover_feed_service.go](../internal/services/user_service/discover_feed_service.go) |
| 关注 Outbox 投递、Kafka 消费和 Redis 收件箱 | [discover_outbox_service.go](../internal/services/user_service/discover_outbox_service.go)、[discover_distribution_service.go](../internal/services/user_service/discover_distribution_service.go) |
