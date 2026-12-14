<template>
  <template v-if="src && !failed">
    <div v-if="!ready" class="absolute inset-0" :class="placeholderClass" aria-hidden="true">
      <canvas v-if="blurHash" ref="blurCanvas" width="32" height="32" class="size-full" />
    </div>
    <img
      :key="src"
      ref="coverImage"
      :src="src"
      :alt="alt"
      class="absolute inset-0 h-full w-full object-cover"
      :class="{ 'opacity-0': !ready }"
      loading="lazy"
      decoding="async"
      @load="revealCover($event.currentTarget)"
      @error="failed = true"
    />
  </template>
  <slot v-else />
</template>

<script setup>
import { ref, watch } from 'vue'
import { decode } from 'blurhash'

const props = defineProps({
  src: { type: String, default: '' },
  alt: { type: String, default: '' },
  blurHash: { type: String, default: '' },
  placeholderClass: { type: String, default: '' },
})
const failed = ref(false)
const ready = ref(false)
const coverImage = ref(null)
const blurCanvas = ref(null)

watch(() => props.src, () => {
  failed.value = false
  ready.value = false
}, { flush: 'sync' })

watch([blurCanvas, () => props.blurHash], ([canvas, hash]) => {
  if (!canvas || !hash) return
  const context = canvas.getContext('2d')
  if (!context) return
  const { width, height } = canvas
  context.clearRect(0, 0, width, height)
  try {
    const preview = context.createImageData(width, height)
    preview.data.set(decode(hash, width, height))
    context.putImageData(preview, 0, 0)
  } catch {
    // 编码缺损时继续使用背景占位。
  }
}, { flush: 'post' })

const revealCover = async image => {
  if (!image?.complete) return
  if (!image.naturalWidth) {
    if (image.getAttribute('src') && coverImage.value === image) failed.value = true
    return
  }
  try {
    await image.decode()
  } catch {
    // load 已成功时，浏览器仍可按自身的解码策略绘制图片。
  }
  if (coverImage.value === image) ready.value = true
}

// 缓存或 SSR 已完成的图片可能在监听绑定前就触发了 load 或 error。
watch(coverImage, revealCover, { flush: 'post' })
</script>
