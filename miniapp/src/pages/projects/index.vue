<template>
  <view class="projects">
    <view class="projects__bar">
      <text class="projects__title">我的项目</text>
      <view class="projects__links">
        <text class="projects__costs" @tap="goCosts">费用</text>
        <text class="projects__costs" @tap="goTickets">工单</text>
      </view>
    </view>

    <view v-if="loading" class="projects__tip">加载中…</view>
    <view v-else-if="projects.length === 0" class="projects__tip">暂无项目</view>
    <view
      v-else
      v-for="p in projects"
      :key="p.projectId"
      class="projects__item"
      @tap="openDetail(p.projectId)"
    >
      <view class="projects__item-head">
        <text class="projects__name">{{ p.projectName }}</text>
        <text class="projects__status">{{ p.status }}</text>
      </view>
      <view class="projects__forms">
        <text v-for="f in formTags(p.forms)" :key="f" class="projects__form-tag">{{ f }}</text>
      </view>
    </view>
  </view>
</template>

<script lang="ts">
import { ref } from 'vue'
import Taro from '@tarojs/taro'
import { get } from '../../utils/request'
import type { ApiBody } from '../../utils/request'
import './index.scss'

// 项目列表行（GET /api/client/projects 契约字段，仅这四个）
interface ProjectRow {
  projectId: number
  projectName: string
  status: string
  forms: string
}

interface ProjectListBody extends ApiBody {
  list: ProjectRow[]
}

// 形态中文标签（与内部后台口径一致：web/miniapp/cloud）
const FORM_LABELS: Record<string, string> = {
  web: 'Web',
  miniapp: '小程序',
  cloud: '云服务'
}

export default {
  setup () {
    const loading = ref(false)
    const projects = ref<ProjectRow[]>([])

    async function fetchList (): Promise<void> {
      loading.value = true
      try {
        const body = await get<ProjectListBody>('/api/client/projects')
        projects.value = body.list || []
      } catch {
        // 未登录 401 已由 request 拦截跳登录页；其余错误已统一 toast
      } finally {
        loading.value = false
      }
    }

    // forms 为逗号串（web/miniapp/cloud），转中文标签展示
    function formTags (forms: string): string[] {
      return (forms || '').split(',').filter(Boolean).map(f => FORM_LABELS[f] || f)
    }

    function openDetail (projectId: number): void {
      Taro.navigateTo({ url: `/pages/project-detail/index?id=${projectId}` })
    }

    function goCosts (): void {
      Taro.navigateTo({ url: '/pages/costs/index' })
    }

    function goTickets (): void {
      Taro.navigateTo({ url: '/pages/tickets/index' })
    }

    // 首页：每次展示时刷新（登录 reLaunch 进来、从详情页返回都走这里）
    Taro.useDidShow(() => { fetchList() })

    return {
      loading,
      projects,
      formTags,
      openDetail,
      goCosts,
      goTickets
    }
  }
}
</script>
