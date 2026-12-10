<template>
  <el-dialog v-model="imageSearchOpen" title="以图搜帖" append-to-body width="min(96vw, 56rem)" @close="clearImageSearch">
    <div class="space-y-4" :aria-busy="imageSearching">
      <div class="flex flex-wrap items-center gap-3">
        <input ref="imageInput" type="file" accept="image/jpeg,image/png" class="sr-only" tabindex="-1" @change="selectSearchImage" />
        <el-button :disabled="imageSearching" @click="imageInput?.click()">{{ searchImage ? '重新选图' : '选择图片' }}</el-button>
        <el-button v-if="crop" :disabled="imageSearching" @click="crop = null">取消裁剪</el-button>
        <el-button type="primary" :loading="imageSearching" :disabled="!searchImage || !imageReady" @click="searchByImage">搜索帖子</el-button>
      </div>
      <div v-if="imagePreview" class="text-center">
        <p class="mb-2 text-sm text-gray-500">可拖动框选要搜索的区域</p>
        <div class="relative inline-block max-w-full overflow-hidden rounded-lg align-top">
          <img ref="previewNode" :src="imagePreview" alt="待搜索的图片" draggable="false" class="block max-h-64 max-w-full touch-none select-none" :class="imageSearching ? '' : 'cursor-crosshair'" @load="imageReady = true" @error="imageError = '无法预览这张图片'" @pointerdown="startCrop" @pointermove="updateCrop" @pointerup="finishCrop" @pointercancel="finishCrop" />
          <div v-if="crop" class="pointer-events-none absolute border-2 border-blue-400" :style="cropStyle" />
        </div>
      </div>
      <p v-if="imageError" class="text-sm text-red-600" role="alert">{{ imageError }}</p>
      <template v-if="imageResults">
        <p class="text-sm text-gray-500" role="status">{{ imageResults.length ? '找到 ' + imageResults.length + ' 篇相关帖子' : '未找到相关帖子' }}</p>
        <div v-if="imageResults.length" class="max-h-[45vh] overflow-y-auto">
          <DiscoverPostGrid :posts="imageResults" source="search" @open="openImageResult" @like-updated="updateImageResultLike" />
        </div>
      </template>
    </div>
  </el-dialog>
</template>

<script setup>
import { computed, onUnmounted, ref } from 'vue'
import { normalizeDiscoverPost } from '~/utils/discover'

const imageSearchOpen = defineModel({ type: Boolean, required: true })
const imageInput = ref(null)
const previewNode = ref(null)
const searchImage = ref(null)
const imagePreview = ref('')
const imageReady = ref(false)
const imageSearching = ref(false)
const imageResults = ref(null)
const imageError = ref('')
const crop = ref(null)
let cropStart = null
let imageRequest
const cropStyle = computed(() => ({
  left: `${crop.value.left * 100}%`, top: `${crop.value.top * 100}%`,
  width: `${crop.value.width * 100}%`, height: `${crop.value.height * 100}%`,
}))

const clearImageSearch = () => {
  imageRequest?.abort()
  imageRequest = null
  if (imagePreview.value) URL.revokeObjectURL(imagePreview.value)
  searchImage.value = null
  imagePreview.value = ''
  imageReady.value = false
  imageSearching.value = false
  imageResults.value = null
  imageError.value = ''
  crop.value = null
  cropStart = null
}
const selectSearchImage = event => {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  clearImageSearch()
  if (!['image/jpeg', 'image/png'].includes(file.type) || file.size > 10 * 1024 * 1024) {
    imageError.value = '请选择不超过 10 MB 的 JPEG 或 PNG 图片'
    return
  }
  searchImage.value = file
  imagePreview.value = URL.createObjectURL(file)
}
const imagePoint = event => {
  const rect = event.currentTarget.getBoundingClientRect()
  return {
    x: Math.min(1, Math.max(0, (event.clientX - rect.left) / rect.width)),
    y: Math.min(1, Math.max(0, (event.clientY - rect.top) / rect.height)),
  }
}
const startCrop = event => {
  if (imageSearching.value || !imageReady.value || !event.isPrimary || event.button !== 0) return
  event.currentTarget.setPointerCapture(event.pointerId)
  cropStart = imagePoint(event)
  crop.value = null
}
const updateCrop = event => {
  if (!cropStart || !event.isPrimary) return
  const point = imagePoint(event)
  crop.value = {
    left: Math.min(point.x, cropStart.x), top: Math.min(point.y, cropStart.y),
    width: Math.abs(point.x - cropStart.x), height: Math.abs(point.y - cropStart.y),
  }
}
const finishCrop = event => {
  if (!cropStart || !event.isPrimary) return
  if (event.type === 'pointerup') updateCrop(event)
  cropStart = null
  if (event.type === 'pointercancel' || crop.value?.width < 0.02 || crop.value?.height < 0.02) crop.value = null
}
const croppedSearchImage = async () => {
  if (!crop.value) return searchImage.value
  const { left, top, width, height } = crop.value
  const image = previewNode.value
  const w = Math.max(1, Math.floor(width * image.naturalWidth))
  const h = Math.max(1, Math.floor(height * image.naturalHeight))
  const scale = Math.min(1, 1600 / Math.max(w, h))
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(w * scale))
  canvas.height = Math.max(1, Math.round(h * scale))
  const context = canvas.getContext('2d')
  context.fillStyle = '#fff'
  context.fillRect(0, 0, canvas.width, canvas.height)
  context.drawImage(image, Math.floor(left * image.naturalWidth), Math.floor(top * image.naturalHeight), w, h, 0, 0, canvas.width, canvas.height)
  const blob = await new Promise(resolve => canvas.toBlob(resolve, 'image/jpeg', 0.9))
  if (!blob) throw new Error('裁剪图片失败，请重新选图')
  return new File([blob], 'search.jpg', { type: 'image/jpeg' })
}
const searchByImage = async () => {
  if (!searchImage.value || !imageReady.value || imageSearching.value) return
  const request = new AbortController()
  imageRequest = request
  imageSearching.value = true
  imageError.value = ''
  imageResults.value = null
  try {
    const file = await croppedSearchImage()
    if (request.signal.aborted) return
    const body = new FormData()
    body.append('image', file)
    const response = await useApi$('/user/discover/search/image', { body, retry: 0, signal: request.signal })
    if (request.signal.aborted) return
    if (response.code !== 200 || !Array.isArray(response.data?.list)) throw new Error(response.message || '图片搜索失败，请稍后重试')
    imageResults.value = response.data.list.map(normalizeDiscoverPost)
  } catch (error) {
    if (!request.signal.aborted) imageError.value = error.data?.message || error.message || '图片搜索失败，请稍后重试'
  } finally {
    if (imageRequest === request) {
      imageRequest = null
      imageSearching.value = false
    }
  }
}
const openImageResult = post => {
  imageSearchOpen.value = false
  return navigateTo('/discover/post/' + encodeURIComponent(post.id))
}
const updateImageResultLike = ({ postId, likeCount, isLiked }) => {
  const post = imageResults.value?.find(item => item.id === postId)
  if (post) Object.assign(post, { likeCount, isLiked })
}
onUnmounted(clearImageSearch)
</script>
