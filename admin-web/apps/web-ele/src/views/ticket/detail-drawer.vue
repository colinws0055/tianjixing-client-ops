<script setup lang="ts">
import type { TicketDetail } from '#/api/core/ticket';
import type { CustomerItem } from '#/api/core/customer';
import type { SysUserItem } from '#/api/core/sysUser';

import { computed, ref } from 'vue';

import { useVbenDrawer } from '@vben/common-ui';

import {
  ElButton,
  ElCard,
  ElDescriptions,
  ElDescriptionsItem,
  ElInput,
  ElMessage,
  ElMessageBox,
  ElOption,
  ElSelect,
  ElTimeline,
  ElTimelineItem,
} from 'element-plus';

import { getCustomerPageApi } from '#/api/core/customer';
import { getProjectPageApi } from '#/api/core/project';
import { getSysUserPageApi } from '#/api/core/sysUser';
import {
  assignTicketApi,
  changeTicketStatusApi,
  commentTicketApi,
  getTicketApi,
} from '#/api/core/ticket';

import { StatusCell } from '#/views/components';

import TicketEditModal from './edit-modal.vue';

/**
 * 工单详情抽屉（复用客户/项目详情的抽屉模式，替代原独立路由页）。
 * 功能与原 detail.vue 一致：状态流转、指派、内部回复、编辑、沟通时间线。
 */
const emits = defineEmits<{ changed: [] }>();

/** 状态流转：只允许相邻前进，与后端 service.Transition 一致 */
const NEXT_STATUS: Record<string, string> = {
  待处理: '处理中',
  处理中: '已关闭',
};

/** 工单状态徽标色阶：待处理=橙、处理中=蓝、已关闭=灰 */
const STATUS_TONE: Record<
  string,
  'danger' | 'info' | 'primary' | 'success' | 'warning'
> = {
  待处理: 'warning',
  处理中: 'primary',
  已关闭: 'info',
};

const ticketId = ref(0);
const detail = ref<TicketDetail | null>(null);
const loading = ref(false);

const customers = ref<CustomerItem[]>([]);
const users = ref<SysUserItem[]>([]);
/** 项目名映射：projectId → projectName，用于详情描述区展示 */
const projectNames = ref<Record<number, string>>({});

const editModal = ref<InstanceType<typeof TicketEditModal>>();

const nextStatus = computed(() =>
  detail.value ? (NEXT_STATUS[detail.value.status] ?? null) : null,
);

const canComment = computed(
  () => !!detail.value && detail.value.status !== '已关闭',
);

function statusTone(status: string): 'danger' | 'info' | 'primary' | 'success' | 'warning' {
  return STATUS_TONE[status] ?? 'info';
}

function customerName(customerId: number) {
  return (
    customers.value.find((c) => c.customerId === customerId)?.companyName ??
    String(customerId)
  );
}

/** 指派人显示名：优先昵称，回退用户名 */
function userName(userId: number) {
  if (!userId) return '';
  const u = users.value.find((x) => x.userId === userId);
  return u ? u.nickName || u.username : String(userId);
}

function commentAuthor(type: string, authorId: number) {
  return type === 'internal'
    ? `内部：${userName(authorId)}`
    : `客户联系人（ID ${authorId}）`;
}

/** 关联项目显示名：映射命中取项目名，0 表示不关联，其余回退显示 ID */
function projectName(projectId: number) {
  if (!projectId) return '不关联';
  return projectNames.value[projectId] ?? `项目 #${projectId}`;
}

/** RFC3339 时间统一展示：YYYY-MM-DD HH:mm */
function formatDateTime(value: null | string) {
  return value ? value.replace('T', ' ').slice(0, 16) : '-';
}

/**
 * 字典/选项请求：失败只降级为空选项（错误提示由请求层统一弹出），
 * 不阻断主数据加载
 */
async function fetchOptions() {
  try {
    const [customerRes, userRes] = await Promise.all([
      getCustomerPageApi({ pageIndex: 1, pageSize: 500 }),
      getSysUserPageApi({ pageIndex: 1, pageSize: 500 }),
    ]);
    customers.value = customerRes.list ?? [];
    users.value = userRes.list ?? [];
  } catch {
    // 降级为空选项：客户名/指派人回退显示 ID
  }
  // 项目名映射独立加载：失败降级为「项目 #ID」显示
  try {
    const projectRes = await getProjectPageApi({ pageIndex: 1, pageSize: 500 });
    const mapping: Record<number, string> = {};
    for (const p of projectRes.list ?? []) {
      mapping[p.projectId] = p.projectName;
    }
    projectNames.value = mapping;
  } catch {
    projectNames.value = {};
  }
}

async function fetchDetail() {
  if (!ticketId.value) return;
  loading.value = true;
  try {
    detail.value = await getTicketApi(ticketId.value);
  } catch {
    // 错误提示由请求层统一弹出（如 404 工单不存在）
  } finally {
    loading.value = false;
  }
}

function openEdit() {
  if (detail.value) editModal.value?.open(detail.value);
}

async function handleStatusChange(to: string) {
  if (!detail.value) return;
  try {
    await ElMessageBox.confirm(
      `确认将工单状态由「${detail.value.status}」流转为「${to}」？`,
      '提示',
      { type: 'warning' },
    );
  } catch {
    return; // 用户取消
  }
  try {
    await changeTicketStatusApi(detail.value.id, to);
    ElMessage.success('状态已更新');
    await fetchDetail();
    emits('changed');
  } catch {
    // 错误提示由请求层统一弹出（非法流转后端返回 422）
  }
}

async function handleAssign(assignee: number) {
  if (!detail.value) return;
  try {
    await assignTicketApi(detail.value.id, assignee);
    ElMessage.success(assignee === 0 ? '已取消指派' : '指派成功');
    await fetchDetail();
    emits('changed');
  } catch {
    // 错误提示由请求层统一弹出；失败回滚显示
    await fetchDetail();
  }
}

/** 内部回复：走 POST /ticket/:id/comment，成功后刷新时间线 */
const commentContent = ref('');
const commentSending = ref(false);

async function handleComment() {
  if (!detail.value) return;
  if (!commentContent.value.trim()) {
    ElMessage.warning('回复内容必填');
    return;
  }
  commentSending.value = true;
  try {
    await commentTicketApi(detail.value.id, commentContent.value.trim());
    ElMessage.success('回复已添加');
    commentContent.value = '';
    await fetchDetail();
  } catch {
    // 错误提示由请求层统一弹出（如 422 已关闭）
  } finally {
    commentSending.value = false;
  }
}

const [Drawer, drawerApi] = useVbenDrawer({
  class: 'w-[640px] max-w-[92vw]',
  footer: false,
});

function open(id: number) {
  ticketId.value = id;
  detail.value = null;
  commentContent.value = '';
  drawerApi.setState({ title: `工单详情 #${id}` }).open();
  void fetchOptions();
  void fetchDetail();
}

defineExpose({ open });
</script>

<template>
  <Drawer>
    <div v-loading="loading" class="flex flex-col gap-4 px-1">
      <template v-if="detail">
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-base font-semibold">{{ detail.title }}</span>
          <StatusCell
            :text="detail.status"
            :tone="statusTone(detail.status)"
          />
          <span
            v-if="detail.channel === 'internal'"
            class="rounded bg-gray-100 px-1.5 py-0.5 text-xs text-gray-500"
          >
            内部代建
          </span>
          <span v-else class="rounded bg-gray-100 px-1.5 py-0.5 text-xs text-gray-500">
            小程序
          </span>
          <span class="flex-1"></span>
          <ElButton
            v-if="nextStatus"
            type="primary"
            size="small"
            @click="handleStatusChange(nextStatus)"
          >
            置为「{{ nextStatus }}」
          </ElButton>
          <ElButton size="small" @click="openEdit">编辑</ElButton>
        </div>

        <ElCard shadow="never">
          <ElDescriptions :column="2" border size="small">
            <ElDescriptionsItem label="编号">
              {{ detail.id }}
            </ElDescriptionsItem>
            <ElDescriptionsItem label="客户">
              {{ customerName(detail.customerId) }}
            </ElDescriptionsItem>
            <ElDescriptionsItem label="关联项目">
              {{ projectName(detail.projectId) }}
            </ElDescriptionsItem>
            <ElDescriptionsItem label="创建时间">
              {{ formatDateTime(detail.createdAt) }}
            </ElDescriptionsItem>
            <ElDescriptionsItem label="指派给" :span="2">
              <ElSelect
                :model-value="detail.assignee"
                class="w-60"
                filterable
                @change="(val: number) => handleAssign(val)"
              >
                <ElOption label="未指派" :value="0" />
                <ElOption
                  v-for="u in users"
                  :key="u.userId"
                  :label="u.nickName || u.username"
                  :value="u.userId"
                />
              </ElSelect>
            </ElDescriptionsItem>
            <ElDescriptionsItem label="问题描述" :span="2">
              <span class="whitespace-pre-wrap">{{ detail.content }}</span>
            </ElDescriptionsItem>
          </ElDescriptions>
        </ElCard>

        <ElCard shadow="never">
          <template #header>
            <span class="font-semibold">沟通时间线</span>
          </template>
          <ElTimeline v-if="detail.comments.length > 0" class="px-1">
            <ElTimelineItem
              v-for="c in detail.comments"
              :key="c.id"
              :timestamp="formatDateTime(c.createdAt)"
              :type="c.authorType === 'internal' ? 'primary' : 'warning'"
            >
              <div class="flex items-center gap-2">
                <StatusCell
                  :text="c.authorType === 'internal' ? '内部' : '客户'"
                  :tone="c.authorType === 'internal' ? 'primary' : 'warning'"
                />
                <span class="text-xs text-gray-500">
                  {{ commentAuthor(c.authorType, c.authorId) }}
                </span>
              </div>
              <div class="whitespace-pre-wrap">{{ c.content }}</div>
            </ElTimelineItem>
          </ElTimeline>
          <div v-else class="text-sm text-gray-400">暂无沟通记录</div>

          <!-- 回复：已关闭工单隐藏（后端同样拒绝 422） -->
          <div v-if="canComment" class="mt-4 flex items-start gap-2">
            <ElInput
              v-model="commentContent"
              type="textarea"
              :rows="2"
              maxlength="2000"
              show-word-limit
              placeholder="添加回复（将对客户可见）"
            />
            <ElButton
              type="primary"
              :loading="commentSending"
              :disabled="!commentContent.trim()"
              @click="handleComment"
            >
              发送
            </ElButton>
          </div>
        </ElCard>
      </template>
      <div v-else-if="!loading" class="text-sm text-gray-400">
        工单不存在或无权查看。
      </div>
    </div>

    <TicketEditModal ref="editModal" @saved="fetchDetail(); emits('changed')" />
  </Drawer>
</template>
