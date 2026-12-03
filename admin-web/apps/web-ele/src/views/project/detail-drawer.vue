<script setup lang="ts">
import type { CollectLinkItem } from '#/api/core/collectLink';
import type { ChecklistRow, ProjectDetail } from '#/api/core/project';
import type { RepoInfoItem } from '#/api/core/repoInfo';

import { computed, ref } from 'vue';

import { useVbenDrawer } from '@vben/common-ui';

import {
  ElAlert,
  ElButton,
  ElCard,
  ElInputNumber,
  ElMessage,
  ElMessageBox,
  ElTabPane,
  ElTabs,
  ElTable,
  ElTag,
} from 'element-plus';

import {
  confirmChecklistItemApi,
  deleteChecklistItemApi,
} from '#/api/core/checklist';
import {
  createCollectLinkApi,
  getCollectLinkPageApi,
  revokeCollectLinkApi,
} from '#/api/core/collectLink';
import {
  changeProjectStatusApi,
  getProjectApi,
} from '#/api/core/project';
import {
  deleteRepoInfoApi,
  getRepoInfoPageApi,
} from '#/api/core/repoInfo';

import ItemFormModal from './item-form-modal.vue';
import RepoFormModal from './repo-form-modal.vue';
import UploadModal from './upload-modal.vue';

/**
 * 项目详情抽屉：状态流转 + 缺失校验 + tabs 分区
 * （交付清单 / 收集链接 / 仓库），业务逻辑与原实现一致。
 */
const emits = defineEmits<{ changed: [] }>();

/** 状态流转：只允许相邻前进，与后端 CanTransit 保持一致 */
const NEXT_STATUS: Record<string, string> = {
  进行中: '待交付',
  待交付: '已交付',
  已交付: '维护期',
};

const FORM_OPTIONS = [
  { label: 'Web', value: 'web' },
  { label: '小程序', value: 'miniapp' },
  { label: '云服务', value: 'cloud' },
];

const detail = ref<ProjectDetail | null>(null);
const loading = ref(false);

const repos = ref<RepoInfoItem[]>([]);
const links = ref<CollectLinkItem[]>([]);

const linkDays = ref(14);
const linkCreating = ref(false);

const itemModal = ref<InstanceType<typeof ItemFormModal>>();
const repoModal = ref<InstanceType<typeof RepoFormModal>>();
const uploadModal = ref<InstanceType<typeof UploadModal>>();

/** 置「待交付」被 422 拒绝时透出的缺失项（后端 msg 原样 + 解析出的项名列表） */
const missingMsg = ref('');
const missingItems = ref<string[]>([]);

const nextStatus = computed(() =>
  detail.value ? (NEXT_STATUS[detail.value.status] ?? null) : null,
);

/** 清单进度概览（对齐原型项目详情的统计展示） */
const checklistTotal = computed(() => detail.value?.checklist?.length ?? 0);
const checklistCollected = computed(
  () => detail.value?.checklist?.filter((i) => i.status !== '未收集').length ?? 0,
);
const checklistConfirmed = computed(
  () => detail.value?.checklist?.filter((i) => i.status === '已确认').length ?? 0,
);
const checklistMissing = computed(
  () => checklistTotal.value - checklistConfirmed.value,
);

function formLabels(forms: string) {
  return forms
    .split(',')
    .map((f) => FORM_OPTIONS.find((o) => o.value === f)?.label ?? f)
    .join('、');
}

/** 清单状态徽标：未收集=灰、已收集=蓝、已确认=绿 */
function statusTagType(status: string) {
  if (status === '已确认') return 'success';
  if (status === '已收集') return 'primary';
  return 'info';
}

function formatDate(value: null | string) {
  return value ? value.slice(0, 10) : '-';
}

/** 收集页地址：{前端可访问源}/collect/{code}（收集页由后端 embed 静态页服务） */
function collectUrl(code: string) {
  return `${window.location.origin}/collect/${code}`;
}

function linkExpired(row: CollectLinkItem) {
  return new Date(row.expireAt).getTime() < Date.now();
}

async function loadDetail(projectId: number) {
  loading.value = true;
  try {
    detail.value = await getProjectApi(projectId);
    await Promise.all([fetchRepos(projectId), fetchLinks(projectId)]);
  } finally {
    loading.value = false;
  }
}

async function fetchRepos(projectId: number) {
  const res = await getRepoInfoPageApi(projectId);
  repos.value = res.list ?? [];
}

async function fetchLinks(projectId: number) {
  const res = await getCollectLinkPageApi(projectId);
  links.value = res.list ?? [];
}

async function handleStatusChange(to: string) {
  if (!detail.value) return;
  await ElMessageBox.confirm(
    `确认将项目状态由「${detail.value.status}」流转为「${to}」？`,
    '提示',
    { type: 'warning' },
  );
  try {
    await changeProjectStatusApi(detail.value.projectId, to);
    ElMessage.success('状态已更新');
    missingMsg.value = '';
    missingItems.value = [];
    emits('changed');
    await loadDetail(detail.value.projectId);
  } catch (error) {
    // 错误提示由请求层统一弹出；这里把 422 透出的缺失项列表解析出来常驻展示
    const msg =
      (error as { response?: { data?: { msg?: string } } })?.response?.data
        ?.msg ?? '';
    if (msg.includes('未确认')) {
      missingMsg.value = msg;
      const idx = msg.lastIndexOf('未确认：');
      missingItems.value =
        idx >= 0
          ? msg
              .slice(idx + '未确认：'.length)
              .split('、')
              .filter(Boolean)
          : [];
    }
  }
}

// ---- 交付清单 ----

function openItemCreate() {
  if (detail.value) itemModal.value?.open(detail.value.projectId);
}

function openUpload(row: ChecklistRow) {
  uploadModal.value?.open(row);
}

async function handleConfirm(row: ChecklistRow) {
  await ElMessageBox.confirm(
    `确认将清单项「${row.itemName}」置为「已确认」？`,
    '提示',
  );
  await confirmChecklistItemApi(row.id);
  ElMessage.success('清单项已确认');
  if (detail.value) await loadDetail(detail.value.projectId);
}

async function handleItemDelete(row: ChecklistRow) {
  await ElMessageBox.confirm(
    `确认删除清单项「${row.itemName}」？已归档的资料将一并清理。`,
    '提示',
    { type: 'warning' },
  );
  await deleteChecklistItemApi(row.id);
  ElMessage.success('删除成功');
  if (detail.value) await loadDetail(detail.value.projectId);
}

// ---- 收集链接 ----

async function handleCreateLink() {
  if (!detail.value) return;
  linkCreating.value = true;
  try {
    await createCollectLinkApi(detail.value.projectId, linkDays.value);
    ElMessage.success('收集链接已创建');
    await fetchLinks(detail.value.projectId);
  } catch {
    // 错误提示由请求层统一弹出
  } finally {
    linkCreating.value = false;
  }
}

async function handleRevokeLink(row: CollectLinkItem) {
  await ElMessageBox.confirm(
    `确认撤销收集链接「${row.code}」？撤销后客户凭码立即失效。`,
    '提示',
    { type: 'warning' },
  );
  await revokeCollectLinkApi(row.id);
  ElMessage.success('已撤销');
  if (detail.value) await fetchLinks(detail.value.projectId);
}

async function copyCollectLink(row: CollectLinkItem) {
  try {
    await navigator.clipboard.writeText(collectUrl(row.code));
    ElMessage.success('已复制');
  } catch {
    ElMessage.error('复制失败');
  }
}

// ---- 仓库 ----

function openRepoCreate() {
  if (detail.value) repoModal.value?.openCreate(detail.value.projectId);
}

function openRepoEdit(row: RepoInfoItem) {
  repoModal.value?.openEdit(row);
}

async function handleRepoDelete(row: RepoInfoItem) {
  await ElMessageBox.confirm(`确认删除仓库「${row.repoUrl}」？`, '提示', {
    type: 'warning',
  });
  await deleteRepoInfoApi(row.repoId);
  ElMessage.success('删除成功');
  if (detail.value) await fetchRepos(detail.value.projectId);
}

async function copyRepoUrl(url: string) {
  try {
    await navigator.clipboard.writeText(url);
    ElMessage.success('已复制');
  } catch {
    ElMessage.error('复制失败');
  }
}

// 子模块完成后的统一刷新
async function handleSubChanged() {
  if (detail.value) await loadDetail(detail.value.projectId);
  emits('changed');
}

const [Drawer, drawerApi] = useVbenDrawer({
  class: 'w-[680px] max-w-[92vw]',
  footer: false,
});

function open(projectId: number, projectName: string) {
  missingMsg.value = '';
  missingItems.value = [];
  links.value = [];
  drawerApi.setState({ title: projectName || '项目详情' }).open();
  void loadDetail(projectId);
}

defineExpose({ open });
</script>

<template>
  <Drawer>
    <div v-if="detail" v-loading="loading" class="flex flex-col gap-4 px-1">
      <div class="flex flex-wrap items-center gap-2">
        <span class="text-sm text-gray-500">当前状态：</span>
        <ElTag>{{ detail.status }}</ElTag>
        <ElButton
          v-if="nextStatus"
          type="primary"
          size="small"
          @click="handleStatusChange(nextStatus)"
        >
          流转为「{{ nextStatus }}」
        </ElButton>
        <span v-else class="text-sm text-gray-400">已是终态，无可用流转</span>
      </div>

      <ElAlert
        v-if="missingMsg"
        :title="missingMsg"
        type="error"
        closable
        @close="missingMsg = ''; missingItems = []"
      >
        <div v-if="missingItems.length > 0" class="flex flex-wrap gap-1">
          <ElTag v-for="name in missingItems" :key="name" size="small" type="danger">
            {{ name }}
          </ElTag>
        </div>
      </ElAlert>

      <ElTabs>
        <ElTabPane>
          <template #label>
            交付清单
            <ElTag v-if="checklistMissing > 0" size="small" type="danger" class="ml-1">
              {{ checklistMissing }}
            </ElTag>
          </template>
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2 pt-2">
            <span class="text-sm text-gray-500">
              已收集 {{ checklistCollected }}/{{ checklistTotal }} ·
              已确认 {{ checklistConfirmed }}/{{ checklistTotal }}
            </span>
            <ElButton type="primary" size="small" @click="openItemCreate">补一项</ElButton>
          </div>
          <ElTable :data="detail.checklist" border size="small">
            <ElTableColumn prop="itemName" label="项名" />
            <ElTableColumn label="来源形态" width="100">
              <template #default="{ row }">{{ formLabels(row.form) }}</template>
            </ElTableColumn>
            <ElTableColumn label="状态" width="90">
              <template #default="{ row }">
                <ElTag :type="statusTagType(row.status)" size="small">
                  {{ row.status }}
                </ElTag>
              </template>
            </ElTableColumn>
            <ElTableColumn label="操作" width="200">
              <template #default="{ row }">
                <ElButton link type="primary" @click="openUpload(row)">代录</ElButton>
                <ElButton
                  link
                  type="success"
                  :disabled="row.status !== '已收集'"
                  @click="handleConfirm(row)"
                >
                  确认
                </ElButton>
                <ElButton link type="danger" @click="handleItemDelete(row)">删除</ElButton>
              </template>
            </ElTableColumn>
            <template #empty>
              <div class="py-4 text-sm text-gray-400">暂无清单项，点击「补一项」添加</div>
            </template>
          </ElTable>
        </ElTabPane>

        <ElTabPane label="收集链接">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2 pt-2">
            <span class="text-sm text-gray-500">外发凭码收集，客户无需登录</span>
            <div class="flex items-center gap-2">
              <span class="text-xs text-gray-500">有效期（天）</span>
              <ElInputNumber v-model="linkDays" :min="1" :max="90" size="small" class="w-28" />
              <ElButton
                type="primary"
                size="small"
                :loading="linkCreating"
                @click="handleCreateLink"
              >
                创建链接
              </ElButton>
            </div>
          </div>
          <div v-if="links.length === 0" class="text-sm text-gray-400">暂无收集链接</div>
          <ElCard v-for="l in links" :key="l.id" class="mb-3" shadow="never">
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0 flex-1">
                <div class="break-all font-mono text-sm">{{ collectUrl(l.code) }}</div>
                <div class="mt-1 flex flex-wrap items-center gap-2 text-xs text-gray-500">
                  <span>凭码：<span class="font-mono">{{ l.code }}</span></span>
                  <span>失效时间：{{ formatDate(l.expireAt) }}</span>
                  <ElTag v-if="l.status === 2" size="small" type="danger">已撤销</ElTag>
                  <ElTag v-else-if="linkExpired(l)" size="small" type="warning">已过期</ElTag>
                  <ElTag v-else size="small" type="success">启用中</ElTag>
                </div>
              </div>
              <div class="flex shrink-0 gap-1">
                <ElButton link type="primary" @click="copyCollectLink(l)">复制链接</ElButton>
                <ElButton
                  v-if="l.status === 1"
                  link
                  type="danger"
                  @click="handleRevokeLink(l)"
                >
                  撤销
                </ElButton>
              </div>
            </div>
          </ElCard>
        </ElTabPane>

        <ElTabPane label="仓库">
          <div class="mb-3 flex items-center justify-between pt-2">
            <span class="text-sm text-gray-500">代码仓库归档</span>
            <ElButton type="primary" size="small" @click="openRepoCreate">新增仓库</ElButton>
          </div>
          <div v-if="repos.length === 0" class="text-sm text-gray-400">暂无仓库</div>
          <ElCard v-for="r in repos" :key="r.repoId" class="mb-3" shadow="never">
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0 flex-1">
                <div class="break-all font-mono text-sm">{{ r.repoUrl }}</div>
                <div class="mt-1 flex flex-wrap items-center gap-x-3 text-xs text-gray-500">
                  <span>分支：{{ r.branch || '-' }}</span>
                  <span v-if="r.remark">备注：{{ r.remark }}</span>
                </div>
              </div>
              <div class="flex shrink-0 gap-1">
                <ElButton link type="primary" @click="copyRepoUrl(r.repoUrl)">复制</ElButton>
                <ElButton link type="primary" @click="openRepoEdit(r)">编辑</ElButton>
                <ElButton link type="danger" @click="handleRepoDelete(r)">删除</ElButton>
              </div>
            </div>
          </ElCard>
        </ElTabPane>
      </ElTabs>
    </div>

    <ItemFormModal ref="itemModal" @saved="handleSubChanged" />
    <RepoFormModal ref="repoModal" @saved="handleSubChanged" />
    <UploadModal ref="uploadModal" @uploaded="handleSubChanged" />
  </Drawer>
</template>
