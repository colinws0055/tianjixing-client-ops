<template>
  <view class="tickets">
    <view class="tickets__bar">
      <text class="tickets__title">我的工单</text>
      <view class="tickets__actions">
        <text class="tickets__action" @tap="fetchList">刷新</text>
        <text class="tickets__action tickets__action--primary" @tap="toggleForm">
          {{ formOpen ? '收起' : '提交工单' }}
        </text>
      </view>
    </view>

    <!-- 提交表单（折叠区块）：标题/描述必填，关联项目可选 -->
    <view v-if="formOpen" class="tickets__form">
      <view class="tickets__field">
        <text class="tickets__label">标题</text>
        <input
          v-model="form.title"
          class="tickets__input"
          :maxlength="255"
          placeholder="简要说明问题（必填，255 字内）"
          placeholder-class="tickets__placeholder"
        />
      </view>
      <view class="tickets__field">
        <text class="tickets__label">问题描述</text>
        <textarea
          v-model="form.content"
          class="tickets__textarea"
          placeholder="请描述遇到的问题（必填）"
          placeholder-class="tickets__placeholder"
        />
      </view>
      <view class="tickets__field">
        <text class="tickets__label">关联项目（可选）</text>
        <picker
          mode="selector"
          :range="projectOptions"
          :value="projectIndex"
          @change="onProjectChange"
        >
          <view class="tickets__picker">{{ projectOptions[projectIndex] || '不关联项目' }}</view>
        </picker>
      </view>
      <button
        class="tickets__submit"
        :loading="submitting"
        :disabled="submitting"
        @tap="submitTicket"
      >
        提交
      </button>
    </view>

    <view v-if="loading && tickets.length === 0" class="tickets__tip">加载中…</view>
    <view v-else-if="tickets.length === 0" class="tickets__tip">暂无工单，可通过右上角「提交工单」发起</view>
    <view
      v-else
      v-for="t in tickets"
      :key="t.id"
      class="tickets__item"
      @tap="openDetail(t.id)"
    >
      <view class="tickets__item-head">
        <text class="tickets__name">{{ t.title }}</text>
        <text :class="['tickets__badge', badgeClass(t.status)]">{{ t.status }}</text>
      </view>
      <view class="tickets__item-foot">
        <text class="tickets__time">{{ timeText(t.createdAt) }}</text>
        <text class="tickets__more">查看详情 ›</text>
      </view>
    </view>
  </view>
</template>

<script lang="ts">
import { computed, reactive, ref } from 'vue'
import Taro from '@tarojs/taro'
import { get, post } from '../../utils/request'
import type { ApiBody } from '../../utils/request'
import './index.scss'

// 工单列表行（GET /api/client/tickets 的 list 元素，契约字段）：
// 排序旧→新；assignee/customerId 等内部字段客户视角不展示。
interface TicketRow {
  id: number
  title: string
  status: string
  channel: string
  projectId: number
  createdAt: string
}

interface TicketListBody extends ApiBody {
  list: TicketRow[]
}

// 关联项目下拉数据源（GET /api/client/projects 复用既有接口，仅用两字段）
interface ProjectOptionRow {
  projectId: number
  projectName: string
}

interface ProjectListBody extends ApiBody {
  list: ProjectOptionRow[]
}

// 状态徽标三色（与内部后台 warning/primary/info 语义一致）：
// 待处理=橙、处理中=蓝、已关闭=灰
const STATUS_BADGE_CLASSES: Record<string, string> = {
  '待处理': 'tickets__badge--pending',
  '处理中': 'tickets__badge--processing',
  '已关闭': 'tickets__badge--closed'
}

// 下拉首项：不关联项目（projectId=0，与后端契约一致）
const NO_PROJECT_OPTION = '不关联项目'

export default {
  setup () {
    const loading = ref(false)
    const tickets = ref<TicketRow[]>([])
    // 提交表单折叠态与提交中标记
    const formOpen = ref(false)
    const submitting = ref(false)
    const form = reactive({ title: '', content: '' })
    // 关联项目下拉：首项「不关联项目」，其后为名下项目
    const projects = ref<ProjectOptionRow[]>([])
    const projectIndex = ref(0)

    const projectOptions = computed<string[]>(() => [
      NO_PROJECT_OPTION,
      ...projects.value.map(p => p.projectName)
    ])

    async function fetchList (): Promise<void> {
      loading.value = true
      try {
        const body = await get<TicketListBody>('/api/client/tickets')
        tickets.value = body.list || []
      } catch {
        // 未登录 401 已由 request 拦截跳登录页；其余错误已统一 toast
      } finally {
        loading.value = false
      }
    }

    // 下拉数据源：失败降级为仅「不关联项目」，不阻断提单（错误已统一 toast）
    async function fetchProjects (): Promise<void> {
      if (projects.value.length > 0) return
      try {
        const body = await get<ProjectListBody>('/api/client/projects')
        projects.value = body.list || []
      } catch {
        // 降级为不可关联项目
      }
    }

    function toggleForm (): void {
      formOpen.value = !formOpen.value
      if (formOpen.value) {
        fetchProjects()
      }
    }

    function onProjectChange (e: { detail: { value: number | string } }): void {
      projectIndex.value = Number(e.detail.value) || 0
    }

    async function submitTicket (): Promise<void> {
      if (submitting.value) return
      const title = form.title.trim()
      const content = form.content.trim()
      if (!title) {
        Taro.showToast({ title: '请填写标题', icon: 'none' })
        return
      }
      if (!content) {
        Taro.showToast({ title: '请填写问题描述', icon: 'none' })
        return
      }
      // 下标 0 为「不关联项目」；选中项目时取其真实 projectId
      const selected = projects.value[projectIndex.value - 1]
      const projectId = selected ? selected.projectId : 0
      submitting.value = true
      try {
        await post('/api/client/tickets', { title, content, projectId })
        Taro.showToast({ title: '提交成功', icon: 'success' })
        form.title = ''
        form.content = ''
        projectIndex.value = 0
        formOpen.value = false
        await fetchList()
      } catch {
        // 422（必填/标题过长）与 404（项目不属于本客户）已由 request 统一 toast
      } finally {
        submitting.value = false
      }
    }

    function badgeClass (status: string): string {
      return STATUS_BADGE_CLASSES[status] || 'tickets__badge--pending'
    }

    // RFC3339 截取到分钟：YYYY-MM-DD HH:mm（与内部后台口径一致）
    function timeText (createdAt: string): string {
      return createdAt ? createdAt.replace('T', ' ').slice(0, 16) : ''
    }

    function openDetail (id: number): void {
      Taro.navigateTo({ url: `/pages/ticket-detail/index?id=${id}` })
    }

    // 每次展示时刷新：进入页面、从详情页返回（状态可能已变化）都走这里
    Taro.useDidShow(() => { fetchList() })

    return {
      loading,
      tickets,
      formOpen,
      submitting,
      form,
      projectOptions,
      projectIndex,
      fetchList,
      toggleForm,
      onProjectChange,
      submitTicket,
      badgeClass,
      timeText,
      openDetail
    }
  }
}
</script>
