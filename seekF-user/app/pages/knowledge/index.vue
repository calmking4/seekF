<template>
    <div class="h-full bg-gray-100 p-4">
        <div class="bg-white rounded-lg shadow p-4 h-full flex flex-col">
            <div class="knowledge-header">
                <h1 class="text-xl font-medium">知识库管理</h1>
                <div class="knowledge-actions">
                    <el-button type="primary" class="header-button upload-button" @click="showUploadDialog">
                        <Icon name="uil:upload-alt" class="button-icon" />
                        上传知识文件
                    </el-button>
                    <el-button class="header-button back-button" @click="goBack">
                        <Icon name="uil:arrow-left" class="button-icon" />
                        返回
                    </el-button>
                </div>
            </div>

            <div v-if="docList.length === 0" class="flex-1 flex items-center justify-center text-gray-400">
                <div class="text-center">
                    <Icon name="uil:folder" class="text-6xl mb-4" />
                    <p>暂无知识文档</p>
                    <p class="text-sm mt-2">上传知识文档构建知识库</p>
                </div>
            </div>

            <div v-else class="flex-1 overflow-y-auto">
                <el-table :data="docList" stripe>
                    <el-table-column prop="file_name" label="文件名" min-width="200" />
                    <el-table-column prop="file_type" label="类型" width="80" />
                    <el-table-column prop="chunk_count" label="向量块" width="80" />
                    <el-table-column prop="created_at" label="上传时间" width="180" />
                    <el-table-column label="状态" min-width="110">
                        <template #default="{ row }">
                            <span :class="importStatusStyles[row.status]?.color ?? 'text-slate-600'">
                                {{ importStatusStyles[row.status]?.label ?? '未知状态' }}
                            </span>
                            <p v-if="row.import_error" class="text-xs text-red-600">{{ row.import_error }}</p>
                        </template>
                    </el-table-column>
                    <el-table-column label="操作" width="190">
                        <template #default="{ row }">
                            <el-button v-if="row.status === 'ready'" type="primary" size="small" text @click="handlePreview(row)">
                                预览
                            </el-button>
                            <el-button v-if="row.status === 'failed'" type="primary" size="small" text @click="handleRetry(row)">
                                重试
                            </el-button>
                            <el-button tag="a" :href="downloadUrl(row)" type="primary" size="small" text>
                                下载
                            </el-button>
                            <el-button type="danger" size="small" text @click="handleDelete(row)">
                                删除
                            </el-button>
                        </template>
                    </el-table-column>
                </el-table>
            </div>
        </div>

        <el-dialog v-model="uploadDialogVisible" title="上传知识文件" width="420px">
            <div class="upload-area" @click="triggerUpload">
                <input
                    ref="fileInput"
                    type="file"
                    class="hidden"
                    :accept="supportedFormats.map(format => '.' + format).join(',')"
                    @change="handleFileChange"
                />
                <div v-if="!selectedFile" class="upload-placeholder">
                    <Icon name="uil:upload-alt" class="text-4xl text-gray-400 mb-2" />
                    <p class="text-gray-600">点击或拖拽文件到此处上传</p>
                    <p class="text-sm text-gray-400 mt-1">支持 {{ supportedFormats.join('、') }}，单文件不超过 50 MB</p>
                </div>
                <div v-else class="file-info">
                    <Icon name="uil:file" class="text-4xl text-blue-500" />
                    <div class="file-name">{{ selectedFile.name }}</div>
                    <div class="file-size">{{ formatFileSize(selectedFile.size) }}</div>
                    <div class="file-type">.{{ selectedFile.name.split('.').pop() }}</div>
                </div>
            </div>

            <template #footer>
                <el-button @click="uploadDialogVisible = false">取消</el-button>
                <el-button type="primary" :loading="uploading" :disabled="!selectedFile" @click="handleUpload">
                    上传
                </el-button>
            </template>
        </el-dialog>

        <el-dialog v-model="previewDialogVisible" title="文档预览" width="700px">
            <div class="preview-content">
                <pre>{{ previewContent }}</pre>
            </div>
            <template #footer>
                <el-button @click="previewDialogVisible = false">关闭</el-button>
            </template>
        </el-dialog>
    </div>
</template>

<script setup>
import { CHUNK_SIZE, uploadFileResumable } from '~/composables/useResumableUpload'

const goBack = usePageBack('/aichat')
// 页面级 SEO
useSeoMeta({
  title: '知识库管理',
  description: '上传和管理您的知识文档，构建专属 AI 知识库。',
})

const knowledge = useKnowledge()
const apiBase = (useRuntimeConfig().public.apiBase || 'http://localhost:8080').replace(/\/$/, '')
const supportedFormats = ['pdf', 'docx', 'doc', 'pptx', 'ppt', 'txt', 'md', 'xlsx', 'xls', 'csv']
const importStatusStyles = {
    pending: { label: '等待处理', color: 'text-slate-600' },
    parsing: { label: '解析中', color: 'text-blue-700' },
    indexing: { label: '索引中', color: 'text-violet-700' },
    ready: { label: '可检索', color: 'text-emerald-700' },
    failed: { label: '导入失败', color: 'text-red-700' },
    deleting: { label: '删除中', color: 'text-amber-700' }
}
const downloadUrl = (row) => `${apiBase}/user/knowledge/download?uuid=${encodeURIComponent(row.uuid)}`
let refreshTimer
let refreshing = false

const docList = ref([])
const uploadDialogVisible = ref(false)
const selectedFile = ref(null)
const uploading = ref(false)
const fileInput = ref()
const previewDialogVisible = ref(false)
const previewContent = ref('')

const loadDocList = async () => {
    if (refreshing) return
    refreshing = true
    try {
        const list = await knowledge.getDocumentList()
        if (list) docList.value = list.map(item => ({ ...item, status: item.status || 'ready' }))
    } finally {
        refreshing = false
    }
}

const showUploadDialog = () => {
    selectedFile.value = null
    if (fileInput.value) {
        fileInput.value.value = ''
    }
    uploadDialogVisible.value = true
}

const triggerUpload = () => {
    fileInput.value?.click()
}

const handleFileChange = (event) => {
    const file = event.target.files?.[0]
    if (file) {
        selectedFile.value = file
    }
}

const formatFileSize = (bytes) => {
    if (bytes < 1024) return bytes + ' B'
    if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB'
    return (bytes / (1024 * 1024)).toFixed(1) + ' MB'
}

const handlePreview = async (row) => {
    const content = await knowledge.getDocumentContent(row.uuid)
    if (content) {
        previewContent.value = content
        previewDialogVisible.value = true
    } else {
        ElMessage.error('获取文件内容失败')
    }
}

const handleUpload = async () => {
    if (!selectedFile.value) {
        ElMessage.warning('请选择文件')
        return
    }

    const file = selectedFile.value
    const fileName = file.name
    const fileType = fileName.split('.').pop().toLowerCase()

    if (!supportedFormats.includes(fileType) || file.size <= 0 || file.size > 50_000_000) {
        ElMessage.warning('请选择受支持且不超过 50 MB 的非空文档')
        return
    }

    uploading.value = true

    try {
        let fileUrl
        if (file.size > CHUNK_SIZE) {
            const upload = await uploadFileResumable(file, 'knowledge_doc')
            fileUrl = upload.url
        } else {
            const formData = new FormData()
            formData.append('file', file)
            formData.append('fileType', 'knowledge_doc')
            const response = await fetch(`${apiBase}/user/file/upload`, {
                method: 'POST', body: formData, credentials: 'include'
            })
            const data = await response.json()
            if (data.code !== 200) throw new Error(data.message || '文件上传失败')
            fileUrl = data.data.url
        }
        const result = await knowledge.addDocument(fileName, fileUrl, fileType)
        if (!result) throw new Error('添加知识文档失败')
        ElMessage.success('已提交导入')
        uploadDialogVisible.value = false
        await loadDocList()
    } catch (error) {
        ElMessage.error(error.message || '上传失败')
    } finally {
        uploading.value = false
    }
}

const handleRetry = async (row) => {
    if (await knowledge.retryDocument(row.uuid)) {
        ElMessage.success('已重新提交导入')
        await loadDocList()
    } else {
        ElMessage.error('重新提交导入失败')
    }
}

const handleDelete = async (row) => {
    try {
        await ElMessageBox.confirm('确定要删除这个知识文档吗？', '提示', {
            confirmButtonText: '确定',
            cancelButtonText: '取消',
            type: 'warning'
        })

        const success = await knowledge.removeDocument(row.uuid)
        if (success) {
            ElMessage.success('删除成功')
            await loadDocList()
        } else {
            ElMessage.error('删除失败')
        }
    } catch {
        // 用户取消
    }
}

onMounted(async () => {
    refreshTimer = setInterval(() => {
        if (docList.value.some(doc => ['pending', 'parsing', 'indexing'].includes(doc.status))) {
            void loadDocList()
        }
    }, 3000)
    await loadDocList()
})
onBeforeUnmount(() => clearInterval(refreshTimer))
</script>

<style scoped>
.knowledge-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 16px;
    margin-bottom: 20px;
}
.knowledge-actions {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-left: auto;
}
.header-button {
    height: 40px;
    margin-left: 0;
    padding: 0 18px;
    border-radius: 10px;
    font-weight: 500;
    transition: background-color 0.2s, border-color 0.2s, box-shadow 0.2s;
}
.button-icon {
    margin-right: 6px;
    font-size: 18px;
}
.upload-button {
    box-shadow: 0 3px 8px rgb(64 158 255 / 18%);
}
.upload-button:hover {
    box-shadow: 0 4px 12px rgb(64 158 255 / 28%);
}
.back-button {
    color: #475569;
    background-color: #f8fafc;
    border-color: #e2e8f0;
}
.back-button:hover,
.back-button:focus-visible {
    color: #2563eb;
    background-color: #eff6ff;
    border-color: #93c5fd;
}
.upload-area {
    border: 2px dashed #dcdfe6;
    border-radius: 8px;
    padding: 40px 20px;
    text-align: center;
    cursor: pointer;
    transition: all 0.3s;
}
.upload-area:hover {
    border-color: #409eff;
    background-color: #f5f7fa;
}
.upload-placeholder {
    pointer-events: none;
}
.file-info {
    display: flex;
    align-items: center;
    gap: 12px;
}
.file-info .file-name {
    flex: 1;
    text-align: left;
    font-weight: 500;
    color: #303133;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}
.file-info .file-size {
    color: #909399;
    font-size: 13px;
}
.file-info .file-type {
    background: #ecf5ff;
    color: #409eff;
    padding: 2px 8px;
    border-radius: 4px;
    font-size: 12px;
    font-weight: 500;
}

.preview-content {
    max-height: 500px;
    overflow-y: auto;
    background: #f8f9fa;
    padding: 16px;
    border-radius: 6px;
}
.preview-content pre {
    white-space: pre-wrap;
    word-wrap: break-word;
    font-family: 'Microsoft YaHei', sans-serif;
    font-size: 14px;
    line-height: 1.6;
    margin: 0;
}
</style>
