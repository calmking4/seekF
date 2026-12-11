<template>
  <el-dialog
    v-model="imageSearchOpen"
    title="以图搜帖"
    append-to-body
    align-center
    width="min(calc(100vw - 2rem), 30rem)"
    class="!rounded-2xl !p-0 !shadow-xl [&_.el-dialog\_\_headerbtn]:!right-2 [&_.el-dialog\_\_headerbtn]:!top-2 [&_.el-dialog\_\_headerbtn]:!size-10 [&_.el-dialog\_\_headerbtn]:grid [&_.el-dialog\_\_headerbtn]:place-items-center [&_.el-dialog\_\_headerbtn]:rounded-full [&_.el-dialog\_\_headerbtn]:hover:bg-slate-100"
    header-class="!m-0 !px-4 !py-4 !pr-14 border-b border-slate-100 sm:!pl-6"
    body-class="p-4 sm:p-6"
    @close="clearImages"
  >
    <template #header="{ titleId }">
      <h2 :id="titleId" class="text-base font-semibold leading-6 text-slate-900">以图搜帖</h2>
    </template>

    <div class="max-h-[min(70dvh,calc(100dvh-9rem))] space-y-4 overflow-y-auto p-1" :aria-busy="preparing">
      <input ref="imageInput" type="file" multiple accept="image/jpeg,image/png" class="sr-only" tabindex="-1" @change="selectImages" />
      <button
        v-if="!images.length"
        type="button"
        class="group flex w-full cursor-pointer flex-col items-center gap-3 rounded-xl border border-dashed border-slate-300 bg-slate-50 px-4 py-6 text-center hover:border-blue-400 hover:bg-blue-50/60 focus-visible:outline focus-visible:outline-2 focus-visible:outline-blue-500"
        @click="imageInput?.click()"
      >
        <span class="flex size-11 items-center justify-center rounded-xl bg-blue-100 text-blue-600" aria-hidden="true">
          <Icon name="mdi:image-plus-outline" class="text-2xl" />
        </span>
        <span class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium leading-5 text-white group-hover:bg-blue-700">选择图片</span>
        <span class="space-y-1 text-xs leading-5 text-slate-500">
          <span class="block text-sm text-slate-600">也可以直接粘贴图片</span>
          <span class="block">最多 3 张 JPEG 或 PNG，单张不超过 10 MB</span>
        </span>
      </button>

      <template v-else>
        <div class="flex flex-wrap items-center gap-3">
          <div v-for="(image, index) in images" :key="image.preview" class="relative">
            <button
              type="button"
              class="block size-14 overflow-hidden rounded-xl bg-slate-100 ring-1 ring-slate-200 focus-visible:outline focus-visible:outline-2 focus-visible:outline-blue-500 sm:size-16"
              :class="{ 'ring-2 !ring-blue-500 ring-offset-2': image === activeImage }"
              :aria-label="'预览第 ' + (index + 1) + ' 张图片'"
              :aria-pressed="image === activeImage"
              :disabled="preparing || editingCrop"
              @click="selectPreview(image)"
            >
              <img :src="image.crop?.preview ?? image.preview" alt="" class="size-full object-cover" />
            </button>
            <button
              type="button"
              class="absolute -right-1.5 -top-1.5 flex size-5 items-center justify-center rounded-full bg-slate-700 text-white ring-2 ring-white hover:bg-slate-900 focus-visible:outline focus-visible:outline-2 focus-visible:outline-blue-500"
              :aria-label="'移除第 ' + (index + 1) + ' 张图片'"
              :disabled="preparing || editingCrop"
              @click="removeImage(image)"
            ><Icon name="mdi:close" class="text-xs" /></button>
          </div>
          <button
            v-if="images.length < maxImages"
            type="button"
            aria-label="添加图片"
            title="添加图片"
            :disabled="preparing || editingCrop"
            class="flex size-14 items-center justify-center rounded-xl border border-dashed border-slate-300 text-slate-400 hover:border-blue-400 hover:text-blue-500 focus-visible:outline focus-visible:outline-2 focus-visible:outline-blue-500 sm:size-16"
            @click="imageInput?.click()"
          ><Icon name="mdi:plus" class="text-xl" /></button>
        </div>

        <div v-if="activeImage" class="overflow-hidden rounded-2xl bg-slate-50">
          <div class="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-xs text-slate-500">
            <span>{{ editingCrop ? '拖动裁剪框或边角调整范围' : activeImage.crop ? '已应用裁剪' : '搜索范围：原图' }}</span>
            <div v-if="!editingCrop" class="flex items-center gap-3">
              <button v-if="activeImage.crop" type="button" class="text-blue-600 hover:text-blue-800" :disabled="preparing" @click="restoreOriginal">恢复原图</button>
              <el-button size="small" :disabled="preparing" @click="startCrop">
                <Icon name="mdi:crop" class="mr-1 text-sm" />{{ activeImage.crop ? '重新裁剪' : '裁剪' }}
              </el-button>
            </div>
          </div>
          <div v-if="editingCrop" class="px-3 pb-3">
            <Cropper
              ref="cropper"
              :src="activeImage.preview"
              :canvas="cropCanvas"
              :default-size="activeImage.crop?.coordinates"
              :default-position="activeImage.crop?.coordinates"
              :move-image="false"
              :resize-image="false"
              class="h-64 overflow-hidden rounded-xl"
              @ready="cropReady = true"
              @error="onCropError"
            />
          </div>
          <div v-else class="px-3 pb-3 text-center">
            <div class="relative inline-block max-w-full overflow-hidden rounded-xl align-top">
              <img
                :src="activeImage.crop?.preview ?? activeImage.preview"
                alt="当前搜索图片"
                draggable="false"
                class="block max-h-64 max-w-full select-none"
                @error="imageError = '无法预览这张图片，请重新选择'"
              />
            </div>
          </div>
        </div>
      </template>

      <p v-if="imageError" class="text-sm text-red-600" role="alert">{{ imageError }}</p>
      <div v-if="editingCrop" class="flex flex-wrap items-center justify-end gap-2">
        <el-button :disabled="preparing" @click="stopEditingCrop">取消</el-button>
        <el-button type="primary" :disabled="!cropReady" :loading="preparing" @click="applyCrop">应用裁剪</el-button>
      </div>
      <div v-else-if="images.length" class="flex items-center justify-between gap-3">
        <span class="text-xs text-slate-500">已选 {{ images.length }} / {{ maxImages }} 张</span>
        <el-button type="primary" round :loading="preparing" @click="searchByImage">
          <Icon name="mdi:magnify" class="mr-1 text-base" /> 搜索帖子
        </el-button>
      </div>
    </div>
  </el-dialog>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { Cropper } from 'vue-advanced-cropper'
import 'vue-advanced-cropper/dist/style.css'

const imageSearchOpen = defineModel({ type: Boolean, required: true })
const searchFiles = useState('discover-image-search-files', () => shallowRef([]))
const maxImages = 3
const maxImageBytes = 10 * 1024 * 1024
const cropCanvas = { maxWidth: 1600, maxHeight: 1600, fillColor: '#fff' }
const imageInput = ref(null)
const cropper = ref(null)
const images = ref([])
const activeIndex = ref(0)
const activeImage = computed(() => images.value[activeIndex.value])
const preparing = ref(false)
const editingCrop = ref(false)
const cropReady = ref(false)
const imageError = ref('')

const clearImages = () => {
  for (const image of images.value) {
    URL.revokeObjectURL(image.preview)
    if (image.crop) URL.revokeObjectURL(image.crop.preview)
  }
  images.value = []
  activeIndex.value = 0
  imageError.value = ''
  preparing.value = false
  stopEditingCrop()
}
const addImages = files => {
  if (preparing.value || editingCrop.value || !files.length) return
  const valid = files.filter(file => ['image/jpeg', 'image/png'].includes(file.type) && file.size > 0 && file.size <= maxImageBytes)
  const remaining = maxImages - images.value.length
  imageError.value = valid.length < files.length ? '请选择不超过 10 MB 的 JPEG 或 PNG 图片' : ''
  if (valid.length > remaining) imageError.value = '每次最多搜索 3 张图片'
  for (const file of valid.slice(0, remaining)) {
    images.value.push({ file, preview: URL.createObjectURL(file), crop: null })
  }
}
const selectImages = event => {
  addImages(Array.from(event.target.files || []))
  event.target.value = ''
}
const pasteImages = event => {
  if (!imageSearchOpen.value || preparing.value || editingCrop.value) return
  const files = Array.from(event.clipboardData?.files || []).filter(file => file.type.startsWith('image/'))
  if (!files.length) return
  event.preventDefault()
  addImages(files)
}
const selectPreview = image => {
  activeIndex.value = images.value.indexOf(image)
  imageError.value = ''
}
const removeImage = image => {
  const index = images.value.indexOf(image)
  images.value.splice(index, 1)
  URL.revokeObjectURL(image.preview)
  if (image.crop) URL.revokeObjectURL(image.crop.preview)
  if (index < activeIndex.value || activeIndex.value >= images.value.length) {
    activeIndex.value = Math.max(0, activeIndex.value - 1)
  }
  imageError.value = ''
}

const startCrop = () => {
  imageError.value = ''
  cropReady.value = false
  editingCrop.value = true
}
const stopEditingCrop = () => {
  editingCrop.value = false
  cropReady.value = false
  imageError.value = ''
}
const onCropError = () => {
  cropReady.value = false
  imageError.value = '无法加载图片，请取消裁剪后重新选择'
}
const restoreOriginal = () => {
  const image = activeImage.value
  URL.revokeObjectURL(image.crop.preview)
  image.crop = null
  imageError.value = ''
}
const applyCrop = async () => {
  const image = activeImage.value
  if (!image || !editingCrop.value || !cropReady.value || preparing.value) return
  preparing.value = true
  imageError.value = ''
  try {
    const { canvas, coordinates } = cropper.value.getResult()
    const blob = canvas && await new Promise(resolve => canvas.toBlob(resolve, 'image/jpeg', 0.9))
    if (activeImage.value !== image || !imageSearchOpen.value) return
    if (!blob?.size || blob.size > maxImageBytes) {
      imageError.value = '无法应用裁剪，请调整选区后重试'
      return
    }
    const file = new File([blob], 'search.jpg', { type: 'image/jpeg' })
    const preview = URL.createObjectURL(file)
    if (image.crop) URL.revokeObjectURL(image.crop.preview)
    image.crop = { file, preview, coordinates }
    stopEditingCrop()
  } catch {
    if (activeImage.value === image) imageError.value = '无法应用裁剪，请调整选区后重试'
  } finally {
    if (activeImage.value === image) preparing.value = false
  }
}

const searchByImage = async () => {
  if (!images.value.length || preparing.value || editingCrop.value) return
  const selection = images.value
  preparing.value = true
  imageError.value = ''
  try {
    searchFiles.value = selection.map(image => image.crop?.file ?? image.file)
    imageSearchOpen.value = false
    await navigateTo({ path: '/discover/search', query: { image: '1' } })
  } catch {
    if (images.value === selection) imageError.value = '准备搜索图片失败，请重新选择'
  } finally {
    if (images.value === selection) preparing.value = false
  }
}

onMounted(() => document.addEventListener('paste', pasteImages))
onUnmounted(() => {
  document.removeEventListener('paste', pasteImages)
  clearImages()
})
</script>
