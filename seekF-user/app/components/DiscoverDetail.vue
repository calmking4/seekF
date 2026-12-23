<template>
  <Teleport to="body" :disabled="standalone">
    <Transition name="discover">
      <div v-if="show" :class="standalone ? 'discover-standalone' : 'discover-overlay'" @click.self="handleClose">
      <button v-if="!standalone && !isSupportLocked" type="button" aria-label="关闭详情" class="absolute right-4 top-4 z-10 flex h-8 w-8 items-center justify-center rounded-full bg-white/90 text-gray-600 focus-visible:ring-2 focus-visible:ring-blue-500" @click="handleClose"><Icon name="mdi:close" /></button>
      <div ref="dialogRef" class="note-card" :class="{ 'note-card--video': isVideoPost && !isSupportLocked, '!h-auto !w-[680px] !max-w-full !flex-col': isSupportLocked }" :style="isVideoPost ? { '--discover-video-width': videoWidth } : undefined" tabindex="-1" :role="standalone ? 'region' : 'dialog'" :aria-modal="standalone ? undefined : true" :aria-label="isSupportLocked ? '助力创作者' : detail?.title || item?.title || '动态详情'" @keydown="handleKeydown">
        <template v-if="isSupportLocked">
          <SupportPurchase v-if="detail?.user_id && !detailError" :key="`${auth.getUser()?.uuid || auth.getUser()?.Uuid}:${detail.user_id}`" :creator-id="detail.user_id" :nickname="detail.nickname" :avatar="detail.avatar" @paid="fetchDetail" @close="closeSupport" />
          <div v-else class="flex min-h-64 flex-col items-center justify-center gap-4 p-8 text-sm text-slate-500" role="status">
            <p>{{ detailError || '正在读取创作者信息…' }}</p>
            <button v-if="detailError" type="button" class="text-blue-500" @click="fetchDetail">重试</button>
            <button type="button" class="text-slate-400" @click="closeSupport">关闭</button>
          </div>
        </template>
        <template v-else>
        <!-- 图文沿用首张图的宽度，视频在封面和播放阶段共用同一栏宽。 -->
        <div
          ref="mediaContainerRef"
          class="image-container bg-gray-50"
          :class="{ 'image-container--locked': !isVideoPost && lockedWidthPx != null }"
          :style="!isVideoPost && lockedWidthPx != null ? { width: `${lockedWidthPx}px` } : undefined"
        >
          <!-- 视频播放 -->
          <div v-if="isVideoPost && !detailError" class="video-wrapper relative">
            <video
              v-if="videoSource"
              ref="videoRef"
              :key="videoSource"
              :src="videoSource"
              :poster="videoPoster || undefined"
              class="video-player"
              @loadeddata="revealVideo"
              @playing="revealVideo"
              @error="fetchDetail"
              controls
              preload="auto"
              playsinline
            >
              您的浏览器不支持视频播放
            </video>
            <img
              v-if="videoPoster && !videoRevealed"
              :src="videoPoster"
              alt=""
              class="pointer-events-none absolute inset-0 size-full bg-black object-contain"
            />
          </div>
          <!-- 图片轮播 -->
          <div v-else-if="detail?.urls?.length && detail?.media_type !== 1 && !imageError" class="carousel">
            <Transition name="carousel-fade" mode="out-in">
              <img
                :key="detail.urls[currentIndex]"
                :src="detail.urls[currentIndex]"
                :alt="detail.title"
                class="cover-image"
                :class="currentIndex > 0 ? 'cover-image--slide' : 'cover-image--first w-full h-full'"
                @load="onCarouselImageLoad"
                @error="onCarouselImageError"
              />
            </Transition>
            <!-- 左右切换箭头 -->
            <button type="button" aria-label="上一张图片"
              v-if="detail.urls.length > 1"
              class="carousel-arrow carousel-prev"
              @click.stop="prevImage"
            >
              <Icon name="mdi:chevron-left" />
            </button>
            <button type="button" aria-label="下一张图片"
              v-if="detail.urls.length > 1"
              class="carousel-arrow carousel-next"
              @click.stop="nextImage"
            >
              <Icon name="mdi:chevron-right" />
            </button>
            <!-- 页码指示器 -->
            <div v-if="detail.urls.length > 1" class="carousel-indicator">
              {{ currentIndex + 1 }}/{{ detail.urls.length }}
            </div>
          </div>
          <!-- 回退：单图 -->
          <img
            v-else-if="!detailError && item?.src && item?.type !== 'video' && !imageError"
            :src="item.src"
            :alt="item.title"
            class="cover-image cover-image--first w-full h-full"
            @load="onCarouselImageLoad"
            @error="onCarouselImageError"
          />
          <!-- 回退：无媒体 -->
          <div v-else class="image-content">
            <div class="text-bg">
              <span class="text-line">暂无内容</span>
            </div>
          </div>
        </div>

        <!-- 右侧内容区 -->
        <div ref="contentContainerRef" class="content-container">
          <!-- 作者信息（固定顶部） -->
          <div class="author-header">
            <button type="button" class="author-info" :disabled="!authorId" @click="goToAuthor">
              <el-avatar :size="40" :src="detail?.avatar || item?.avatar" />
              <span class="author-name">{{ detail?.nickname || item?.nickname || '匿名用户' }}</span>
            </button>
            <el-button
              v-if="!isSelf"
              :type="isFollowing ? 'default' : 'primary'"
              size="small"
              round
              class="follow-btn"
              :loading="followLoading"
              :disabled="!authorId || !detail"
              @click="toggleFollow"
            >{{ isFollowing ? '已关注' : '关注' }}</el-button>
          </div>

          <!-- 可滚动的中间区域 -->
          <div ref="commentScrollerRef" class="scroll-area">
            <div v-if="detailLoading && !detail" class="py-6 flex items-center justify-center text-sm text-gray-500" role="status"><Icon name="uil:spinner" class="animate-spin text-xl mr-2" />正在加载动态</div>
            <div v-if="detailError" class="py-6 text-center text-sm text-gray-500" role="alert"><p>{{ detailError }}</p><button type="button" class="mt-3 text-blue-500" @click="fetchDetail">重试</button></div>
            <template v-else>

            <!-- 帖子内容 -->
            <div class="post-content">
              <h3 class="post-title">{{ detail?.title || item?.title }}</h3>
              <p v-if="detail?.content" class="post-text">{{ detail.content }}</p>
              <div v-if="detail?.tags?.length" class="post-tags">
                <NuxtLink v-for="tag in detail.tags" :key="tag" class="tag" :to="'/discover/search?q=' + encodeURIComponent(tag)">#{{ tag }}</NuxtLink>
              </div>
              <p class="post-time">{{ detail?.created_at || '' }}</p>
            </div>

            <!-- 评论区 -->
            <div class="comment-section">
              <div class="flex items-center justify-between">
                <p class="comment-title">共 {{ detail?.comment_count ?? 0 }} 条评论</p>
                <button type="button" class="mb-[15px] inline-flex h-7 w-7 items-center justify-center rounded-full text-slate-400 transition-colors hover:bg-slate-100 hover:text-slate-500 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-blue-200 disabled:cursor-not-allowed disabled:opacity-50" :aria-label="commentsLoading ? '正在刷新评论' : '刷新评论'" :title="commentsLoading ? '正在刷新评论' : '刷新评论'" :aria-busy="commentsLoading" :disabled="!detail || commentsLoading || locatingComment || submitting" @click="fetchComments(true)">
                  <Icon name="mdi:refresh" class="text-lg" :class="{ 'animate-spin': commentsLoading }" />
                </button>
              </div>
              <div v-if="comments.length === 0 && !commentsLoading && !commentsError" class="no-comment">暂无评论</div>
              <div class="comment-item" v-for="c in comments" :key="c.uuid">
                <div class="comment-main" :data-comment-uuid="c.uuid" :class="commentHighlightClass(c.uuid)">
                  <div class="comment-avatar-col">
                    <span class="comment-author">{{ c.nickname }}</span>
                    <el-avatar :size="32" :src="c.avatar" />
                  </div>
                  <div class="comment-content-col">
                    <p class="comment-text">{{ c.content }}</p>
                    <p class="comment-time">{{ c.created_at }}</p>
                    <div class="comment-actions">
                      <button type="button" class="comment-like disabled:opacity-50" :aria-label="c.is_liked ? '取消评论点赞' : '点赞评论'" :aria-pressed="c.is_liked" :disabled="isPending(c.uuid, true)"
                        :class="{ 'liked': c.is_liked }"
                        @click.stop="toggleCommentLike(c)"
                      >
                        <Icon v-if="c.is_liked" name="mdi:heart" />
                        <Icon v-else name="mdi:heart-outline" />
                        {{ c.like_count }}
                      </button>
                      <button type="button" class="reply-btn" :disabled="submitting" @click="startReply(c)">回复</button>
                    </div>
                  </div>
                </div>
                <!-- 回复沿用独立分页；网格行过渡支持不同回复数量，收起时禁止隐藏内容获得焦点。 -->
                <button v-if="c.reply_count || c.replies?.length" type="button" class="ml-[42px] mt-3 inline-flex items-center gap-1 rounded-full bg-slate-50 px-2.5 py-1 text-xs text-slate-400 transition-colors hover:bg-slate-100 hover:text-slate-500 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-blue-200" :disabled="locatingComment" :aria-expanded="c.expanded" :aria-controls="'discover-replies-' + c.uuid" @click="toggleReplies(c)">
                  <span>{{ c.expanded ? '收起回复' : '展开 ' + c.reply_count + ' 条回复' }}</span>
                  <Icon name="mdi:chevron-down" class="text-sm transition-transform duration-200 motion-reduce:transition-none" :class="{ 'rotate-180': c.expanded }" />
                </button>
                <div :id="'discover-replies-' + c.uuid" class="grid transition-[grid-template-rows,opacity] duration-300 ease-out motion-reduce:transition-none" :class="c.expanded ? 'grid-rows-[1fr] opacity-100' : 'grid-rows-[0fr] opacity-0'" :aria-hidden="!c.expanded" :inert="!c.expanded">
                  <div class="min-h-0 overflow-hidden">
                    <div class="reply-list">
                      <p v-if="c.replyLoading && !c.replies.length" class="flex items-center gap-1.5 py-1 text-xs text-slate-400" role="status"><Icon name="uil:spinner" class="animate-spin" />正在加载回复...</p>
                      <div class="reply-item" v-for="reply in c.replies" :key="reply.uuid" :data-comment-uuid="reply.uuid" :class="commentHighlightClass(reply.uuid)">
                        <div class="comment-main">
                          <div class="comment-avatar-col">
                            <span class="comment-author">{{ reply.nickname }}</span>
                            <el-avatar :size="28" :src="reply.avatar" />
                          </div>
                          <div class="comment-content-col">
                            <p class="comment-text"><span v-if="reply.reply_to_nickname" class="reply-to">回复 {{ reply.reply_to_nickname }}：</span>{{ reply.content }}</p>
                            <p class="comment-time">{{ reply.created_at }}</p>
                            <div class="comment-actions">
                              <button type="button" class="comment-like disabled:opacity-50" :aria-label="reply.is_liked ? '取消评论点赞' : '点赞评论'" :aria-pressed="reply.is_liked" :disabled="isPending(reply.uuid, true)"
                                :class="{ 'liked': reply.is_liked }"
                                @click.stop="toggleCommentLike(reply)"
                              >
                                <Icon v-if="reply.is_liked" name="mdi:heart" />
                                <Icon v-else name="mdi:heart-outline" />
                                {{ reply.like_count }}
                              </button>
                              <button type="button" class="reply-btn" :disabled="submitting" @click="startReply(reply, c)">回复</button>
                            </div>
                          </div>
                        </div>
                      </div>
                      <p v-if="c.replyError" class="text-xs text-red-500" role="alert">{{ c.replyError }}</p>
                      <button v-if="c.replyHasMore || c.replyError" type="button" class="text-xs text-blue-500 disabled:opacity-50" :disabled="c.replyLoading || locatingComment" @click="loadReplies(c)">{{ c.replyLoading ? '正在加载回复...' : c.replyError ? '重试加载回复' : '加载更多回复' }}</button>
                    </div>
                  </div>
                </div>
              </div>
              <p v-if="locatingComment" class="py-2 text-center text-xs text-gray-400" role="status">正在定位评论...</p>
              <p v-if="commentLocationError" class="py-2 text-center text-xs text-gray-500" role="status">{{ commentLocationError }}<button v-if="commentLocationRetry" type="button" class="ml-2 text-blue-500" @click="locateInitialComment(detailVersion)">重试定位</button></p>
              <p v-if="commentsError" class="text-center text-xs text-red-500" role="alert">{{ commentsError }}</p>
              <button v-if="commentsHasMore || commentsError" type="button" class="w-full py-3 text-sm text-blue-500 disabled:opacity-50" :disabled="commentsLoading || locatingComment" @click="fetchComments()">{{ commentsLoading ? '正在加载评论...' : commentsError ? '重试加载评论' : '加载更多评论' }}</button>
            </div>
            </template>
          </div>

          <!-- 底部互动栏（固定底部） -->
          <div class="interaction-bar" :class="{ 'interaction-bar--active': showCommentInput }">
            <!-- 默认状态：输入提示 + 操作按钮 -->
            <button v-if="!showCommentInput" ref="commentPromptRef" type="button" class="input-area" :disabled="!detail" @click="openCommentInput">
              <span class="input-placeholder">说点什么...</span>
            </button>
            <div v-if="!showCommentInput" class="action-icons">
              <button type="button" class="action-item disabled:opacity-50" :aria-label="isLiked ? '取消点赞' : '点赞'" :aria-pressed="isLiked" :disabled="!detail || isPending(item?.id)" :class="{ 'liked': isLiked }" @click.stop="toggleLike">
                <Icon v-if="isLiked" name="solar:heart-angle-bold" />
                <Icon v-else name="mdi:heart-outline" />
                <span class="action-count">{{ likeCount }}</span>
              </button>
              <button type="button" class="action-item disabled:opacity-50" :aria-label="isCollected ? '取消收藏' : '收藏'" :disabled="!detail || collecting" :class="{ 'collected': isCollected }" @click.stop="toggleCollect">
                <Icon v-if="isCollected" name="mdi:bookmark" />
                <Icon v-else name="mdi:bookmark-outline" />
                <span class="action-count">{{ collectCount }}</span>
              </button>
              <button type="button" class="action-item" aria-label="写评论" :disabled="!detail" @click="openCommentInput">
                <Icon name="mdi:chat-outline" />
                <span class="action-count">{{ detail?.comment_count ?? 0 }}</span>
              </button>
              <button type="button" class="action-item" aria-label="复制分享链接" :disabled="!detail" @click="sharePost">
                <Icon name="ri:share-circle-fill" />
              </button>
            </div>

            <!-- 激活状态：输入框 + 发送/取消 -->
            <div v-if="showCommentInput" class="comment-input-wrapper">
              <div v-if="replyTarget" class="reply-hint">
                回复 {{ replyTarget.nickname }}
                <button type="button" class="cancel-reply" aria-label="取消回复" :disabled="submitting" @click="cancelReply">&times;</button>
              </div>
              <textarea
                ref="commentInputRef"
                v-model="commentText"
                class="comment-input"
                aria-label="评论内容"
                :disabled="submitting"
                :placeholder="replyTarget ? `回复 ${replyTarget.nickname}...` : '写评论...'"
                rows="3"
              ></textarea>
              <div class="comment-btn-group">
                <button
                  type="button"
                  class="ai-assist-btn"
                  :disabled="submitting"
                  :class="{ 'active': isAIComment }"
                  @click="toggleAIComment"
                >
                  <Icon name="mdi:robot-outline" /> @AI助手
                </button>
                <div class="comment-btn-right">
                  <button type="button" class="cancel-btn" :disabled="submitting" @click="closeCommentInput">取消</button>
                  <button
                    type="button"
                    class="send-btn"
                    :disabled="!detail || submitting || !commentText.trim()"
                    @click="submitComment"
                  >
                    {{ submitting ? '发送中...' : '发送' }}
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>
        </template>
      </div>
      </div>
    </Transition>

    <!-- 收藏夹选择弹窗 -->
    <CollectDialog
      v-if="!isSupportLocked"
      :visible="showCollectDialog"
      :post-uuid="props.item?.id || ''"
      @close="showCollectDialog = false"
      @collected="handleCollected"
    />
  </Teleport>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted, nextTick, watch } from 'vue'
import { mergeDiscoverPage, discoverMediaWidth, discoverPostCover } from '~/utils/discover'
import { locateDiscoverComment } from '~/utils/commentLocator'
const props = defineProps({ item: { type: Object, default: null }, standalone: Boolean })
const emit = defineEmits(['close', 'like-updated', 'collect-updated', 'follow-updated'])
const auth = useAuthState()
const route = useRoute()
const shareApiBase = useRuntimeConfig().public.apiBase
const { recordClick } = useDiscoverClick()
let clickRecorded = false
const show = ref(false)
const videoRef = ref(null)
const detail = ref(null)
const isSupportLocked = computed(() => (detail.value?.support_only ?? props.item?.support_only) === 1 && detail.value?.can_play !== true)
const isVideoPost = computed(() => detail.value
  ? detail.value.media_type === 1
  : props.item?.media_type === 1 || props.item?.type === 'video')
// 沿用卡片提供的封面或媒体尺寸；缺少尺寸时使用 16:9，首帧到达后也不重算宽度。
const videoWidth = computed(() => {
  const width = Number(props.item?.width)
  const height = Number(props.item?.height)
  const ratio = width > 0 && height > 0 && Number.isFinite(width / height) ? width / height : 16 / 9
  return `${80 * ratio}vh`
})
const videoPoster = computed(() => isVideoPost.value ? discoverPostCover(detail.value || props.item) : '')
const videoSource = computed(() => isVideoPost.value && detail.value?.can_play !== false ? detail.value?.urls?.[0] : undefined)
const videoRevealed = ref(false)
const detailLoading = ref(false)
const detailError = ref('')
const currentIndex = ref(0)
const imageError = ref(false)
const authorId = computed(() => detail.value?.user_id || props.item?.user_id || '')
const isSelf = computed(() => !!authorId.value && authorId.value === auth.getUser()?.uuid)
const isFollowing = ref(false)
const followLoading = ref(false)
const isLiked = ref(false)
const likeCount = ref(0)
const { setLike, isPending } = useDiscoverLike()
const isCollected = ref(false)
const collectCount = ref(0)
const collectedFolderUuid = ref('')
const showCollectDialog = ref(false)
const collecting = ref(false)
const showCommentInput = ref(false)
const commentText = ref('')
const commentInputRef = ref(null)
const replyTarget = ref(null)
const isAIComment = ref(false)
const submitting = ref(false)
const AI_PREFIX = '@AI助手 '
const comments = ref([])
const commentsPage = ref(1)
const commentsHasMore = ref(true)
const commentsLoading = ref(false)
const commentsError = ref('')
const commentsRetryReset = ref(false)
const commentScrollerRef = ref(null)
const locatingComment = ref(false)
const highlightedComment = ref('')
const commentHighlightVisible = ref(false)
let commentHighlightTimer
let commentHighlightCleanupTimer
// commentHighlightClass 使用不占布局空间的圆角浅灰底，避免高亮引起评论位移。
const commentHighlightClass = uuid => highlightedComment.value === uuid
  ? ["relative before:pointer-events-none before:absolute before:-inset-x-2 before:-inset-y-2 before:rounded-xl before:bg-[#f5f5f5] before:content-[''] before:transition-opacity before:duration-700 motion-reduce:before:transition-none [&>*]:relative", commentHighlightVisible.value ? 'before:opacity-100' : 'before:opacity-0']
  : ''
// clearCommentHighlight 清理高亮状态及计时器，防止关闭弹窗后残留回调。
const clearCommentHighlight = () => {
  clearTimeout(commentHighlightTimer)
  clearTimeout(commentHighlightCleanupTimer)
  highlightedComment.value = ''
  commentHighlightVisible.value = false
}
const commentLocationError = ref('')
const commentLocationRetry = ref(false)
const dialogRef = ref(null)
const mediaContainerRef = ref(null)
const contentContainerRef = ref(null)
const commentPromptRef = ref(null)
const lockedWidthPx = ref(null)
const firstMediaSize = ref(null)
let enterFrame
let mediaFrame
let mediaResizeObserver

// 首图决定左栏宽度，右侧继续使用原来的 480px 内容栏；不再各占一半。
const updateMediaWidth = () => {
  if (!dialogRef.value || !contentContainerRef.value || !firstMediaSize.value || disposed) return
  if (window.innerWidth < 768) { lockedWidthPx.value = null; return }
  const parent = dialogRef.value.parentElement
  const style = window.getComputedStyle(parent)
  const availableWidth = parent.clientWidth - (parseFloat(style.paddingLeft) || 0) - (parseFloat(style.paddingRight) || 0) - contentContainerRef.value.offsetWidth
  // 使用未受入场缩放影响的小数高度，避免 clientHeight 取整后让首图底部露出底色。
  const mediaHeight = parseFloat(window.getComputedStyle(dialogRef.value).height)
  lockedWidthPx.value = discoverMediaWidth(firstMediaSize.value, mediaHeight, availableWidth)
}

const scheduleMediaWidth = () => {
  cancelAnimationFrame(mediaFrame)
  mediaFrame = requestAnimationFrame(updateMediaWidth)
}

// 仅首图可以修改左栏宽度，后续图片完整显示并沿用首图的布局。
const onCarouselImageLoad = event => {
  if (currentIndex.value !== 0) return
  const image = event?.target
  if (!image?.naturalWidth || !image?.naturalHeight) return
  firstMediaSize.value = { width: image.naturalWidth, height: image.naturalHeight }
  scheduleMediaWidth()
}

// onCarouselImageError 仅记录当前图片失败，避免旧预览或上一张图片的迟到错误覆盖详情。
const onCarouselImageError = event => {
  const image = event?.target
  const activeSource = detail.value?.urls?.[currentIndex.value] || props.item?.src
  if (activeSource && (image?.currentSrc || image?.src) === activeSource) imageError.value = true
}

const revealVideo = event => {
  if (event.currentTarget === videoRef.value) videoRevealed.value = true
}

watch(videoSource, () => { videoRevealed.value = false }, { flush: 'sync' })

watch(() => [detail.value?.urls?.[0], props.item?.src, props.item?.id], () => {
  currentIndex.value = 0
  lockedWidthPx.value = null
  firstMediaSize.value = null
  imageError.value = false
})
let previousFocus
let disposed = false
let closeTimer
let detailVersion = 0

// 自动播放新打开的视频，浏览器禁止有声播放时尝试静音播放。
const autoplayVideo = async video => {
  if (!video || disposed || !show.value || videoRef.value !== video) return
  try {
    await video.play()
  } catch (error) {
    if (disposed || !show.value || videoRef.value !== video || error?.name === 'AbortError') return
    if (error?.name !== 'NotAllowedError') {
      videoRevealed.value = true
      return
    }
    video.muted = true
    try {
      await video.play()
    } catch {
      // 浏览器仍限制自动播放时，交回原生封面和播放按钮。
      if (!disposed && show.value && videoRef.value === video) videoRevealed.value = true
    }
  }
  if (disposed || !show.value || videoRef.value !== video) video.pause()
}

// 视频节点只在可播放的详情加载后出现，切换或移除时停止旧视频。
watch(videoRef, (video, previousVideo) => {
  previousVideo?.pause()
  void autoplayVideo(video)
}, { flush: 'post' })

const fetchDetail = async () => {
  if (!props.item?.id || detailLoading.value) return
  const wasSupportLocked = detail.value?.support_only === 1 && detail.value?.can_play === false
  const version = ++detailVersion
  clearCommentHighlight(); commentLocationError.value = ''; commentLocationRetry.value = false
  const viewerId = auth.getUser()?.uuid || auth.getUser()?.Uuid || ''
  detailLoading.value = true
  detailError.value = ''
  try {
    const response = await useApi$('/user/discover/detail', { body: { uuid: props.item.id }, retry: 0 })
    if (disposed || version !== detailVersion || viewerId !== (auth.getUser()?.uuid || auth.getUser()?.Uuid || '')) return
    if (response.code !== 200 || !response.data) throw new Error(response.message || '动态暂时无法访问')
    detail.value = response.data
    // 共用详情补齐个人主页、通知及分享链接入口，服务端按天去重。
    if (!clickRecorded) { clickRecorded = true; void recordClick(props.item.id, 'detail') }
    if (isSupportLocked.value) {
      comments.value = []; commentsHasMore.value = false
      showCommentInput.value = false; commentText.value = ''; replyTarget.value = null
      showCollectDialog.value = false
      return
    }
    // 在服务端确认当前作品由锁定变为可读后提示，兼容轮询、跨标签页通知和窗口焦点刷新。
    if (wasSupportLocked && response.data.support_only === 1 && response.data.can_play === true) ElMessage.success('支付成功，助力权益已生效')
    currentIndex.value = 0
    isLiked.value = !!response.data.is_liked
    likeCount.value = response.data.like_count || 0
    isCollected.value = !!response.data.is_collected
    collectCount.value = response.data.collect_count || 0
    fetchFollowState()
    if (isCollected.value) checkCollectedFolder()
    await fetchComments(true)
    if (disposed || version !== detailVersion) return
    await locateInitialComment(version)
    if (disposed || version !== detailVersion || !show.value) return
    if (props.item.initialReply) {
      const comment = props.item.initialReply
      startReply(comment, comment.parent_id ? { uuid: comment.parent_id } : undefined)
    }
  } catch (err) {
    if (!disposed && version === detailVersion) { detail.value = null; detailError.value = err?.data?.message || err?.message || '动态暂时无法访问，请稍后重试' }
  } finally {
    if (!disposed && version === detailVersion) detailLoading.value = false
  }
}
// 切换账号时重新读取当前权限，并立即移除上一账号的媒体地址。
watch(() => auth.getUser()?.uuid || auth.getUser()?.Uuid || '', () => {
  clickRecorded = false
  detailVersion++
  detail.value = null
  locatingComment.value = false; clearCommentHighlight(); commentLocationError.value = ''; commentLocationRetry.value = false
  comments.value = []; showCommentInput.value = false; commentText.value = ''; replyTarget.value = null; showCollectDialog.value = false
  detailLoading.value = false; commentsLoading.value = false
  if (!disposed && show.value) void fetchDetail()
})
const fetchFollowState = async () => {
  if (!authorId.value || isSelf.value) return
  followLoading.value = true
  try {
    const response = await useApi$('/user/follow/counts', { body: { user_id: authorId.value } })
    if (!disposed && response.code === 200) isFollowing.value = !!response.data?.is_following
  } catch (err) { console.error('获取作者关注状态失败:', err) }
  finally { if (!disposed) followLoading.value = false }
}
const toggleFollow = async () => {
  if (!authorId.value || followLoading.value) return
  followLoading.value = true
  try {
    const response = await useApi$('/user/follow/toggle', { body: { follow_user_id: authorId.value }, retry: 0 })
    if (disposed) return
    if (response.code !== 200) throw new Error('关注操作失败')
    isFollowing.value = !!response.data.is_followed
    emit('follow-updated', { userId: authorId.value, isFollowing: isFollowing.value })
  } catch (err) { if (!disposed) ElMessage.error(err?.data?.message || '关注操作失败，请稍后重试') }
  finally { if (!disposed) followLoading.value = false }
}
const goToAuthor = () => { if (authorId.value) { emit('close', 'author'); navigateTo('/user/' + encodeURIComponent(authorId.value) + (route.path === '/notification' ? '?from=notification' : '')) } }

const buildComment = comment => ({ ...comment, replies: [], expanded: false, replyPage: 1, replyHasMore: true, replyLoading: false, replyError: '' })
const fetchComments = async (reset = false) => {
  reset = reset || (!!commentsError.value && commentsRetryReset.value)
  if (!detail.value || isSupportLocked.value || !props.item?.id || commentsLoading.value || (!reset && !commentsHasMore.value && !commentsError.value)) return
  const version = detailVersion
  commentsLoading.value = true
  commentsError.value = ''
  const page = reset ? 1 : commentsPage.value
  try {
    const response = await useApi$('/user/discover/comment/threads', { body: { post_uuid: props.item.id, page, page_size: 20 }, retry: 0 })
    if (disposed || version !== detailVersion || isSupportLocked.value) return
    if (response.code !== 200 || !Array.isArray(response.data?.list)) throw new Error('获取评论失败')
    const list = response.data.list.map(buildComment)
    comments.value = reset ? list : mergeDiscoverPage(comments.value, list)
    commentsPage.value = page + 1
    commentsHasMore.value = !!response.data.has_more
    commentsRetryReset.value = false
  } catch (err) { if (!disposed && version === detailVersion) { commentsRetryReset.value = reset; commentsError.value = err?.data?.message || '获取评论失败，请重试' } }
  finally { if (!disposed && version === detailVersion) commentsLoading.value = false }
}
const loadReplies = async comment => {
  if (!detail.value || isSupportLocked.value || comment.replyLoading || !comment.replyHasMore) return
  const version = detailVersion
  comment.replyLoading = true
  comment.replyError = ''
  try {
    const response = await useApi$('/user/discover/comment/replies', { body: { post_uuid: props.item.id, parent_id: comment.uuid, page: comment.replyPage, page_size: 10 }, retry: 0 })
    if (disposed || version !== detailVersion || isSupportLocked.value) return
    if (response.code !== 200 || !Array.isArray(response.data?.list)) throw new Error('获取回复失败')
    comment.replies = mergeDiscoverPage(comment.replies, response.data.list)
    comment.replyPage++
    comment.replyHasMore = !!response.data.has_more
  } catch (err) { if (!disposed && version === detailVersion) comment.replyError = err?.data?.message || '获取回复失败，请重试' }
  finally { if (!disposed && version === detailVersion) comment.replyLoading = false }
}
const toggleReplies = comment => {
  if (locatingComment.value) return
  comment.expanded = !comment.expanded
  if (comment.expanded && comment.replyPage === 1) loadReplies(comment)
}

// locateInitialComment 加载通知目标所在的分页，展开回复并只滚动弹窗内容区。
const locateInitialComment = async version => {
  const target = props.item?.initialComment
  if (!target?.uuid || locatingComment.value || !detail.value || isSupportLocked.value) return
  locatingComment.value = true
  commentLocationError.value = ''; commentLocationRetry.value = false
  const isCurrent = () => !disposed && version === detailVersion && show.value && !isSupportLocked.value
  try {
    // 等待弹窗挂载，保持原入场和回复展开动画，完成后再计算最终滚动位置。
    await nextTick()
    await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
    if (!isCurrent()) return
    if (commentsError.value) await fetchComments()
    if (commentsError.value) throw new Error(commentsError.value)
    const found = await locateDiscoverComment({
      target, getComments: () => comments.value, hasMore: () => commentsHasMore.value, isCurrent,
      loadMore: async () => { await fetchComments(); if (commentsError.value) throw new Error(commentsError.value) },
      loadReplies: async root => { await loadReplies(root); if (root.replyError) throw new Error(root.replyError) }
    })
    if (!isCurrent()) return
    if (!found) { commentLocationError.value = '该评论已删除或暂不可见'; return }
    await nextTick()
    await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
    if (!isCurrent()) return
    const scroller = commentScrollerRef.value
    const element = Array.from(scroller?.querySelectorAll('[data-comment-uuid]') || []).find(node => node.dataset.commentUuid === target.uuid)
    if (!element || !scroller) return
    const replyPanel = element.closest('[id^="discover-replies-"]')
    const animations = [dialogRef.value, replyPanel].flatMap(node => node?.getAnimations?.() || [])
    await Promise.all(animations.map(animation => animation.finished.catch(() => {})))
    if (!isCurrent()) return
    const bounds = scroller.getBoundingClientRect()
    const commentBounds = element.getBoundingClientRect()
    const scale = bounds.height / scroller.clientHeight || 1
    const top = scroller.scrollTop + (commentBounds.top - bounds.top) / scale - Math.max(0, (scroller.clientHeight - commentBounds.height / scale) / 2)
    scroller.scrollTo({ top: Math.max(0, top), behavior: 'instant' })
    clearCommentHighlight()
    highlightedComment.value = target.uuid
    commentHighlightVisible.value = true
    // 定位完成后保留一秒，再用七百毫秒淡出，仅背景变化，文字与评论位置保持不变。
    commentHighlightTimer = setTimeout(() => {
      if (!isCurrent()) return
      commentHighlightVisible.value = false
      commentHighlightCleanupTimer = setTimeout(clearCommentHighlight, 700)
    }, 1000)
  } catch (err) {
    if (isCurrent()) { commentLocationError.value = err?.message || '评论定位失败，请重试'; commentLocationRetry.value = true }
  } finally {
    if (!disposed && version === detailVersion) locatingComment.value = false
  }
}
const updateCommentLike = result => {
  for (const comment of comments.value) {
    const target = comment.uuid === result.uuid ? comment : comment.replies.find(reply => reply.uuid === result.uuid)
    if (target) { Object.assign(target, result); return }
  }
}
// 评论点赞继续使用阶段一的幂等接口，样式沿用原模板。
const toggleCommentLike = async comment => {
  const result = await setLike(comment.uuid, comment.is_liked, true)
  if (result && !disposed) updateCommentLike({ uuid: comment.uuid, is_liked: result.is_liked, like_count: result.like_count })
}
const toggleLike = async () => {
  const result = await setLike(props.item?.id, isLiked.value)
  if (!result || disposed) return
  isLiked.value = result.is_liked
  likeCount.value = result.like_count
  emit('like-updated', { postId: props.item.id, likeCount: likeCount.value, isLiked: isLiked.value })
}
const checkCollectedFolder = async () => {
  try {
    const response = await useApi$('/user/discover/check-collected', { body: { post_uuid: props.item.id } })
    if (!disposed && response.code === 200) collectedFolderUuid.value = response.data?.folder_uuid || ''
  } catch (err) { console.error('检查收藏状态失败:', err) }
}
const toggleCollect = async () => {
  if (collecting.value) return
  if (!isCollected.value) { showCollectDialog.value = true; return }
  collecting.value = true
  try {
    if (!collectedFolderUuid.value) await checkCollectedFolder()
    if (!collectedFolderUuid.value) throw new Error('未找到收藏夹')
    const response = await useApi$('/user/discover/uncollect', { body: { post_uuid: props.item.id, folder_uuid: collectedFolderUuid.value }, retry: 0 })
    if (disposed) return
    if (response.code !== 200) throw new Error('取消收藏失败')
    isCollected.value = false
    collectCount.value = response.data.collect_count
    collectedFolderUuid.value = ''
    emit('collect-updated', { postId: props.item.id, collectCount: collectCount.value, isCollected: false })
  } catch (err) { if (!disposed) ElMessage.error(err?.data?.message || '取消收藏失败，请重试') }
  finally { if (!disposed) collecting.value = false }
}
const handleCollected = ({ collectCount: count, folderUuid }) => {
  isCollected.value = true
  collectCount.value = count
  collectedFolderUuid.value = folderUuid
  emit('collect-updated', { postId: props.item.id, collectCount: count, isCollected: true })
}
const prevImage = () => { currentIndex.value = (currentIndex.value - 1 + detail.value.urls.length) % detail.value.urls.length }
const nextImage = () => { currentIndex.value = (currentIndex.value + 1) % detail.value.urls.length }
watch(currentIndex, () => { imageError.value = false })
const openCommentInput = () => { showCommentInput.value = true; nextTick(() => commentInputRef.value?.focus()) }
const closeCommentInput = () => {
  if (submitting.value) return
  showCommentInput.value = false
  commentText.value = ''
  replyTarget.value = null
  isAIComment.value = false
  nextTick(() => commentPromptRef.value?.focus({ preventScroll: true }))
}
const cancelReply = () => { if (!submitting.value) replyTarget.value = null }
const startReply = (comment, parentComment) => {
  if (submitting.value) return
  replyTarget.value = { uuid: comment.uuid, userId: comment.user_id, nickname: comment.nickname, content: comment.content, parentUuid: parentComment?.uuid || comment.uuid, isReplyToTopLevel: !parentComment }
  openCommentInput()
}
const toggleAIComment = () => {
  if (submitting.value) return
  isAIComment.value = !isAIComment.value
  if (isAIComment.value && !commentText.value.startsWith(AI_PREFIX)) commentText.value = AI_PREFIX + commentText.value
  else if (!isAIComment.value && commentText.value.startsWith(AI_PREFIX)) commentText.value = commentText.value.slice(AI_PREFIX.length)
  nextTick(() => commentInputRef.value?.focus())
}
const submitComment = async () => {
  if (!detail.value || isSupportLocked.value || submitting.value || !props.item?.id || !commentText.value.trim()) return
  const version = detailVersion
  const text = commentText.value.trim()
  const aiComment = text.startsWith('@AI助手') || isAIComment.value
  const question = aiComment ? text.replace(/^@AI助手\s*/, '').trim() : ''
  if (aiComment && !question) { ElMessage.warning('请输入你的问题'); return }
  submitting.value = true
  const target = replyTarget.value
  const body = { post_uuid: props.item.id, content: text }
  if (target) {
    body.parent_id = target.parentUuid
    if (!target.isReplyToTopLevel) body.reply_to_user_id = target.userId
  }
  if (aiComment) { body.ai_question = question; body.reply_to_content = target?.content || '' }
  try {
    const response = await useApi$(aiComment ? '/user/discover/comment/ai' : '/user/discover/comment/add', { body, retry: 0 })
    if (disposed || version !== detailVersion || isSupportLocked.value) return
    if (response.code !== 200) throw new Error('评论发送失败')
    const comment = response.data
    if (comment?.uuid) {
      const normalized = { ...comment, reply_to_nickname: target && !target.isReplyToTopLevel ? target.nickname : comment.reply_to_nickname }
      if (target) {
        const parent = comments.value.find(item => item.uuid === target.parentUuid)
        if (parent) { parent.reply_count = (parent.reply_count || 0) + 1; parent.replies = mergeDiscoverPage(parent.replies, [normalized]); parent.expanded = true }
      } else comments.value = mergeDiscoverPage(comments.value, [buildComment(normalized)])
    }
    detail.value.comment_count = (detail.value.comment_count || 0) + 1
    submitting.value = false
    closeCommentInput()
    ElMessage.success(aiComment ? '评论已发送，AI助手稍后回复，可刷新评论查看' : '评论成功')
  } catch (err) { if (!disposed) ElMessage.error(err?.data?.message || '评论发送失败，请重试') }
  finally { if (!disposed) submitting.value = false }
}
const sharePost = async () => {
  const postId = props.item.id
  const owner = auth.getUser()?.uuid || auth.getUser()?.Uuid || ''
  const url = new URL('/discover/post/' + encodeURIComponent(postId), window.location.origin).href
  let shared = false
  try {
    await navigator.clipboard.writeText(url)
    shared = true
    ElMessage.success('分享链接已复制')
  } catch {
    // HTTP 或浏览器不支持剪贴板时，展示可手动复制的真实链接。
    try { await ElMessageBox.prompt('请复制下方链接，查看内容需要登录', '分享动态', { inputValue: url, confirmButtonText: '完成', cancelButtonText: '关闭', inputType: 'text' }); shared = true } catch { /* 用户关闭分享窗口。 */ }
  }
  if (shared && owner && owner === (auth.getUser()?.uuid || auth.getUser()?.Uuid || '')) {
    const requestKey = globalThis.crypto?.randomUUID?.() || 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, char => { const value = Math.floor(Math.random() * 16); return (char === 'x' ? value : (value & 3) | 8).toString(16) })
    // 埋点失败不影响已复制的链接，同一请求允许安全重试。
    try { await $fetch('/user/discover/share', { baseURL: shareApiBase, method: 'POST', credentials: 'include', body: { post_uuid: postId, request_key: requestKey }, retry: 0, timeout: 5000 }) } catch (err) { console.error('记录分享统计失败:', err) }
  }
}
const handleClose = () => {
  if (props.standalone || showCollectDialog.value) return
  show.value = false
  videoRef.value?.pause()
  clearCommentHighlight()
  clearTimeout(closeTimer)
  closeTimer = setTimeout(() => emit('close'), 300)
}
const closeSupport = () => props.standalone ? navigateTo('/discover') : handleClose()
const handleKeydown = event => {
  if (props.standalone || showCollectDialog.value) return
  if (event.key === 'Escape') { event.preventDefault(); handleClose() }
  if (event.key !== 'Tab') return
  const elements = [...dialogRef.value.querySelectorAll('button:not(:disabled), a[href], iframe, textarea:not(:disabled), input:not(:disabled), [tabindex="0"]')].filter(element => element.getClientRects().length)
  if (!elements.length) { event.preventDefault(); dialogRef.value.focus(); return }
  const first = elements[0], last = elements[elements.length - 1]
  if (event.shiftKey && (document.activeElement === first || document.activeElement === dialogRef.value)) { event.preventDefault(); last.focus() }
  else if (!event.shiftKey && (document.activeElement === last || document.activeElement === dialogRef.value)) { event.preventDefault(); first.focus() }
}
// 支付结果由后端确认后，重新读取仍在打开的作品权限。
const refreshSupportAccess = (event) => {
  if (event?.type === 'storage' && event.key !== 'seekf-support-confirmed') return
  if (!disposed && show.value && isSupportLocked.value && !detailLoading.value) void fetchDetail()
}
onMounted(() => {
  previousFocus = document.activeElement
  // 保留原来的下一帧入场，让遮罩和卡片缩放过渡能够生效。
  enterFrame = requestAnimationFrame(async () => {
    if (disposed) return
    show.value = true
    await nextTick()
    if (!props.standalone) dialogRef.value?.focus({ preventScroll: true })
    mediaResizeObserver = new ResizeObserver(scheduleMediaWidth)
    if (dialogRef.value?.parentElement) mediaResizeObserver.observe(dialogRef.value.parentElement)
    scheduleMediaWidth()
  })
  window.addEventListener('resize', scheduleMediaWidth)
  window.addEventListener('focus', refreshSupportAccess)
  window.addEventListener('storage', refreshSupportAccess)
  fetchDetail()
})
onUnmounted(() => {
  videoRef.value?.pause()
  clearCommentHighlight()
  disposed = true
  detailVersion++
  clearTimeout(closeTimer)
  cancelAnimationFrame(enterFrame)
  cancelAnimationFrame(mediaFrame)
  mediaResizeObserver?.disconnect()
  window.removeEventListener('resize', scheduleMediaWidth)
  window.removeEventListener('focus', refreshSupportAccess)
  window.removeEventListener('storage', refreshSupportAccess)
  if (!props.standalone && previousFocus?.isConnected) previousFocus.focus()
})
</script>

<style scoped>
.discover-overlay {
  position: fixed;
  inset: 0;
  z-index: 2000;
  background: rgba(0, 0, 0, 0.5);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}

.note-card {
  position: relative;
  display: flex;
  background: #fff;
  border-radius: 12px;
  overflow: hidden;
  height: 80vh;
  box-shadow: 0 8px 40px rgba(0, 0, 0, 0.15);
}

.note-card--video {
  width: min(100%, calc(480px + var(--discover-video-width)));
}

.image-container {
  flex: 1;
  min-width: 0;
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
}

.image-container--locked {
  flex: 0 0 auto;
  min-width: 0;
}

/* 视频播放器样式 */
.video-wrapper {
  width: 100%;
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  background: #000;
}

.video-player {
  width: 100%;
  height: 100%;
  object-fit: contain;
  outline: none;
}

.cover-image {
  display: block;
  object-fit: contain;
}

.cover-image--first {
  max-width: 100%;
  max-height: 100%;
}

/* 非首张：宽度铺满左侧栏，上下留白由容器 bg-gray-50 透出 */
.cover-image--slide {
  width: 100%;
  height: auto;
  max-height: 100%;
}

/* 轮播 */
.carousel {
  width: 100%;
  height: 100%;
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
}

.carousel-arrow {
  position: absolute;
  top: 50%;
  transform: translateY(-50%);
  width: 36px;
  height: 36px;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.85);
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  font-size: 20px;
  color: #333;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.15);
  transition: background 0.2s;
  z-index: 5;
}

.carousel-arrow:hover {
  background: #fff;
}

.carousel-prev {
  left: 12px;
}

.carousel-next {
  right: 12px;
}

.carousel-indicator {
  position: absolute;
  bottom: 12px;
  left: 50%;
  transform: translateX(-50%);
  background: rgba(0, 0, 0, 0.5);
  color: #fff;
  font-size: 12px;
  padding: 2px 10px;
  border-radius: 10px;
}

.image-content {
  background: #fff;
  border: 18px solid #fde6e9;
  border-radius: 12px;
  height: 100%;
  box-sizing: border-box;
  display: flex;
  align-items: center;
  justify-content: center;
  position: relative;
}

.text-bg {
  display: flex;
  flex-direction: column;
  align-items: center;
}

.text-line {
  font-size: 48px;
  font-weight: bold;
  line-height: 1.2;
  color: #ccc;
}

.content-container {
  flex-shrink: 0;
  width: 480px;
  display: flex;
  flex-direction: column;
}

.scroll-area {
  flex: 1;
  overflow-y: auto;
  padding: 0 20px;
  scrollbar-width: none;
}

.scroll-area::-webkit-scrollbar {
  display: none;
}

.author-header {
  flex-shrink: 0;
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 16px 20px;
  border-bottom: 1px solid #f0f0f0;
}

.author-info {
  display: flex;
  align-items: center;
  border: none;
  padding: 0;
  background: transparent;
  color: inherit;
  text-align: left;
  cursor: pointer;
}

.author-info:disabled {
  cursor: default;
}

.author-info:hover:not(:disabled) .author-name {
  color: #409eff;
}

.author-name {
  margin-left: 10px;
  font-size: 16px;
  font-weight: 500;
}

.follow-btn {
  border-radius: 20px;
  padding: 15px 30px;
}

.post-title {
  font-size: 18px;
  font-weight: 600;
  margin: 16px 0 10px 0;
}

.post-text {
  font-size: 14px;
  line-height: 1.8;
  color: #333;
  margin: 0 0 12px 0;
  white-space: pre-wrap;
}

.post-tags {
  margin: 10px 0;
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.tag {
  color: #60a5fa;
  font-size: 13px;
  background: #eff6ff;
  padding: 2px 10px;
  border-radius: 12px;
}

.post-time {
  font-size: 12px;
  color: #999;
  margin: 12px 0;
}

.comment-section {
  margin-top: 20px;
  padding-bottom: 16px;
}

.comment-title {
  font-size: 14px;
  color: #333;
  font-weight: 500;
  margin-bottom: 15px;
}

.no-comment {
  text-align: center;
  color: #999;
  font-size: 13px;
  padding: 20px 0;
}

.comment-item {
  margin-bottom: 16px;
}

.comment-main {
  display: flex;
  gap: 12px;
}

.comment-avatar-col {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.comment-author {
  font-size: 12px;
  color: #999;
  max-width: 48px;
  text-align: center;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.comment-content-col {
  flex: 1;
  min-width: 0;
  padding-top: 16px;
}

.reply-to {
  font-size: 14px;
  color: #999;
}

.comment-text {
  font-size: 14px;
  margin: 0;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}

.comment-time {
  font-size: 12px;
  color: #999;
  margin: 4px 0 0 0;
}

.comment-actions {
  font-size: 12px;
  color: #999;
  display: flex;
  align-items: center;
  gap: 16px;
  margin-top: 4px;
}

.comment-like {
  display: flex;
  align-items: center;
  gap: 4px;
  cursor: pointer;
}

.comment-like.liked {
  color: #ff2442;
}

.reply-btn {
  cursor: pointer;
}

.reply-btn:hover {
  color: #60a5fa;
}

.reply-list {
  margin-left: 42px;
  margin-top: 12px;
  padding-left: 12px;
  border-left: 2px solid #f0f0f0;
}

.reply-item {
  margin-bottom: 12px;
}

.reply-hint {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: #60a5fa;
  margin-bottom: 4px;
}

.cancel-reply {
  cursor: pointer;
  font-size: 14px;
  color: #999;
}

.cancel-reply:hover {
  color: #333;
}

.interaction-bar {
  flex-shrink: 0;
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 12px 20px;
  border-top: 1px solid #eee;
  transition: all 0.3s ease;
}

.interaction-bar--active {
  padding: 12px 20px;
}

.input-area {
  display: flex;
  align-items: center;
  background: #f5f5f5;
  border-radius: 20px;
  padding: 8px 15px;
  flex: 1;
  margin-right: 10px;
  cursor: text;
  transition: all 0.3s ease;
}

.input-placeholder {
  margin-left: 8px;
  color: #999;
  font-size: 14px;
}

.comment-input-wrapper {
  display: flex;
  flex-direction: column;
  flex: 1;
  gap: 8px;
  animation: slideUp 0.3s ease;
}

@keyframes slideUp {
  from {
    opacity: 0;
    transform: translateY(10px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

.comment-input {
  width: 100%;
  border: 1px solid #e5e7eb;
  border-radius: 12px;
  padding: 10px 15px;
  font-size: 14px;
  outline: none;
  transition: border-color 0.2s;
  box-sizing: border-box;
  resize: vertical;
  font-family: inherit;
  line-height: 1.5;
}

.comment-input:focus {
  border-color: #60a5fa;
}

.comment-btn-group {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
}

.comment-btn-right {
  display: flex;
  gap: 8px;
}

.ai-assist-btn {
  display: flex;
  align-items: center;
  gap: 4px;
  background: #f0f7ff;
  color: #60a5fa;
  border: 1px solid #bfdbfe;
  border-radius: 20px;
  padding: 6px 12px;
  font-size: 13px;
  cursor: pointer;
  transition: all 0.2s;
}

.ai-assist-btn:hover {
  background: #dbeafe;
}

.ai-assist-btn.active {
  background: #60a5fa;
  color: #fff;
  border-color: #60a5fa;
}

.cancel-btn {
  background: #f5f5f5;
  color: #666;
  border: none;
  border-radius: 20px;
  padding: 8px 16px;
  font-size: 14px;
  cursor: pointer;
  transition: background 0.2s;
}

.cancel-btn:hover {
  background: #e5e7eb;
}

.send-btn {
  background: #60a5fa;
  color: #fff;
  border: none;
  border-radius: 20px;
  padding: 8px 16px;
  font-size: 14px;
  cursor: pointer;
  transition: background 0.2s;
}

.send-btn:hover:not(:disabled) {
  background: #3b82f6;
}

.send-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.action-icons {
  display: flex;
  gap: 14px;
  font-size: 14px;
  color: #666;
  animation: fadeIn 0.3s ease;
}

@keyframes fadeIn {
  from {
    opacity: 0;
  }
  to {
    opacity: 1;
  }
}

.action-item {
  display: flex;
  align-items: center;
  gap: 4px;
  cursor: pointer;
  font-size: 20px;
  transition: color 0.2s;
}

.action-item:hover {
  color: #ff2442;
}

.action-item.liked {
  color: #ff2442;
}

.action-item.collected {
  color: #ff9500;
}

.action-count {
  font-size: 13px;
}

/* 弹窗动画 */
.discover-enter-active {
  transition: opacity 0.35s ease;
}

.discover-enter-active .note-card {
  transition: transform 0.35s cubic-bezier(0.34, 1.56, 0.64, 1),
              opacity 0.25s ease;
}

.discover-leave-active {
  transition: opacity 0.25s ease;
}

.discover-leave-active .note-card {
  transition: transform 0.25s cubic-bezier(0.4, 0, 1, 1),
              opacity 0.2s ease;
}

.discover-enter-from {
  opacity: 0;
}

.discover-enter-from .note-card {
  transform: scale(0.85);
  opacity: 0;
}

.discover-leave-to {
  opacity: 0;
}

.discover-leave-to .note-card {
  transform: scale(0.9);
  opacity: 0;
}

/* 图片轮播动画 */
.carousel-fade-enter-active {
  transition: opacity 0.3s ease;
}

.carousel-fade-leave-active {
  transition: opacity 0.2s ease;
}

.carousel-fade-enter-from {
  opacity: 0;
}

.carousel-fade-leave-to {
  opacity: 0;
}

/* 阶段一的独立详情沿用原卡片外观；仅保留已有的窄屏兼容。 */
.discover-standalone {
  display: flex;
  justify-content: center;
  max-width: 1200px;
  margin: 0 auto;
  padding: 20px;
}
.note-card { max-width: 100%; min-width: 0; outline: none; }
.content-container, .scroll-area { min-height: 0; }
@media (max-width: 767px) {
  .discover-overlay, .discover-standalone { padding: 12px; }
  .note-card { flex-direction: column; width: 100%; height: 85dvh; }
  .image-container { flex: 0 0 auto; width: 100% !important; height: 30dvh; }
  .content-container { flex: 1; width: 100%; }
}
@media (prefers-reduced-motion: reduce) {
  .discover-enter-active, .discover-leave-active,
  .discover-enter-active .note-card, .discover-leave-active .note-card,
  .carousel-fade-enter-active, .carousel-fade-leave-active { transition: none; }
}
</style>
