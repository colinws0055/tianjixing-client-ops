<template>
  <view class="costs">
    <view v-if="loading" class="costs__tip">加载中…</view>
    <view v-else-if="resources.length === 0" class="costs__tip">暂无云资源费用</view>
    <view v-for="r in resources" :key="r.resourceId" class="costs__item">
      <view class="costs__item-head">
        <text class="costs__name">{{ r.name }}</text>
        <text class="costs__price">{{ priceText(r.salePrice) }}</text>
      </view>
      <view class="costs__meta">
        <text class="costs__tag">{{ typeLabel(r.type) }}</text>
        <text class="costs__expire">到期日：{{ expireText(r.expireAt) }}</text>
      </view>
    </view>
    <view class="costs__note">以上为名下云资源的服务费用，如有疑问请联系服务顾问</view>
  </view>
</template>

<script lang="ts">
import { ref } from 'vue'
import Taro from '@tarojs/taro'
import { get } from '../../utils/request'
import type { ApiBody } from '../../utils/request'
import './index.scss'

// 云资源费用行（GET /api/client/cloud-resources 契约字段，逐字）：
// 仅售价——成本与差价字段在客户端接口不存在（PRD §5 成本保密红线）。
interface ResourceRow {
  resourceId: number
  name: string
  type: string
  // RFC3339 字符串或 null（无到期概念的资源为 null）
  expireAt: string | null
  salePrice: number
}

interface ResourceListBody extends ApiBody {
  list: ResourceRow[]
}

// 资源类型中文标签（cloud_resource.type 取值域：ecs/domain/cert/oss）
const TYPE_LABELS: Record<string, string> = {
  ecs: '云服务器',
  domain: '域名',
  cert: '证书',
  oss: '对象存储'
}

export default {
  setup () {
    const loading = ref(false)
    const resources = ref<ResourceRow[]>([])

    async function fetchList (): Promise<void> {
      loading.value = true
      try {
        const body = await get<ResourceListBody>('/api/client/cloud-resources')
        resources.value = body.list || []
      } catch {
        // 未登录 401 已由 request 拦截跳登录页；其余错误已统一 toast
      } finally {
        loading.value = false
      }
    }

    function typeLabel (type: string): string {
      return TYPE_LABELS[type] || type
    }

    // RFC3339 截取日期部分；null（无到期概念）显示「无」
    function expireText (expireAt: string | null): string {
      return expireAt ? expireAt.slice(0, 10) : '无'
    }

    function priceText (salePrice: number): string {
      return `¥ ${Number(salePrice).toFixed(2)}`
    }

    Taro.useDidShow(() => { fetchList() })

    return {
      loading,
      resources,
      typeLabel,
      expireText,
      priceText
    }
  }
}
</script>
