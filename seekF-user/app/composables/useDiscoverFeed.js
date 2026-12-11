import { ref, computed, onScopeDispose } from 'vue'
import { normalizeDiscoverPost, mergeDiscoverPage } from '~/utils/discover'

// 首页和搜索页共用分页、失败重试与过期响应保护。
export function useDiscoverFeed(getKeyword, getChannel, getAuthor, onLoaded, getImageFiles) {
  const items = ref([])
  const loading = ref(false)
  const error = ref('')
  const noMore = ref(false)
  const page = ref(1)
  const total = ref(0)
  const cursor = ref('')
  const hasFollowing = ref(false)
  const failedImages = ref([])
  const resetRequired = ref(false)
  const hiddenPosts = new Set()
  const hiddenAuthors = new Set()
  const pageSize = 12
  let generation = 0
  let controller = null
  const initialLoading = computed(() => loading.value && items.value.length === 0)

  const loadMore = async () => {
    if (loading.value || noMore.value) return
    const requestGeneration = generation
    const keyword = getKeyword?.() || ''
    const imageFiles = getImageFiles?.()
    if (imageFiles ? !imageFiles.length : getKeyword && !keyword.trim()) { noMore.value = true; return }
    controller = new AbortController()
    loading.value = true
    error.value = ''
    try {
      let endpoint, body
      if (imageFiles) {
        endpoint = '/user/discover/search/image'
        body = new FormData()
        for (const file of imageFiles) body.append('image', file)
      } else if (getKeyword) {
        endpoint = '/user/discover/search'
        body = { page: page.value, page_size: pageSize, keyword }
      } else {
        endpoint = '/user/discover/feed'
        const channel = getChannel?.()
        body = {
          cursor: cursor.value, page_size: pageSize,
          source: ['following', 'recommended', 'hot'].includes(channel) ? channel : 'all',
          ...(channel === 'following' && getAuthor?.() ? { author_uuid: getAuthor() } : {}),
          ...(channel === 'image' ? { media_type: 0 } : channel === 'video' ? { media_type: 1 } : {}),
        }
      }
      const response = await useApi$(endpoint, { body, signal: controller.signal, retry: 0 })
      if (requestGeneration !== generation) return
      if (response.code !== 200 || !response.data || (response.data.list != null && !Array.isArray(response.data.list))) {
        throw new Error(response.message || '获取内容失败，请稍后重试')
      }
      if (!imageFiles && !getKeyword && (!Array.isArray(response.data.list) || typeof response.data.has_more !== 'boolean' || typeof response.data.next_cursor !== 'string' || typeof response.data.has_following !== 'boolean' || (response.data.has_more && (!response.data.next_cursor || response.data.next_cursor === cursor.value || !response.data.list?.length)))) {
        throw new Error('获取内容失败，请稍后重试')
      }
      // 反馈保存时可能已有翻页请求在途，本地也过滤晚到结果，避免内容重新出现。
      const list = (response.data.list || []).map(normalizeDiscoverPost).filter(post => !hiddenPosts.has(post.id) && !hiddenAuthors.has(post.user_id))
      items.value = mergeDiscoverPage(items.value, list)
      total.value = Number(response.data.total) || 0
      if (imageFiles) {
        noMore.value = true
        failedImages.value = response.data.failed_images || []
      } else if (getKeyword) {
        page.value++
        noMore.value = list.length === 0 || list.length < pageSize || items.value.length >= total.value
      } else {
        cursor.value = response.data.next_cursor
        noMore.value = !response.data.has_more
        hasFollowing.value = response.data.has_following
        onLoaded?.()
      }
    } catch (err) {
      if (requestGeneration !== generation) return
      resetRequired.value = err?.statusCode === 410 || err?.data?.code === 410
      error.value = err?.data?.message || '获取内容失败，请稍后重试'
    } finally {
      if (requestGeneration === generation) loading.value = false
    }
  }

  const reset = () => {
    generation++
    controller?.abort()
    items.value = []
    page.value = 1
    cursor.value = ''
    hasFollowing.value = false
    failedImages.value = []
    total.value = 0
    noMore.value = false
    error.value = ''
    resetRequired.value = false
    hiddenPosts.clear()
    hiddenAuthors.clear()
    loading.value = false
    return loadMore()
  }

  const updateLike = ({ postId, likeCount, isLiked }) => {
    const item = items.value.find(post => post.id === postId)
    if (item) { item.likeCount = likeCount; item.isLiked = isLiked }
  }
  const applyFeedback = ({ post_uuid, author_uuid, target_type }) => {
    if (target_type === 'author') hiddenAuthors.add(author_uuid)
    else hiddenPosts.add(post_uuid)
    items.value = items.value.filter(post => !hiddenPosts.has(post.id) && !hiddenAuthors.has(post.user_id))
    if (!loading.value && !noMore.value && items.value.length < pageSize) void loadMore()
  }
  onScopeDispose(() => { generation++; controller?.abort() })
  return { items, loading, initialLoading, error, noMore, total, hasFollowing, failedImages, resetRequired, loadMore, reset, updateLike, applyFeedback }
}
