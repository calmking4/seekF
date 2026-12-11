<template>
    <div class="flex h-screen bg-[#f7f7f7]">
        <!-- 会话栏 -->
        <aside
            class="session-sidebar"
            :class="{ collapsed: !expanded }"
        >
            <div class="session-header">
                <button class="new-chat" @click="handleCreateSession">
                    <Icon name="uil:plus" class="mr-1" />
                    新建会话
                </button>

                <button
                    class="collapse-btn"
                    @click="toggleSidebar"
                >
                    <Icon name="uil:columns" class="text-lg" />
                </button>
            </div>

            <div class="divider"></div>

            <div class="session-list">
                <div v-if="sessionList.length === 0" class="text-center text-gray-400 mt-10 text-sm">
                    暂无 AI 会话
                </div>

                <template v-else>
                    <div class="text-gray-400 text-sm mb-3">会话列表</div>

                    <div
                        v-for="(item, index) in sessionList"
                        :key="item.sessionId"
                        class="session-item"
                        :class="{ active: activeIndex === index }"
                        @click="selectSession(index)"
                    >
                        <div class="flex items-center justify-between">
                            <span class="flex-1 overflow-hidden text-ellipsis whitespace-nowrap text-sm">
                                <span v-if="activeStreamSessions.has(item.sessionId)" class="streaming-dot"></span>
                                {{ item.firstMessage || '新会话' }}
                            </span>
                            <button
                                class="delete-btn"
                                @click.stop="handleDeleteSession(item, index)"
                            >
                                <Icon name="uil:trash-alt" class="text-sm" />
                            </button>
                        </div>
                    </div>
                </template>

                <div v-if="sessionList.length > 0" class="text-center text-gray-400 mt-10 text-sm">
                    没有更多了
                </div>
            </div>
        </aside>

        <!-- 聊天区 -->
        <main class="flex-1 relative flex flex-col min-w-0">
            <!-- 聊天头部 -->
            <div class="h-[60px] bg-[#fafafa] border-b border-gray-200 flex items-center justify-between px-5 flex-shrink-0">
                <div class="flex items-center gap-2 min-w-[120px]">
                    <button
                        v-if="!expanded"
                        class="action-icon"
                        @click="toggleSidebar"
                    >
                        <Icon name="uil:columns" class="text-xl" />
                    </button>
                    <button
                        v-if="!expanded"
                        class="action-icon"
                        @click="handleCreateSession"
                    >
                        <Icon name="uil:plus" class="text-xl" />
                    </button>
                </div>

                <div class="flex-1 flex justify-center">
                    <span class="text-base font-semibold text-gray-700 max-w-[300px] overflow-hidden text-ellipsis whitespace-nowrap">
                        {{ currentSessionTitle }}
                    </span>
                </div>

                <div class="flex items-center gap-4 min-w-[120px] justify-end">
                    <div v-if="isStreaming" class="streaming-indicator">
                        <span class="streaming-dot"></span>
                        <span>AI 正在思考...</span>
                    </div>
                    <button class="header-btn" @click="goToKnowledge">
                        <Icon name="uil:book-open" class="mr-1" />
                        知识库管理
                    </button>
                </div>
            </div>

            <!-- 未选择会话时的占位 -->
            <div v-if="!currentSession" class="flex-1 flex flex-col items-center justify-center text-gray-400">
                <Icon name="uil:robot" class="text-6xl w-16 h-16 mb-4 text-gray-300" />
                <p class="text-lg text-gray-700 mb-2">选择一个 AI 会话开始对话</p>
                <p class="text-sm text-gray-400">支持 DeepSeek / Qwen / GLM</p>
            </div>

            <!-- 已选择会话的聊天界面 -->
            <template v-else>

                <!-- 消息列表区域 -->
                <div class="chat-container" ref="chatContainerRef" @scroll="handleScroll">
                    <div class="w-full max-w-[1000px] mx-auto px-10">
                        <!-- 加载更多 -->
                        <div v-if="hasMore && messageList.length > 0" class="text-center py-4">
                            <span v-if="loadingMore" class="text-gray-400 text-sm">加载中...</span>
                            <button v-else class="bg-transparent border-none text-[#0073ff] cursor-pointer text-sm hover:underline" @click="loadMoreMessages">加载更多消息</button>
                        </div>

                        <!-- 消息列表 -->
                        <div
                            v-for="(msg, idx) in messageList"
                            :key="msg.messageId || idx"
                            :ref="el => setMessageElement(msg.messageId, el)"
                            class="w-full flex mb-[30px]"
                            :class="[msg.isSelf ? 'justify-end' : 'justify-start', { 'located-message': highlightedMessageIds.has(msg.messageId) }]"
                        >
                            <!-- AI 消息 -->
                            <div v-if="!msg.isSelf" class="ai-message-wrapper">
                                <button
                                    v-if="msg.posts?.length"
                                    class="post-sources-trigger"
                                    :class="{ active: postSourcesMessageId === msg.messageId }"
                                    :aria-expanded="postSourcesMessageId === msg.messageId"
                                    aria-controls="ai-post-sources"
                                    @click="openPostSources(msg, $event)"
                                >
                                    <Icon name="uil:compass" class="text-base" />
                                    <span>找到 {{ msg.posts.length }} 篇帖子</span>
                                    <span class="source-avatars" aria-hidden="true">
                                        <img v-for="post in msg.posts.filter(post => post.avatar).slice(0, 3)" :key="post.id" :src="post.avatar" alt="" />
                                    </span>
                                    <Icon name="uil:angle-right" class="text-base" />
                                </button>
                                <!-- 搜索来源：在帖子入口下方展开 -->
                                <SearchSources v-if="msg.sources?.length" :sources="msg.sources" />
                                <SearchSources v-if="msg.sources?.length" :sources="msg.sources" knowledge />
                                <!-- 思考中动画 -->
                                <div v-if="msg.isStreaming && !msg.content" class="thinking-animation">
                                    <div class="thinking-dots">
                                        <span class="dot"></span>
                                        <span class="dot"></span>
                                        <span class="dot"></span>
                                    </div>
                                    <span class="thinking-text">正在思考</span>
                                </div>
                                <!-- Markdown渲染 -->
                                <MarkdownRenderer
                                    v-else-if="msg.content && msg.content !== '图片'"
                                    :content="msg.content"
                                    :is-streaming="msg.isStreaming"
                                />
                                <!-- 操作按钮 -->
                                <div v-if="!msg.isStreaming && msg.content" class="message-actions">
                                    <button
                                        class="action-btn"
                                        :class="{ 'copy-success': copiedMap[msg.messageId] }"
                                        @click="copyMessage(msg)"
                                    >
                                        <Icon v-if="copiedMap[msg.messageId]" name="uil:check" class="text-base" />
                                        <Icon v-else name="ph:copy-simple-bold" class="text-base" />
                                    </button>
                                    <TTSButton
                                        :playing="tts.isMessagePlaying(msg.messageId)"
                                        :loading="tts.isMessageLoading(msg.messageId)"
                                        @speak="tts.speak(msg.content, msg.messageId)"
                                    />
                                    <span class="text-xs text-gray-400">{{ msg.sendTime }}</span>
                                </div>
                            </div>

                            <!-- 用户消息 -->
                            <div v-else class="user-message">
                                <!-- 图片消息 -->
                                <div v-if="msg.imageURLs?.length" class="flex flex-wrap gap-2">
                                    <img v-for="(url, index) in msg.imageURLs" :key="index" :src="url" :alt="'聊天图片 ' + (index + 1)" class="max-w-[200px] rounded-lg cursor-pointer" @click="previewImage(url)" />
                                </div>
                                <!-- 图片和提问文字同时展示 -->
                                <p v-if="msg.content && msg.content !== '图片'" class="m-0 whitespace-pre-wrap" :class="{ 'mt-3': msg.imageURLs?.length }">
                                    {{ msg.content }}
                                </p>
                            </div>
                        </div>

                        <div v-if="messageList.length === 0" class="flex items-center justify-center h-[200px] text-gray-400">
                            <p>暂无消息，开始对话吧</p>
                        </div>
                    </div>
                </div>

                <AIQuestionOutline
                    v-if="questionList.length || hasMore"
                    id="ai-question-outline"
                    :questions="questionList"
                    :active-id="activeQuestionId"
                    :has-more="hasMore"
                    :loading="loadingMore"
                    @select="locateQuestion"
                    @load-more="loadMoreMessages"
                />

                <!-- 输入框 -->
                <div class="input-wrapper">
                    <div class="input-box">
                        <!-- 图片预览 -->
                        <div v-if="selectedImages.length" class="mb-3 flex flex-wrap gap-2">
                            <div v-for="(attachment, index) in selectedImages" :key="attachment.preview" class="relative inline-block">
                                <img :src="attachment.preview" :alt="'待发送图片 ' + (index + 1)" class="h-16 w-16 object-cover rounded-lg border border-gray-200" />
                                <button type="button" class="remove-img-btn" :aria-label="'移除图片 ' + (index + 1)" :disabled="creatingSession" @click="removeImage(index)">×</button>
                            </div>
                        </div>

                        <textarea
                            spellcheck="false"
                            ref="textareaRef"
                            v-model="inputMessage"
                            placeholder="搜索或者输入任何问题"
                            @keydown.enter.prevent="sendMessage"
                            @input="autoResize"
                            @paste="pasteImages"
                        />

                        <div class="input-footer flex-wrap gap-x-3 gap-y-3">
                            <div class="left-actions min-w-0 flex-wrap">
                                <!-- 上传图片 -->
                                <div class="dropdown">
                                    <button
                                        class="footer-btn"
                                        @click.stop="toggleUpload"
                                    >
                                        <Icon name="uil:plus" class="text-lg dropdown-arrow" :class="{ 'arrow-up': showUpload }" />
                                    </button>

                                    <div v-if="showUpload" class="dropdown-menu">
                                        <div
                                            class="menu-item"
                                            @click="chooseImage"
                                        >
                                            <Icon name="uil:image" class="mr-2" />
                                            本地图片
                                        </div>
                                    </div>
                                </div>

                                <!-- 独立的知识库与联网搜索开关，选中状态随浏览器保存。 -->
                                <button
                                    type="button"
                                    class="footer-btn shrink-0 whitespace-nowrap focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#0073ff]"
                                    :class="{ '!bg-[#eaf2ff] !text-[#0073ff]': useKnowledgeBase }"
                                    :aria-pressed="useKnowledgeBase"
                                    @click="useKnowledgeBase = !useKnowledgeBase"
                                >
                                    <Icon name="uil:books" class="mr-1" />
                                    知识库
                                </button>
                                <button
                                    type="button"
                                    class="footer-btn shrink-0 whitespace-nowrap focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#0073ff]"
                                    :class="{ '!bg-[#eaf2ff] !text-[#0073ff]': useWebSearch }"
                                    :aria-pressed="useWebSearch"
                                    @click="useWebSearch = !useWebSearch"
                                >
                                    <Icon name="uil:globe" class="mr-1" />
                                    联网搜索
                                </button>

                                <!-- 模型 -->
                                <div class="dropdown">
                                    <button
                                        class="footer-btn"
                                        @click.stop="toggleModel"
                                    >
                                        {{ currentModelName }}
                                        <Icon name="uil:angle-down" class="ml-1 dropdown-arrow" :class="{ 'arrow-up': showModel }" />
                                    </button>

                                    <div v-if="showModel" class="dropdown-menu">
                                        <div class="menu-item" @click="selectModel('deepseek')">DeepSeek</div>
                                        <div class="menu-item" @click="selectModel('qwen')">Qwen</div>
                                        <div class="menu-item" @click="selectModel('glm')">GLM</div>
                                        <div class="menu-item" @click="selectModel('qwen-local')">Qwen3.5-9B(本地)</div>
                                    </div>
                                </div>
                            </div>

                            <div class="flex items-center gap-3">
                                <SpeechInput
                                    ref="voiceInputRef"
                                    :key="currentSession?.sessionId"
                                    :disabled="isStreaming"
                                    @transcript="appendVoiceText"
                                    @busy-change="voiceBusy = $event"
                                />
                                <button
                                    class="send-btn"
                                    :disabled="creatingSession || isStreaming || voiceBusy || (!inputMessage.trim() && !selectedImages.length)"
                                    @click="sendMessage"
                                >
                                    <Icon name="uil:message" class="text-xl" />
                                </button>
                            </div>
                        </div>

                        <input
                            ref="fileInput"
                            type="file"
                            accept="image/jpeg,image/png,image/webp"
                            multiple
                            style="display:none"
                            @change="handleFileChange"
                        />
                    </div>
                </div>
            </template>
        </main>

        <Transition name="sources-backdrop">
            <div v-if="postSourcesMessageId" class="post-sources-backdrop" aria-hidden="true" @click="closePostSources" />
        </Transition>
        <Transition name="sources-panel">
            <div v-if="postSourcesMessageId" class="post-sources-shell">
                <AIPostSourcesPanel
                    id="ai-post-sources"
                    :key="postSourcesMessageId"
                    :posts="selectedPostSources"
                    @close="closePostSources"
                    @post-click="openDiscoverDetail"
                />
            </div>
        </Transition>

        <!-- 帖子详情弹窗 -->
        <DiscoverDetail
            v-if="showDiscoverDetail && selectedDiscoverItem"
            :item="selectedDiscoverItem"
            @close="showDiscoverDetail = false"
        />

        <!-- 图片预览组件 -->
        <el-image-viewer
            v-if="showImageViewer"
            :url-list="[previewImageUrl]"
            :initial-index="0"
            :hide-on-click-modal="true"
            @close="showImageViewer = false"
        />
    </div>
</template>

<script setup>
import { ref, computed, watch, onMounted, onActivated, onDeactivated, onUnmounted, nextTick } from 'vue'
import AIPostSourcesPanel from '~/components/AIPostSourcesPanel.vue'
import { discoverMediaURL } from '~/utils/discoverAccess'

const discoverApiBase = useRuntimeConfig().public.apiBase

// 页面级 SEO
useSeoMeta({
  title: 'AIChat',
  description: '与多种 AI 模型进行智能对话，支持 DeepSeek、通义千问、智谱等。',
})

const aiChat = useAIChat()
const route = useRoute()
const router = useRouter()
const knowledge = useKnowledge()
const tts = useTTS()
const aiAvatarUrl = 'https://seekf.oss-cn-shenzhen.aliyuncs.com/common/ai_avatar/AI%E5%8A%A9%E6%89%8B%E5%A4%B4%E5%83%8F.png'

// 布局状态
const expanded = ref(true)
const toggleSidebar = () => {
    expanded.value = !expanded.value
}

// 下拉菜单状态
const showModel = ref(false)
const showUpload = ref(false)

const toggleModel = () => {
    showModel.value = !showModel.value
    showUpload.value = false
}

const toggleUpload = () => {
    showUpload.value = !showUpload.value
    showModel.value = false
}

const closeMenus = () => {
    showModel.value = false
    showUpload.value = false
}

// AI消息复制功能
const copiedMap = ref({})
function copyMessage(msg) {
    navigator.clipboard.writeText(msg.content).then(() => {
        copiedMap.value[msg.messageId] = true
        setTimeout(() => { copiedMap.value[msg.messageId] = false }, 1500)
    })
}

const currentUserAvatar = ref('')
const currentUserId = ref('')
const sessionList = ref([])
const activeIndex = ref(-1)
const draftSession = ref(null)
const creatingSession = ref(false)
const messageList = ref([])
const inputMessage = ref('')
const voiceBusy = ref(false)
const voiceInputRef = ref(null)
const appendVoiceText = async (text) => {
    inputMessage.value += (inputMessage.value && !/\s$/.test(inputMessage.value) ? '\n' : '') + text
    await nextTick()
    autoResize()
    textareaRef.value?.focus()
}
const activeStreamSessions = ref(new Set())
const restoringStreamSession = ref('')
const isStreaming = computed(() => {
    const sid = currentSession.value?.sessionId
    return sid ? activeStreamSessions.value.has(sid) || restoringStreamSession.value === sid : false
})
const selectedImages = ref([])
const chatImageLimit = 5
const chatImageMaxBytes = 8 * 1024 * 1024
// 浏览器保存两个开关，刷新或重新进入页面时直接恢复，默认关闭。
const useKnowledgeBase = useCookie('seekf_ai_knowledge', {
    default: () => false, maxAge: 60 * 60 * 24 * 365, sameSite: 'lax'
})
const useWebSearch = useCookie('seekf_ai_web_search', {
    default: () => false, maxAge: 60 * 60 * 24 * 365, sameSite: 'lax'
})
const showDiscoverDetail = ref(false)
const selectedDiscoverItem = ref(null)
const postSourcesMessageId = ref('')
const selectedPostSources = computed(() =>
    messageList.value.find(msg => msg.messageId === postSourcesMessageId.value)?.posts || []
)
let postSourcesTrigger = null

const openPostSources = (msg, event) => {
    postSourcesTrigger = event?.currentTarget || null
    postSourcesMessageId.value = msg.messageId
}

const closePostSources = () => {
    postSourcesMessageId.value = ''
    if (postSourcesTrigger?.isConnected) postSourcesTrigger.focus({ preventScroll: true })
    postSourcesTrigger = null
}

const handleSourcesKeydown = (event) => {
    if (event.key === 'Escape' && !showDiscoverDetail.value && !showImageViewer.value) closePostSources()
}

// 图片预览状态
const showImageViewer = ref(false)
const previewImageUrl = ref('')
const fileInput = ref(null)
const textareaRef = ref(null)

// 自动调整 textarea 高度
const autoResize = () => {
    const textarea = textareaRef.value
    if (!textarea) return
    textarea.style.height = 'auto'
    // 加 1px 缓冲解决小数点精度问题
    textarea.style.height = Math.min(textarea.scrollHeight + 1, 155) + 'px'
}

// 当前模型名称显示
const currentModelName = computed(() => {
    const modelMap = {
        'deepseek': 'DeepSeek',
        'qwen': 'Qwen',
        'glm': 'GLM',
        'qwen-local': 'Qwen3.5-9B'
    }
    return modelMap[currentSession.value?.modelType] || 'DeepSeek'
})

// 当前会话标题
const currentSessionTitle = computed(() => {
    if (draftSession.value) return '新会话'
    if (activeIndex.value === -1) return 'AI 助手'
    const session = sessionList.value[activeIndex.value]
    return session?.firstMessage || '新会话'
})

const goToKnowledge = () => {
    navigateTo('/knowledge')
}

const chatContainerRef = ref(null)
const questionList = computed(() => messageList.value.filter(msg => msg.isSelf))
const activeQuestionId = ref('')
const highlightedMessageIds = ref(new Set())
const messageElements = new Map()
const followLatest = ref(true)
let highlightTimer

const setMessageElement = (id, el) => {
    if (el) messageElements.set(id, el)
    else messageElements.delete(id)
}

const locateQuestion = async (id) => {
    followLatest.value = false
    activeQuestionId.value = id
    const index = messageList.value.findIndex(msg => msg.messageId === id)
    const ids = new Set([id])
    for (let i = index + 1; index !== -1 && i < messageList.value.length && !messageList.value[i].isSelf; i++) {
        ids.add(messageList.value[i].messageId)
    }
    highlightedMessageIds.value = ids
    clearTimeout(highlightTimer)
    highlightTimer = setTimeout(() => { highlightedMessageIds.value = new Set() }, 1800)
    await nextTick()
    const container = chatContainerRef.value
    const element = messageElements.get(id)
    if (container && element) {
        container.scrollTo({
            top: container.scrollTop + element.getBoundingClientRect().top - container.getBoundingClientRect().top - 24,
            behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth'
        })
    }
}

const hasMore = ref(false) // 仅在历史消息接口确认还有未加载消息时开启
const loadingMore = ref(false)
const pageSize = 20
const totalMessages = ref(0)
const oldestCursor = ref('') // 最旧消息的时间戳游标
/** @type {Map<string, { close: () => void }>} */
const activeStreams = new Map()
const streamTasks = new Map()
let pageDisposed = false
let pageActive = true
let savedChatScrollTop = 0

// 按用户和会话隔离本标签页的任务编号，刷新保留，关闭标签页后自动清除。
const streamStorageKey = (sessionId) => `seekf:ai:stream:${currentUserId.value}:${sessionId}`

const getSessionStreamId = (sessionId) => {
    const inMemory = streamTasks.get(sessionId)?.stream_id
    if (inMemory) return inMemory
    if (typeof window === 'undefined' || !currentUserId.value) return ''
    try {
        return window.sessionStorage.getItem(streamStorageKey(sessionId)) || ''
    } catch (error) {
        console.warn('读取AI回答恢复记录失败:', error)
        return ''
    }
}

const rememberSessionStream = (info) => {
    streamTasks.set(info.session_id, info)
    if (typeof window === 'undefined' || !currentUserId.value) return
    try {
        window.sessionStorage.setItem(streamStorageKey(info.session_id), info.stream_id)
    } catch (error) {
        console.warn('保存AI回答恢复记录失败:', error)
    }
}

const forgetSessionStream = (sessionId, streamId = '') => {
    if (!streamId || streamTasks.get(sessionId)?.stream_id === streamId) streamTasks.delete(sessionId)
    if (typeof window === 'undefined' || !currentUserId.value) return
    try {
        const key = streamStorageKey(sessionId)
        if (!streamId || window.sessionStorage.getItem(key) === streamId) window.sessionStorage.removeItem(key)
    } catch (error) {
        console.warn('清理AI回答恢复记录失败:', error)
    }
}

/** @type {Map<string, { messages: any[], oldestCursor: string, hasMore: boolean, totalMessages: number }>} */
const sessionCaches = new Map()

const cloneSessionMessages = (messages) =>
    messages.map(m => ({
        ...m,
        sources: m.sources ? [...m.sources] : [],
        posts: m.posts ? [...m.posts] : []
    }))

const saveCurrentSessionCache = () => {
    const session = currentSession.value
    if (!session?.sessionId) return
    sessionCaches.set(session.sessionId, {
        messages: cloneSessionMessages(messageList.value),
        oldestCursor: oldestCursor.value,
        hasMore: hasMore.value,
        totalMessages: totalMessages.value
    })
}

const restoreSessionCache = (sessionId) => {
    const cache = sessionCaches.get(sessionId)
    if (!cache) return false
    messageList.value = cloneSessionMessages(cache.messages)
    oldestCursor.value = cache.oldestCursor
    hasMore.value = cache.hasMore
    totalMessages.value = cache.totalMessages
    return true
}

const updateCachedMessage = (sessionId, aiMessageId, updater) => {
    const cache = sessionCaches.get(sessionId)
    const cacheMsg = cache?.messages.find(msg => msg.messageId === aiMessageId)
    const listMsg = currentSession.value?.sessionId === sessionId
        ? messageList.value.find(msg => msg.messageId === aiMessageId)
        : null

    // 浅拷贝缓存时可能与 messageList 共享同一对象，避免对同一引用执行两次 updater
    if (cacheMsg && listMsg && cacheMsg === listMsg) {
        updater(cacheMsg)
    } else {
        if (cacheMsg) updater(cacheMsg)
        if (listMsg) updater(listMsg)
    }
    if (cache) sessionCaches.set(sessionId, cache)
}

const stopSessionStream = (sessionId) => {
    const stream = activeStreams.get(sessionId)
    if (stream) {
        stream.close()
        activeStreams.delete(sessionId)
    }
    activeStreamSessions.value.delete(sessionId)
    activeStreamSessions.value = new Set(activeStreamSessions.value)
}

const currentSession = computed(() => {
    if (draftSession.value) return draftSession.value
    if (activeIndex.value === -1) return null
    return sessionList.value[activeIndex.value]
})

watch(() => currentSession.value?.sessionId, () => {
    voiceInputRef.value?.cancel()
    postSourcesMessageId.value = ''
    postSourcesTrigger = null
    followLatest.value = true
    activeQuestionId.value = ''
    highlightedMessageIds.value = new Set()
    clearTimeout(highlightTimer)
}, { flush: 'sync' })

// 选择模型
const selectModel = (model) => {
    const session = currentSession.value
    if (session) {
        session.modelType = model
    }
    showModel.value = false
}

// 选择图片
const chooseImage = () => {
    if (creatingSession.value) return
    fileInput.value?.click()
    showUpload.value = false
}

// 文件选择变化
const handleFileChange = (event) => {
    addImages(Array.from(event.target.files || []))
    // 清空 input 以便重复选择同一文件
    event.target.value = ''
}

// 选图和粘贴共用同一套附件校验。
const addImages = (files) => {
    if (creatingSession.value || !files.length) return
    const valid = files.filter(file => ['image/jpeg', 'image/png', 'image/webp'].includes(file.type) && file.size > 0 && file.size <= chatImageMaxBytes)
    if (valid.length !== files.length) ElMessage.warning('请选择不超过 8 MB 的 JPEG、PNG 或 WebP 图片')
    const remaining = chatImageLimit - selectedImages.value.length
    if (valid.length > remaining) ElMessage.warning(`每条消息最多上传 ${chatImageLimit} 张图片`)
    for (const file of valid.slice(0, remaining)) {
        selectedImages.value.push({ file, preview: URL.createObjectURL(file) })
    }
}

const pasteImages = (event) => {
    const files = Array.from(event.clipboardData?.items || [])
        .filter(item => item.kind === 'file' && item.type.startsWith('image/'))
        .map(item => item.getAsFile())
        .filter(Boolean)
    if (!files.length) return
    if (!event.clipboardData.getData('text/plain')) event.preventDefault()
    addImages(files)
}

const removeImage = (index) => {
    const [attachment] = selectedImages.value.splice(index, 1)
    if (attachment) URL.revokeObjectURL(attachment.preview)
}

const clearImages = () => {
    for (const attachment of selectedImages.value) URL.revokeObjectURL(attachment.preview)
    selectedImages.value = []
}

// 判断 URL 是否为图片
const isImageUrl = (url) => {
    if (!url) return false
    if (url.startsWith('blob:')) return true
    if (url.startsWith('data:image/')) return true
    return /\.(jpg|jpeg|png|gif|webp|bmp)$/i.test(url)
}

// 图片预览
const previewImage = (url) => {
    previewImageUrl.value = url
    showImageViewer.value = true
}

// 打开帖子详情
const openDiscoverDetail = (post) => {
    selectedDiscoverItem.value = {
        ...post,
        id: post.id,
        src: discoverMediaURL(post.src, discoverApiBase),
        cover_url: discoverMediaURL(post.cover_url, discoverApiBase),
        type: Number(post.media_type) === 1 || post.type === 'video' || /\.(mp4|webm|mov|m4v|avi|mkv|m3u8)(?:$|[?#])/i.test(post.src || '') ? 'video' : 'image',
        title: post.title,
        avatar: post.avatar,
        nickname: post.nickname
    }
    showDiscoverDetail.value = true
}

// 仅在页面可见且跟随最新消息时滚动，避免缓存页面在隐藏状态下丢失位置。
const scrollToBottom = () => {
    const sessionId = currentSession.value?.sessionId
    nextTick(() => {
        const container = chatContainerRef.value
        if (pageActive && !pageDisposed && container && followLatest.value && currentSession.value?.sessionId === sessionId) {
            container.scrollTop = container.scrollHeight
            savedChatScrollTop = container.scrollTop
        }
    })
}

// 滚动到顶部加载更多
const handleScroll = () => {
    const container = chatContainerRef.value
    if (!container || !pageActive) return
    savedChatScrollTop = container.scrollTop
    followLatest.value = container.scrollHeight - container.scrollTop - container.clientHeight < 80
    const top = container.getBoundingClientRect().top + 80
    let visibleId = questionList.value[0]?.messageId || ''
    for (const question of questionList.value) {
        const element = messageElements.get(question.messageId)
        if (element && element.getBoundingClientRect().top <= top) visibleId = question.messageId
        else break
    }
    activeQuestionId.value = visibleId
    if (container.scrollTop < 50) {
        loadMoreMessages()
    }
}

// 获取当前用户信息
const getCurrentUserInfo = async () => {
    try {
        const data = await useApi$('/user/userinfo/getMyInfo', { method: 'POST' })
        if (data?.code === 200) {
            currentUserAvatar.value = data.data.avatar
            currentUserId.value = data.data.uuid
        }
    } catch (error) {
        console.error('获取用户信息失败:', error)
    }
}

// 加载会话列表
const loadSessionList = async (requestedSessionId = '') => {
    try {
        const data = await aiChat.getSessionList()
        const list = [...(data.list || [])]
        // 刷新较旧会话时继续查找后续页，避免会话被新记录挤出首屏后无法恢复。
        for (let page = 2; requestedSessionId && !list.some(item => item.session_id === requestedSessionId) && list.length < data.total; page++) {
            const next = await aiChat.getSessionList(page)
            if (!next.list?.length) break
            list.push(...next.list)
        }
        sessionList.value = list.map(item => ({
            sessionId: item.session_id,
            modelType: 'deepseek',
            firstMessage: item.first_message || '',
            createdAt: item.created_at || ''
        }))
    } catch (error) {
        console.error('获取AI会话列表失败:', error)
    }
}

// 将当前会话编号写入地址，刷新后可重新加载同一会话。
const syncSessionRoute = async (sessionId) => {
    const query = { ...route.query }
    if (sessionId) query.session_id = sessionId
    else delete query.session_id
    delete query.stream_id
    await router.replace({ path: route.path, query, hash: route.hash })
}

// 选择会话
const selectSession = async (index) => {
    if (creatingSession.value) return
    const session = sessionList.value[index]
    if (!session) return
    saveCurrentSessionCache()
    draftSession.value = null
    activeIndex.value = index

    const sessionId = session.sessionId
    const streamId = getSessionStreamId(sessionId)
    restoringStreamSession.value = streamId ? sessionId : ''
    await syncSessionRoute(sessionId)
    if (currentSession.value?.sessionId !== sessionId) return

    if (sessionCaches.has(sessionId)) {
        restoreSessionCache(sessionId)
        scrollToBottom()
        if (!activeStreams.has(sessionId)) {
            await loadMessageList(sessionId)
            saveCurrentSessionCache()
            if (streamId) await resumeSessionStream(sessionId, streamId)
        }
        if (restoringStreamSession.value === sessionId) restoringStreamSession.value = ''
        return
    }

    hasMore.value = false
    loadingMore.value = false
    oldestCursor.value = ''
    totalMessages.value = 0
    messageList.value = []

    await loadMessageList(sessionId)
    saveCurrentSessionCache()
    if (streamId) await resumeSessionStream(sessionId, streamId)
    if (restoringStreamSession.value === sessionId) restoringStreamSession.value = ''
    scrollToBottom()
}

// 加载消息历史（游标分页）
const loadMessageList = async (sessionId, cursor = '', direction = 'prev') => {
    const requestedStreamId = streamTasks.get(sessionId)?.stream_id
    try {
        if (!sessionId) return

        const data = await aiChat.getMessageHistory(sessionId, pageSize, cursor, direction)
        if (currentSession.value?.sessionId !== sessionId) return
        if (streamTasks.get(sessionId)?.stream_id !== requestedStreamId) return
        const list = data.list || []
        totalMessages.value = data.total || 0

        const messages = list.map(msg => ({
            messageId: msg.uuid || msg.session_id + '_' + msg.send_id + '_' + msg.created_at,
            content: msg.content,
            senderName: msg.send_name,
            sendTime: msg.created_at,
            isSelf: msg.send_id && !msg.send_id.startsWith('A'),
            type: msg.type,
            imageURLs: msg.image_urls?.length ? msg.image_urls : msg.type === 2 && isImageUrl(msg.url) ? [msg.url] : [],
            sources: msg.sources ? JSON.parse(msg.sources) : [],
            posts: msg.posts ? JSON.parse(msg.posts) : []
        }))

        if (!cursor) {
            messageList.value = messages.reverse()
        } else if (direction === 'prev') {
            messageList.value = [...messages.reverse(), ...messageList.value]
        } else {
            messageList.value = [...messageList.value, ...messages]
        }

        if (list.length > 0) {
            const oldestMsg = list[list.length - 1]
            oldestCursor.value = oldestMsg.created_at
        }

        hasMore.value = messageList.value.length < totalMessages.value
        return true
    } catch (error) {
        console.error('获取消息历史失败:', error)
        return false
    }
}

// 加载更多消息
const loadMoreMessages = async () => {
    if (loadingMore.value || !hasMore.value || !currentSession.value || !oldestCursor.value) return
    loadingMore.value = true

    const oldScrollHeight = chatContainerRef.value?.scrollHeight || 0
    const oldScrollTop = chatContainerRef.value?.scrollTop || 0
    const sessionId = currentSession.value.sessionId

    await loadMessageList(sessionId, oldestCursor.value, 'prev')

    nextTick(() => {
        if (chatContainerRef.value && currentSession.value?.sessionId === sessionId) {
            const newScrollHeight = chatContainerRef.value.scrollHeight
            chatContainerRef.value.scrollTop = oldScrollTop + newScrollHeight - oldScrollHeight
        }
    })

    loadingMore.value = false
}

// 发送消息
// attachSessionStream 绑定一次回答，回放与实时输出始终更新同一个正式消息编号。
const attachSessionStream = (info) => {
    const sessionId = info.session_id
    const aiMessageId = info.message_id
    stopSessionStream(sessionId)
    rememberSessionStream(info)
    const existing = messageList.value.find(message => message.messageId === aiMessageId)
    const placeholder = {
        messageId: aiMessageId, content: '', senderName: 'AI 助手', sendTime: '',
        isSelf: false, isStreaming: true, sources: [], posts: []
    }
    if (existing) Object.assign(existing, placeholder)
    else messageList.value.push(placeholder)
    saveCurrentSessionCache()
    activeStreamSessions.value = new Set([...activeStreamSessions.value, sessionId])
    const finish = () => {
        activeStreams.delete(sessionId)
        activeStreamSessions.value = new Set([...activeStreamSessions.value].filter(id => id !== sessionId))
        updateCachedMessage(sessionId, aiMessageId, message => {
            message.isStreaming = false
            message.sendTime = new Date().toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
        })
    }
    const handle = aiChat.subscribeStream(sessionId, info.stream_id, {
        onChunk: chunk => {
            updateCachedMessage(sessionId, aiMessageId, message => { message.content += chunk })
            if (currentSession.value?.sessionId === sessionId) scrollToBottom()
        },
        onSources: sources => updateCachedMessage(sessionId, aiMessageId, message => { message.sources = sources }),
        onPosts: posts => updateCachedMessage(sessionId, aiMessageId, message => { message.posts = posts }),
        onComplete: async () => {
            finish()
            forgetSessionStream(sessionId, info.stream_id)
            if (!pageDisposed && currentSession.value?.sessionId === sessionId) {
                await loadMessageList(sessionId)
                if (currentSession.value?.sessionId !== sessionId) return
                saveCurrentSessionCache()
                scrollToBottom()
            } else {
                // 返回此会话时从正式历史重新读取，避免缓存仍保留临时回答。
                sessionCaches.delete(sessionId)
            }
        },
        onError: error => {
            finish()
            updateCachedMessage(sessionId, aiMessageId, message => {
                message.content += (message.content ? '\n\n' : '') + '回答中断：' + error
            })
            if (currentSession.value?.sessionId === sessionId) ElMessage.error(error)
            // 保留本标签页的任务编号，网络恢复后刷新仍可回放同一任务。
        }
    })
    activeStreams.set(sessionId, handle)
}

// resumeSessionStream 整页恢复从头回放；已经保存的回答直接读取历史，不重复显示占位。
const resumeSessionStream = async (sessionId, streamId) => {
    try {
        const info = await aiChat.getStreamInfo(sessionId, streamId)
        if (pageDisposed || currentSession.value?.sessionId !== sessionId) return
        if (info.status === 'finished' || messageList.value.some(message => message.messageId === info.message_id)) {
            const loaded = await loadMessageList(sessionId)
            if (currentSession.value?.sessionId !== sessionId) return
            if (!loaded) return
            forgetSessionStream(sessionId, streamId)
            saveCurrentSessionCache()
            return
        }
        currentSession.value.modelType = info.model_type === 'glm-4v' ? 'glm' : info.model_type
        attachSessionStream(info)
    } catch (error) {
        if (currentSession.value?.sessionId !== sessionId) return
        if ([403, 410].includes(error.status)) {
            forgetSessionStream(sessionId, streamId)
        }
        ElMessage.warning(error.message || '恢复AI回答失败，请刷新重试')
    }
}

// sendMessage 首次发送才创建会话，启动任务成功后保存任务编号，再订阅同一条事件流。
const sendMessage = async () => {
    if (creatingSession.value || isStreaming.value || voiceBusy.value) return
    let session = currentSession.value
    if (!session) return
    const content = inputMessage.value.trim()
    const imageFiles = selectedImages.value.map(attachment => attachment.file)
    if (!content && !imageFiles.length) return
    const modelType = session.modelType
    const knowledgeEnabled = useKnowledgeBase.value
    const webSearchEnabled = useWebSearch.value
    creatingSession.value = true
    try {
        if (!session.sessionId) {
            const result = await aiChat.createSession(modelType)
            if (!result?.session_id) throw new Error('创建会话失败')
            session = { sessionId: result.session_id, modelType, firstMessage: '', createdAt: '' }
            sessionList.value.unshift(session)
            activeIndex.value = 0
            draftSession.value = null
            await syncSessionRoute(session.sessionId)
        }
        const info = await aiChat.startGeneration(session.sessionId, content, modelType, imageFiles, knowledgeEnabled, webSearchEnabled)
        if (pageDisposed) return
        rememberSessionStream(info)
        session.firstMessage ||= content || '图片'
        messageList.value.push({
            messageId: info.user_message_id, content: content || '图片', senderName: '我',
            sendTime: new Date().toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }),
            isSelf: true, type: imageFiles.length ? 2 : 0, imageURLs: info.image_urls || []
        })
        inputMessage.value = ''
        clearImages()
        if (textareaRef.value) textareaRef.value.style.height = 'auto'
        attachSessionStream(info)
        followLatest.value = true
        scrollToBottom()
    } catch (error) {
        ElMessage.error(error.message || '启动AI回答失败，请确认会话历史后重试')
    } finally {
        creatingSession.value = false
    }
}

// 打开本地空白会话，发送第一条消息前不写入后端或侧边栏。
const handleCreateSession = async () => {
    if (creatingSession.value) return
    saveCurrentSessionCache()
    activeIndex.value = -1
    draftSession.value = { sessionId: '', modelType: 'deepseek' }
    messageList.value = []
    hasMore.value = false
    loadingMore.value = false
    oldestCursor.value = ''
    totalMessages.value = 0
    await syncSessionRoute('new')
}

// 删除会话
const handleDeleteSession = async (item, index) => {
    try {
        await ElMessageBox.confirm('确定要删除这个会话吗？', '提示', {
            confirmButtonText: '确定',
            cancelButtonText: '取消',
            type: 'warning'
        })

        const success = await aiChat.deleteSession(item.sessionId)
        if (success) {
            stopSessionStream(item.sessionId)
            forgetSessionStream(item.sessionId)
            sessionCaches.delete(item.sessionId)
            sessionList.value.splice(index, 1)
            if (activeIndex.value === index) {
                activeIndex.value = -1
                messageList.value = []
                await syncSessionRoute()
            } else if (activeIndex.value > index) {
                activeIndex.value--
            }
            ElMessage.success('删除成功')
        } else {
            ElMessage.error('删除失败')
        }
    } catch {
        // 用户取消
    }
}

onMounted(async () => {
    const requestedSessionId = typeof route.query.session_id === 'string' ? route.query.session_id : ''
    const legacyStreamId = typeof route.query.stream_id === 'string' ? route.query.stream_id : ''
    document.addEventListener('click', closeMenus)
    document.addEventListener('keydown', handleSourcesKeydown)
    await getCurrentUserInfo()
    // 兼容此前已打开的带stream_id地址，迁移后不再将任务编号放进URL。
    if (legacyStreamId) {
        if (requestedSessionId && requestedSessionId !== 'new' && !getSessionStreamId(requestedSessionId)) {
            rememberSessionStream({ session_id: requestedSessionId, stream_id: legacyStreamId })
        }
        await syncSessionRoute(requestedSessionId)
    }
    await loadSessionList(requestedSessionId === 'new' ? '' : requestedSessionId)
    if (requestedSessionId === 'new') {
        await handleCreateSession()
    } else if (requestedSessionId) {
        const index = sessionList.value.findIndex(session => session.sessionId === requestedSessionId)
        if (index !== -1) await selectSession(index)
        else await syncSessionRoute()
    }
})

// 从知识库等页面返回时，恢复缓存会话的最新位置或历史阅读位置。
onActivated(async () => {
    pageActive = true
    await nextTick()
    const container = chatContainerRef.value
    if (!pageActive || pageDisposed || !container) return
    if (followLatest.value) scrollToBottom()
    else container.scrollTop = savedChatScrollTop
})

// 缓存期间保留流式任务，但暂停操作隐藏的消息滚动容器。
onDeactivated(() => {
    pageActive = false
})

onUnmounted(() => {
    pageDisposed = true
    clearImages()
    clearTimeout(highlightTimer)
    document.removeEventListener('click', closeMenus)
    document.removeEventListener('keydown', handleSourcesKeydown)
    for (const sessionId of activeStreams.keys()) {
        stopSessionStream(sessionId)
    }
})
</script>

<style scoped>
/* 会话栏 - 需要过渡动画 */
.session-sidebar {
    width: 260px;
    background: #fafafa;
    border-right: 1px solid #ececec;
    transition: width 0.3s ease;
    overflow: hidden;
}

.session-sidebar.collapsed {
    width: 0;
}

/* 收缩时立即隐藏文字内容，避免挤压变形 */
.session-sidebar.collapsed .session-header,
.session-sidebar.collapsed .divider,
.session-sidebar.collapsed .session-list {
    opacity: 0;
    transition: opacity 0.15s ease;
}

.session-sidebar:not(.collapsed) .session-header,
.session-sidebar:not(.collapsed) .divider,
.session-sidebar:not(.collapsed) .session-list {
    opacity: 1;
    transition: opacity 0.2s ease 0.1s;
}

.session-header {
    height: 72px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0 18px;
}

.new-chat,
.collapse-btn {
    border: none;
    background: transparent;
    cursor: pointer;
    font-size: 14px;
    color: #333;
    display: flex;
    align-items: center;
    transition: color 0.15s ease;
}

.new-chat:hover,
.collapse-btn:hover {
    color: #0073ff;
}

.divider {
    height: 1px;
    background: #ececec;
    margin: 0 18px;
}

.session-list {
    padding: 20px 18px;
    overflow-y: auto;
    flex: 1;
}

.session-item {
    padding: 10px 0;
    cursor: pointer;
    border-bottom: 1px solid #f0f0f0;
    transition: all 0.15s ease;
}

.session-item:hover {
    background: #f0f0f0;
    margin: 0 -18px;
    padding: 10px 18px;
}

.session-item.active {
    color: #0073ff;
}

.delete-btn {
    opacity: 0;
    border: none;
    background: transparent;
    cursor: pointer;
    font-size: 14px;
    padding: 4px;
    display: flex;
    align-items: center;
    transition: opacity 0.15s ease;
}

.session-item:hover .delete-btn {
    opacity: 1;
}

/* 流式状态指示器 */
.streaming-indicator {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    color: #0073ff;
}

.streaming-dot {
    display: inline-block;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: #0073ff;
    animation: pulse 1.5s ease-in-out infinite;
    margin-right: 6px;
}

/* 头部按钮 */
.action-icon {
    width: 36px;
    height: 36px;
    border: none;
    background: transparent;
    cursor: pointer;
    border-radius: 18px;
    display: flex;
    align-items: center;
    justify-content: center;
    color: #666;
    transition: background 0.15s ease;
}

.action-icon:hover {
    background: #ececec;
}

.header-btn {
    height: 32px;
    padding: 0 12px;
    border: none;
    border-radius: 16px;
    background: #f0f0f0;
    cursor: pointer;
    font-size: 13px;
    color: #666;
    display: flex;
    align-items: center;
    transition: background 0.15s ease;
}

.header-btn:hover {
    background: #e5e5e5;
}

/* 消息列表区域 */
.chat-container {
    flex: 1;
    overflow-y: auto;
    padding: 40px 0 220px;
}

.located-message .user-message { background: #eaf2ff; }
.located-message .ai-message-wrapper { border-radius: 12px; background: #eaf2ff; box-shadow: 0 0 0 10px #eaf2ff; }
.user-message, .ai-message-wrapper { transition: background .3s ease; }

/* AI 消息 */
.post-sources-trigger,
:deep(.search-sources-trigger) {
    display: flex;
    align-items: center;
    gap: 7px;
    max-width: 100%;
    margin-bottom: 16px;
    padding: 6px 8px;
    border: none;
    border-radius: 8px;
    background: transparent;
    color: #8a8a8a;
    font-size: 13px;
    text-align: left;
    cursor: pointer;
}
.post-sources-trigger:hover,
.post-sources-trigger.active,
:deep(.search-sources-trigger:hover),
:deep(.search-sources-trigger.active) { color: #374151; background: #eceff3; }
.post-sources-trigger:focus-visible,
:deep(.search-sources-trigger:focus-visible) { outline: 2px solid #0073ff; outline-offset: 2px; }
.source-avatars { display: flex; flex-shrink: 0; }
.source-avatars img { width: 20px; height: 20px; max-width: none; flex: 0 0 20px; border: 2px solid #f7f7f7; border-radius: 50%; object-fit: cover; }
.source-avatars img + img { margin-left: -4px; }
.post-sources-backdrop { display: none; }
.post-sources-shell {
    --post-sources-width: clamp(320px, 30vw, 420px);
    flex: 0 0 var(--post-sources-width);
    width: var(--post-sources-width);
    min-width: 0;
    height: 100%;
    overflow: hidden;
    z-index: 30;
}
.sources-panel-enter-active {
    transition: flex-basis .3s cubic-bezier(.22, 1, .36, 1), width .3s cubic-bezier(.22, 1, .36, 1), transform .3s cubic-bezier(.22, 1, .36, 1), opacity .3s ease;
}
.sources-panel-leave-active {
    transition: flex-basis .22s ease, width .22s ease, transform .22s ease, opacity .22s ease;
}
.sources-panel-enter-from,
.sources-panel-leave-to { flex-basis: 0; width: 0; opacity: 0; transform: translateX(24px); }
.sources-backdrop-enter-active,
.sources-backdrop-leave-active { transition: opacity .22s ease; }
.sources-backdrop-enter-from,
.sources-backdrop-leave-to { opacity: 0; }
@media (max-width: 1100px) {
    .post-sources-backdrop { display: block; position: fixed; inset: 0; z-index: 25; background: rgba(0, 0, 0, .16); }
    .post-sources-shell { --post-sources-width: min(420px, 90vw); position: fixed; top: 0; right: 0; bottom: 0; box-shadow: -8px 0 32px rgba(0, 0, 0, .08); }
    .sources-panel-enter-from,
    .sources-panel-leave-to { width: var(--post-sources-width); transform: translateX(100%); }
}
@media (prefers-reduced-motion: reduce) {
    .sources-panel-enter-active,
    .sources-panel-leave-active,
    .sources-backdrop-enter-active,
    .sources-backdrop-leave-active { transition: none; }
}

.ai-message-wrapper {
    max-width: 80%;
    font-size: 16px;
    line-height: 1.6;
    color: #333;
}

/* 思考中动画 */
.thinking-animation {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 16px;
}

.thinking-dots {
    display: flex;
    gap: 4px;
}

.thinking-dots .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: #0073ff;
    animation: thinking-bounce 1.4s ease-in-out infinite;
}

.thinking-dots .dot:nth-child(2) {
    animation-delay: 0.2s;
}

.thinking-dots .dot:nth-child(3) {
    animation-delay: 0.4s;
}

.thinking-text {
    font-size: 13px;
    color: #0073ff;
    animation: thinking-fade 1.4s ease-in-out infinite;
}

@keyframes thinking-bounce {
    0%, 80%, 100% {
        transform: scale(0.6);
        opacity: 0.4;
    }
    40% {
        transform: scale(1);
        opacity: 1;
    }
}

@keyframes thinking-fade {
    0%, 100% {
        opacity: 0.4;
    }
    50% {
        opacity: 1;
    }
}

/* 消息操作按钮 */
.message-actions {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 8px;
    justify-content: flex-start;
}

.action-btn {
    width: 36px;
    height: 36px;
    border: none;
    border-radius: 8px;
    background: transparent;
    cursor: pointer;
    font-size: 14px;
    display: flex;
    align-items: center;
    justify-content: center;
    color: #6b7280;
    transition: background 0.15s ease, color 0.15s ease;
}

.action-btn:hover {
    background: #e5e7eb;
    color: #374151;
}

.copy-success {
    color: #10b981 !important;
    animation: copy-pop 0.3s ease;
}

@keyframes copy-pop {
    0% { transform: scale(1); }
    50% { transform: scale(1.3); }
    100% { transform: scale(1); }
}

/* 用户消息 */
.user-message {
    max-width: 70%;
    padding: 14px 20px;
    background: white;
    color: #333;
    border-radius: 20px 20px 4px 20px;
    font-size: 16px;
    line-height: 1.6;
    box-shadow: 0 2px 8px rgba(0,0,0,.06);
}

/* 输入框区域 */
.input-wrapper {
    position: absolute;
    left: 0;
    right: 0;
    bottom: 20px;
    display: flex;
    justify-content: center;
    pointer-events: none;
    z-index: 10;
}

.input-box {
    position: relative;
    width: min(900px, calc(100% - 80px));
    pointer-events: auto;
    background: white;
    border-radius: 28px;
    padding: 20px;
    box-shadow: 0 6px 24px rgba(0,0,0,.06);
}

.remove-img-btn {
    position: absolute;
    top: -6px;
    right: -6px;
    width: 20px;
    height: 20px;
    border-radius: 50%;
    background: #ef4444;
    color: white;
    border: none;
    cursor: pointer;
    font-size: 12px;
    display: flex;
    align-items: center;
    justify-content: center;
}

textarea {
    width: 100%;
    min-height: 50px;
    max-height: 155px;
    padding: 0;
    border: none;
    outline: none;
    resize: none;
    font-size: 16px;
    font-family: inherit;
    line-height: 1.6;
    overflow-y: auto;
}

.input-footer {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-top: 12px;
}

.left-actions {
    display: flex;
    align-items: center;
    gap: 12px;
}

.footer-btn {
    height: 38px;
    padding: 0 16px;
    border: none;
    border-radius: 20px;
    background: #f5f5f5;
    cursor: pointer;
    font-size: 14px;
    color: #666;
    display: flex;
    align-items: center;
    transition: background 0.15s ease;
}

.footer-btn:hover {
    background: #e5e5e5;
}

/* 下拉箭头旋转动画 */
.dropdown-arrow {
    transition: transform 0.25s ease;
    display: inline-block;
}

.dropdown-arrow.arrow-up {
    transform: rotate(180deg);
}

.dropdown {
    position: relative;
}

.dropdown-menu {
    position: absolute;
    bottom: 48px;
    left: 0;
    min-width: 180px;
    background: white;
    border-radius: 16px;
    overflow: hidden;
    box-shadow: 0 8px 24px rgba(0,0,0,.12);
    z-index: 1000;
    animation: dropdown-show 0.2s ease;
}

@keyframes dropdown-show {
    from {
        opacity: 0;
        transform: translateY(8px);
    }
    to {
        opacity: 1;
        transform: translateY(0);
    }
}

.menu-item {
    padding: 14px 18px;
    cursor: pointer;
    font-size: 14px;
    color: #333;
    transition: background 0.15s ease;
}

.menu-item:hover {
    background: #f5f5f5;
}

.send-btn {
    width: 42px;
    height: 42px;
    border: none;
    border-radius: 50%;
    background: #0073ff;
    color: white;
    cursor: pointer;
    font-size: 18px;
    display: flex;
    align-items: center;
    justify-content: center;
    transition: background 0.2s ease, transform 0.15s ease;
}

.send-btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
}

.send-btn:not(:disabled):hover {
    background: #0060d9;
    transform: scale(1.05);
}

.send-btn:not(:disabled):active {
    transform: scale(0.95);
}

/* 滚动条样式 */
@keyframes pulse {
    0%, 100% {
        opacity: 1;
    }
    50% {
        opacity: 0.5;
    }
}
</style>
