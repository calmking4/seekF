<template>
  <div class="min-h-screen bg-gray-50">
    <DiscoverHeader :initial-keyword="keyword" />
    <DiscoverFeed search :keyword="keyword" :image-files="imageFiles" />
  </div>
</template>

<script setup>
import { computed, shallowRef } from 'vue'
const route = useRoute()
const keyword = computed(() => typeof route.query.q === 'string' ? route.query.q.trim() : '')
const searchFiles = useState('discover-image-search-files', () => shallowRef([]))
const imageFiles = computed(() => route.query.image === '1' ? searchFiles.value : null)
useSeoMeta({ title: '搜索发现', description: '搜索 seekF 社区动态和话题。' })
</script>
