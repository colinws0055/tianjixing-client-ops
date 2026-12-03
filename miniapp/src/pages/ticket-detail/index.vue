<template>
  <view class="tdetail">
    <view v-if="loading && !ticket" class="tdetail__tip">加载中…</view>

    <template v-if="ticket">
      <!-- 信息卡 -->
      <view class="tdetail__head">
        <view class="tdetail__head-row">
          <text class="tdetail__title">{{ ticket.title }}</text>
          <text :class="['tdetail__badge', badgeClass(ticket.status)]">{{ ticket.status }}</text>
        </view>
        <view class="tdetail__meta">
          <text class="tdetail__meta-item">编号：{{ ticket.id }}</text>
          <text class="tdetail__meta-item">提交于 {{ timeText(ticket.createdAt) }}</text>
        </view>
        <view v-if="projectName" class="tdetail__meta">
          <text class="tdetail__meta-item">关联项目：{{ projectName }}</text>
        </view>
        <view class="tdetail__content">{{ ticket.content }}</view>
      </view>

      <!-- 时间线（评论按时间升序） -->
      <view class="tdetail__section">沟通时间线</view>
      <view v-if="comments.length === 0" class="tdetail__empty">暂无沟通记录</view>
      <view v-for="c in comments" :key="c.id" class="tdetail__comment">
        <view class="tdetail__comment-head">
          <text :class="['tdetail__author', authorClass(c.authorType)]">
            {{ authorLabel(c.authorType) }}
          </text>
          <text class="tdetail__time">{{ timeText(c.createdAt) }}</text>
        </view>
        <view class="tdetail__comment-body">{{ c.content }}</view>
      </view>
    </template>

    <!-- 底部评论输入：已关闭隐藏并提示 -->
    <view v-if="ticket && ticket.status === '已关闭'" class="tdetail__closed">工单已关闭</view>
    <view v-else-if="ticket" class="tdetail__reply">
      <input
        v-model="commentText"
        class="tdetail__input"
        placeholder="输入回复内容…"
        placeholder-class="tdetail__placeholder"
        confirm-type="send"
        @confirm="submitComment"
      />
      <button
        class="tdetail__send"
        size="mini"
        :loading="sending"
        :disabled="sending"
        @tap="submitComment"
      >
        发送
      </button>
    </view>
  </view>
</template>

<script lang="ts">
import { ref } from 'vue'
import Taro from '@tarojs/taro'
import { get, post } from '../../utils/request'
import type { ApiBody } from '../../utils/request'
import './index.scss'

// 工单主体（GET /api/client/tickets/:id 的 ticket，契约字段）：客户视角
// 不展示 assignee/customerId 等内部字段。
interface TicketInfo {
  id: number
  title: string
  content: string
  status: string
  channel: string
  projectId: number
  createdAt: string
}

// 时间线评论（comments 元素，契约字段）；AuthorId 含义由 AuthorType 解释，
// 客户视角不展示具体作者 ID，只展示角色标签。
interface CommentRow {
  id: number
  authorType: string
  authorId: number
  content: string
  createdAt: string
}

interface TicketDetailBody extends ApiBody {
  ticket: TicketInfo
  comments: CommentRow[]
}

// 名下项目行（用于把 projectId 映射为项目名，GET /api/client/projects 复用）
interface ProjectOptionRow {
  projectId: number
  projectName: string
}

interface ProjectListBody extends ApiBody {
  list: ProjectOptionRow[]
}

// 状态徽标三色（与列表页一致）
const STATUS_BADGE_CLASSES: Record<string, string> = {
  '待处理': 'tdetail__badge--pending',
  '处理中': 'tdetail__badge--processing',
  '已关闭': 'tdetail__badge--closed'
}

// 作者角色标签（authorType：customer=客户 / internal=工程师）
const AUTHOR_LABELS: Record<string, string> = {
  customer: '客户',
  internal: '工程师'
}

export default {
  setup () {
    const loading = ref(false)
    const ticket = ref<TicketInfo | null>(null)
    const comments = ref<CommentRow[]>([])
    const projectName = ref('')
    // 评论输入与发送中标记
    const commentText = ref('')
    const sending = ref(false)

    function currentTicketId (): number {
      const params = Taro.getCurrentInstance().router?.params || {}
      return Number(params.id) || 0
    }

    async function fetchDetail (): Promise<void> {
      const id = currentTicketId()
      if (!id) return
      loading.value = true
      try {
        const body = await get<TicketDetailBody>(`/api/client/tickets/${id}`)
        ticket.value = body.ticket || null
        comments.value = body.comments || []
        // 关联项目名映射：失败降级为不展示该行（错误已统一 toast）
        if (ticket.value && ticket.value.projectId > 0) {
          try {
            const projects = await get<ProjectListBody>('/api/client/projects')
            const hit = (projects.list || []).find(
              p => p.projectId === ticket.value?.projectId
            )
            projectName.value = hit ? hit.projectName : ''
          } catch {
            projectName.value = ''
          }
        }
      } catch {
        // 越权/不存在统一 404 已由 request 统一 toast
      } finally {
        loading.value = false
      }
    }

    async function submitComment (): Promise<void> {
      if (sending.value) return
      if (!ticket.value) return
      const content = commentText.value.trim()
      if (!content) {
        Taro.showToast({ title: '请输入回复内容', icon: 'none' })
        return
      }
      sending.value = true
      try {
        await post(`/api/client/tickets/${ticket.value.id}/comments`, { content })
        commentText.value = ''
        Taro.showToast({ title: '已回复', icon: 'success' })
        await fetchDetail()
      } catch {
        // 422（已关闭）与 404 已由 request 统一 toast
      } finally {
        sending.value = false
      }
    }

    function badgeClass (status: string): string {
      return STATUS_BADGE_CLASSES[status] || 'tdetail__badge--pending'
    }

    function authorLabel (authorType: string): string {
      return AUTHOR_LABELS[authorType] || authorType
    }

    function authorClass (authorType: string): string {
      return authorType === 'internal' ? 'tdetail__author--internal' : 'tdetail__author--customer'
    }

    // RFC3339 截取到分钟：YYYY-MM-DD HH:mm（与内部后台口径一致）
    function timeText (createdAt: string): string {
      return createdAt ? createdAt.replace('T', ' ').slice(0, 16) : ''
    }

    Taro.useDidShow(() => { fetchDetail() })

    return {
      loading,
      ticket,
      comments,
      projectName,
      commentText,
      sending,
      fetchDetail,
      submitComment,
      badgeClass,
      authorLabel,
      authorClass,
      timeText
    }
  }
}
</script>
