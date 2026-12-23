export const useKnowledge = () => {
    const addDocument = async (fileName, fileUrl, fileType) => {
        try {
            const res = await useApi$('/user/knowledge/add', {
                method: 'POST',
                body: {
                    file_name: fileName,
                    file_url: fileUrl,
                    file_type: fileType
                }
            })
            if (res?.code === 200) {
                return res.data
            }
            return null
        } catch (error) {
            console.error('添加知识文档失败:', error)
            return null
        }
    }

    const getDocumentList = async () => {
        try {
            const res = await useApi$('/user/knowledge/list', {
                method: 'POST'
            })
            if (res?.code === 200) {
                return res.data.list || []
            }
            return null
        } catch (error) {
            console.error('获取知识文档列表失败:', error)
            return null
        }
    }

    const removeDocument = async (uuid) => {
        try {
            const res = await useApi$('/user/knowledge/remove', {
                method: 'POST',
                body: { uuid }
            })
            if (res?.code === 200) {
                return true
            }
            return false
        } catch (error) {
            console.error('删除知识文档失败:', error)
            return false
        }
    }

    const retryDocument = async (uuid) => {
        try {
            const res = await useApi$('/user/knowledge/retry', { method: 'POST', body: { uuid } })
            return res?.code === 200
        } catch {
            return false
        }
    }

    const getDocumentPreview = async (uuid, chunkNumbers = []) => {
        try {
            const res = await useApi$('/user/knowledge/content', {
                method: 'POST',
                body: chunkNumbers.length ? { uuid, chunk_numbers: chunkNumbers } : { uuid }
            })
            if (res?.code === 200) {
                return res.data
            }
            return null
        } catch (error) {
            console.error('获取文件内容失败:', error)
            return null
        }
    }

    const getDocumentContent = async (uuid) => (await getDocumentPreview(uuid))?.content ?? null

    return {
        addDocument,
        getDocumentList,
        removeDocument,
        retryDocument,
        getDocumentContent,
        getDocumentPreview
    }
}
