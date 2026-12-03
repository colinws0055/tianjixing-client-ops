<script setup lang="ts">
import type { LeadStatItem } from '#/api/core/lead';
import type { TicketItem } from '#/api/core/ticket';

import { computed, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';

import {
  Bell,
  Check,
  Download,
  Inbox,
  List,
  Plus,
  UserRoundPen,
} from '@vben/icons';

import {
  ElButton,
  ElCard,
  ElEmpty,
  ElSkeleton,
} from 'element-plus';

import { getAlertRecordPageApi } from '#/api/core/alertRecord';
import { getTicketPageApi } from '#/api/core/ticket';
import { getLeadStatsApi } from '#/api/core/lead';
import { getProjectPageApi } from '#/api/core/project';

import { StatCard, StatusCell } from '#/views/components';

defineOptions({ name: 'Dashboard' });

const router = useRouter();

// ---- 问候语 ----

const greeting = computed(() => {
  const hour = new Date().getHours();
  if (hour < 6) return '夜深了';
  if (hour < 12) return '早上好';
  if (hour < 14) return '中午好';
  if (hour < 18) return '下午好';
  return '晚上好';
});

const today = new Date().toLocaleDateString('zh-CN', {
  month: 'long',
  day: 'numeric',
  weekday: 'long',
});

// ---- 统计卡（数据全部来自既有列表接口，失败静默降级为 0/空） ----

const loading = ref(false);

const leadStats = ref<LeadStatItem[]>([]);
const projectActiveCount = ref(0);
const ticketOpenCount = ref(0);
const alertPendingCount = ref(0);

const leadTotal = computed(() =>
  leadStats.value.reduce((sum, r) => sum + r.total, 0),
);
const leadConverted = computed(() =>
  leadStats.value.reduce((sum, r) => sum + r.converted, 0),
);
const leadRate = computed(() =>
  leadTotal.value === 0
    ? '0.0'
    : ((leadConverted.value / leadTotal.value) * 100).toFixed(1),
);

async function loadOverview() {
  loading.value = true;
  try {
    await Promise.all([
      getLeadStatsApi({}).then((r) => (leadStats.value = r)),
      getProjectPageApi({ pageIndex: 1, pageSize: 1, status: '进行中' }).then(
        (r) => (projectActiveCount.value = r.count ?? 0),
      ),
      getTicketPageApi({ pageIndex: 1, pageSize: 1, status: '待处理' }).then(
        (r) => (ticketOpenCount.value = r.count ?? 0),
      ),
      getAlertRecordPageApi({ pageIndex: 1, pageSize: 1, status: 'pending' }).then(
        (r) => (alertPendingCount.value = r.count ?? 0),
      ),
    ]);
  } catch {
    // 单项失败不影响其余卡片：各接口已各自降级
  } finally {
    loading.value = false;
  }
}

// ---- 待办区（待处理工单 + 待发送提醒） ----

interface TodoItem {
  id: number;
  title: string;
  desc: string;
  kind: 'alert' | 'ticket';
}

const todos = ref<TodoItem[]>([]);
const todosLoading = ref(false);

async function loadTodos() {
  todosLoading.value = true;
  try {
    const [ticketRes, alertRes] = await Promise.all([
      getTicketPageApi({ pageIndex: 1, pageSize: 5, status: '待处理' }),
      getAlertRecordPageApi({ pageIndex: 1, pageSize: 5, status: 'pending' }),
    ]);
    const ticketTodos: TodoItem[] = (ticketRes.list ?? []).map((t: TicketItem) => ({
      id: t.id,
      title: t.title,
      desc: `工单 · ${t.createdAt.slice(0, 10)}`,
      kind: 'ticket' as const,
    }));
    const alertTodos: TodoItem[] = (alertRes.list ?? []).map(
      (r: { createdAt: string; id: number; objectName: string; type: string }) => ({
        id: r.id,
        title: r.objectName,
        desc: `提醒待处理 · ${r.createdAt.slice(0, 10)}`,
        kind: 'alert' as const,
      }),
    );
    todos.value = [...ticketTodos, ...alertTodos].slice(0, 8);
  } catch {
    todos.value = [];
  } finally {
    todosLoading.value = false;
  }
}

function goto(path: string) {
  void router.push(path);
}

/** 待办点击跳转：工单 → 工单列表；提醒 → 提醒记录 */
function gotoTodo(item: TodoItem) {
  goto(item.kind === 'ticket' ? '/ticket/index' : '/alert/record');
}

// ---- 快捷入口 ----

const quickLinks = [
  { desc: '录入或导入新线索', icon: UserRoundPen, title: '线索管理', path: '/crm/lead' },
  { desc: '客户档案与联系人', icon: List, title: '客户档案', path: '/crm/customer' },
  { desc: '进行中的交付项目', icon: List, title: '项目管理', path: '/crm/project' },
  { desc: '处理客户与内部工单', icon: Inbox, title: '工单管理', path: '/ticket/index' },
  { desc: '认领与静默提醒', icon: Bell, title: '提醒记录', path: '/alert/record' },
  { desc: '存量数据批量导入', icon: Download, title: '台账导入', path: '/ledger/import' },
];

onMounted(() => {
  void loadOverview();
  void loadTodos();
});
</script>

<template>
  <div class="p-4">
    <!-- 欢迎条 -->
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border bg-card px-6 py-5">
      <div>
        <div class="text-xl font-semibold">{{ greeting }}，欢迎回来</div>
        <div class="mt-1 text-sm text-gray-500">{{ today }} · 这里是今天的业务概览</div>
      </div>
      <div class="flex flex-wrap gap-2">
        <ElButton type="primary" :icon="Plus" @click="goto('/crm/lead')">录入线索</ElButton>
        <ElButton :icon="Check" @click="goto('/crm/customer')">新建客户</ElButton>
        <ElButton :icon="Inbox" @click="goto('/ticket/index')">代建工单</ElButton>
      </div>
    </div>

    <!-- 统计卡 -->
    <div v-loading="loading" class="stat-grid mb-4">
      <StatCard
        :value="leadTotal"
        :foot="`已转化 ${leadConverted} 条 · 转化率 ${leadRate}%`"
        :icon="UserRoundPen"
        label="线索总数"
        tone="blue"
        unit="条"
      />
      <StatCard
        :value="projectActiveCount"
        :icon="List"
        label="进行中项目"
        tone="cyan"
        unit="个"
      />
      <StatCard
        :value="ticketOpenCount"
        :icon="Inbox"
        label="待处理工单"
        tone="orange"
        unit="单"
      />
      <StatCard
        :value="alertPendingCount"
        :icon="Bell"
        label="待处理提醒"
        tone="red"
        unit="条"
      />
    </div>

    <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
      <!-- 待办 -->
      <ElCard shadow="never">
        <template #header>
          <div class="flex items-center justify-between">
            <span class="font-semibold">待办事项</span>
            <ElButton link type="primary" @click="goto('/ticket/index')">
              查看全部工单
            </ElButton>
          </div>
        </template>
        <ElSkeleton :loading="todosLoading" :rows="4" animated>
          <template v-if="todos.length > 0">
            <div
              v-for="item in todos"
              :key="`${item.kind}-${item.id}`"
              class="flex cursor-pointer items-center justify-between border-b border-border py-2.5 last:border-0"
              @click="gotoTodo(item)"
            >
              <div class="min-w-0">
                <div class="truncate text-sm">{{ item.title }}</div>
                <div class="mt-0.5 text-xs text-gray-400">{{ item.desc }}</div>
              </div>
              <StatusCell
                :text="item.kind === 'ticket' ? '待处理' : '待发送'"
                :tone="item.kind === 'ticket' ? 'warning' : 'warning'"
              />
            </div>
          </template>
          <ElEmpty v-else :image-size="80" description="暂无待办，一切正常" />
        </ElSkeleton>
      </ElCard>

      <!-- 快捷入口 -->
      <ElCard shadow="never">
        <template #header>
          <span class="font-semibold">快捷入口</span>
        </template>
        <div class="grid grid-cols-2 gap-2 sm:grid-cols-3">
          <div
            v-for="link in quickLinks"
            :key="link.path"
            class="flex cursor-pointer flex-col items-center gap-2 rounded-md border border-border px-2 py-4 transition-colors hover:border-primary hover:bg-accent"
            @click="goto(link.path)"
          >
            <el-icon :size="24" class="text-primary"><component :is="link.icon" /></el-icon>
            <div class="text-sm font-medium">{{ link.title }}</div>
            <div class="text-center text-xs text-gray-400">{{ link.desc }}</div>
          </div>
        </div>
      </ElCard>
    </div>
  </div>
</template>
