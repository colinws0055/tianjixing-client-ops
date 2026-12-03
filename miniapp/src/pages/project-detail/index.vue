<template>
  <view class="detail">
    <view v-if="project" class="detail__head">
      <view class="detail__head-row">
        <text class="detail__name">{{ project.projectName }}</text>
        <text class="detail__status">{{ project.status }}</text>
      </view>
      <view class="detail__forms">
        <text v-for="f in formTags(project.forms)" :key="f" class="detail__form-tag">{{ f }}</text>
      </view>
    </view>

    <view class="detail__section">交付清单</view>
    <view v-if="loading && items.length === 0" class="detail__tip">加载中…</view>
    <view v-else-if="items.length === 0" class="detail__tip">暂无清单项</view>
    <view v-for="it in items" :key="it.itemId" class="detail__item">
      <view class="detail__item-head">
        <text class="detail__item-name">{{ it.itemName }}</text>
        <text :class="['detail__badge', badgeClass(it.status)]">{{ it.status }}</text>
      </view>
      <view class="detail__item-form">
        <text class="detail__form-tag">{{ formLabel(it.form) }}</text>
      </view>
      <view class="detail__actions">
        <button
          class="detail__btn detail__btn--ghost"
          size="mini"
          :disabled="busyItemId === it.itemId"
          @tap="chooseFromAlbum(it.itemId)"
        >
          拍照 / 相册
        </button>
        <button
          class="detail__btn detail__btn--ghost"
          size="mini"
          :disabled="busyItemId === it.itemId"
          @tap="chooseFromChat(it.itemId)"
        >
          从聊天选择
        </button>
        <!-- 确认按钮仅「已收集」状态可点（后端也按此校验，其他状态 422） -->
        <button
          v-if="it.status === '已收集'"
          class="detail__btn detail__btn--primary"
          size="mini"
          :loading="busyItemId === it.itemId"
          :disabled="busyItemId === it.itemId"
          @tap="confirmItem(it.itemId)"
        >
          确认
        </button>
      </view>
    </view>
  </view>
</template>

<script lang="ts">
import { ref } from 'vue'
import Taro from '@tarojs/taro'
import { get, put, uploadFile } from '../../utils/request'
import type { ApiBody } from '../../utils/request'
import './index.scss'

// 清单项行（GET /api/client/projects/:id 的 items 元素，契约字段）
interface ChecklistItemRow {
  itemId: number
  itemName: string
  form: string
  status: string
}

// 项目详情响应体（契约字段：主体四字段 + items 清单）
interface ProjectDetailBody extends ApiBody {
  projectId: number
  projectName: string
  status: string
  forms: string
  items: ChecklistItemRow[]
}

// 形态中文标签（与内部后台口径一致：web/miniapp/cloud）
const FORM_LABELS: Record<string, string> = {
  web: 'Web',
  miniapp: '小程序',
  cloud: '云服务'
}

// 清单状态徽标三色（契约钉死）：未收集=灰、已收集=蓝、已确认=绿
const STATUS_BADGE_CLASSES: Record<string, string> = {
  '未收集': 'detail__badge--pending',
  '已收集': 'detail__badge--collected',
  '已确认': 'detail__badge--confirmed'
}

export default {
  setup () {
    const loading = ref(false)
    const project = ref<ProjectDetailBody | null>(null)
    const items = ref<ChecklistItemRow[]>([])
    // 当前上传/确认中的清单项 id（按项粒度防重复提交）
    const busyItemId = ref(0)

    function currentProjectId (): number {
      const params = Taro.getCurrentInstance().router?.params || {}
      return Number(params.id) || 0
    }

    async function fetchDetail (): Promise<void> {
      const id = currentProjectId()
      if (!id) return
      loading.value = true
      try {
        const body = await get<ProjectDetailBody>(`/api/client/projects/${id}`)
        project.value = body
        items.value = body.items || []
      } catch {
        // 错误与 401 拦截已由 request 统一处理
      } finally {
        loading.value = false
      }
    }

    function formLabel (form: string): string {
      return FORM_LABELS[form] || form
    }

    function formTags (forms: string): string[] {
      return (forms || '').split(',').filter(Boolean).map(f => FORM_LABELS[f] || f)
    }

    function badgeClass (status: string): string {
      return STATUS_BADGE_CLASSES[status] || 'detail__badge--pending'
    }

    // 统一上传入口：选完文件后经 uploadFile 归档（multipart 字段名 file），
    // 成功后刷新详情（清单项状态由后端置「已收集」）
    async function uploadItemFile (itemId: number, filePath: string): Promise<void> {
      if (busyItemId.value) return
      busyItemId.value = itemId
      try {
        await uploadFile({ url: `/api/client/checklist-item/${itemId}/file`, filePath })
        Taro.showToast({ title: '上传成功', icon: 'success' })
        await fetchDetail()
      } catch {
        // 失败（413/422 等）已由 uploadFile 统一 toast
      } finally {
        busyItemId.value = 0
      }
    }

    // 拍照 / 相册（图片资料入口）
    async function chooseFromAlbum (itemId: number): Promise<void> {
      if (busyItemId.value) return
      try {
        const res = await Taro.chooseImage({ count: 1, sourceType: ['album', 'camera'] })
        const filePath = (res.tempFilePaths && res.tempFilePaths[0]) || ''
        if (!filePath) return
        await uploadItemFile(itemId, filePath)
      } catch {
        // 用户取消选择：无操作
      }
    }

    // 从聊天记录选文件（type=file 入口）
    async function chooseFromChat (itemId: number): Promise<void> {
      if (busyItemId.value) return
      try {
        const res = await Taro.chooseMessageFile({ count: 1, type: 'file' })
        const file = (res.tempFiles && res.tempFiles[0]) || null
        if (!file || !file.path) return
        await uploadItemFile(itemId, file.path)
      } catch {
        // 用户取消选择：无操作
      }
    }

    // 确认清单项（仅「已收集」→「已确认」；并发下状态已变时后端 422）
    async function confirmItem (itemId: number): Promise<void> {
      if (busyItemId.value) return
      busyItemId.value = itemId
      try {
        await put(`/api/client/checklist-item/${itemId}/confirm`)
        Taro.showToast({ title: '已确认', icon: 'success' })
        await fetchDetail()
      } catch {
        // 失败已由 request 统一 toast
      } finally {
        busyItemId.value = 0
      }
    }

    Taro.useDidShow(() => { fetchDetail() })

    return {
      loading,
      project,
      items,
      busyItemId,
      formLabel,
      formTags,
      badgeClass,
      chooseFromAlbum,
      chooseFromChat,
      confirmItem
    }
  }
}
</script>
