<script setup lang="ts">
import type { VbenFormProps } from '#/adapter/form';
import type { VxeTableGridColumns } from '#/adapter/vxe-table';

import type { LeadItem, LeadStatItem } from '#/api/core/lead';
import type { LeadDuplicate } from '#/api/core/lead';

import { computed, onMounted, ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Bell, Download, Plus } from '@vben/icons';

import { ElButton, ElMessage, ElMessageBox } from 'element-plus';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import { convertLeadApi } from '#/api/core/customer';
import { deleteLeadApi, getLeadPageApi, getLeadStatsApi } from '#/api/core/lead';

import FollowUpModal from './followup-modal.vue';
import ImportModal from './import-modal.vue';
import LeadFormModal from './form-modal.vue';
import MergeModal from './merge-modal.vue';
import StatsModal from './stats-modal.vue';
import { StatusCell } from '#/views/components';

defineOptions({ name: 'CrmLead' });

const formOptions: VbenFormProps = {
  collapsed: false,
  schema: [
    {
      component: 'Input',
      componentProps: { allowClear: true, placeholder: '公司名' },
      fieldName: 'companyName',
      label: '公司名',
    },
    {
      component: 'Input',
      componentProps: { allowClear: true, placeholder: '来源渠道' },
      fieldName: 'source',
      label: '来源渠道',
    },
    {
      component: 'Select',
      componentProps: {
        allowClear: true,
        options: [
          { label: '高', value: '高' },
          { label: '中', value: '中' },
          { label: '低', value: '低' },
        ],
        placeholder: '意向等级',
      },
      fieldName: 'intention',
      label: '意向',
    },
    {
      component: 'Select',
      componentProps: {
        allowClear: true,
        options: [
          { label: '新线索', value: '新线索' },
          { label: '跟进中', value: '跟进中' },
          { label: '已转化', value: '已转化' },
          { label: '已丢失', value: '已丢失' },
        ],
        placeholder: '状态',
      },
      fieldName: 'status',
      label: '状态',
    },
  ],
  submitOnChange: false,
};

/** 线索状态徽标色阶 */
const STATUS_TONE: Record<string, 'danger' | 'info' | 'primary' | 'success' | 'warning'> = {
  新线索: 'primary',
  跟进中: 'warning',
  已转化: 'success',
  已丢失: 'info',
};

/** 意向等级色阶 */
const INTENTION_TONE: Record<
  string,
  'danger' | 'info' | 'primary' | 'success' | 'warning'
> = {
  高: 'danger',
  中: 'warning',
  低: 'info',
};

const columns: VxeTableGridColumns<LeadItem> = [
  { field: 'companyName', title: '公司名', minWidth: 180 },
  { field: 'contact', title: '联系人', width: 100 },
  { field: 'phone', title: '手机号', width: 130 },
  { field: 'source', title: '来源渠道', minWidth: 110 },
  {
    field: 'intention',
    slots: { default: 'intention-tag' },
    title: '意向',
    width: 80,
  },
  {
    field: 'status',
    slots: { default: 'status-tag' },
    title: '状态',
    width: 100,
  },
  {
    field: 'leadId',
    fixed: 'right',
    slots: { default: 'row-operations' },
    title: '操作',
    width: 300,
  },
];

const [Grid, gridApi] = useVbenVxeGrid({
  formOptions,
  gridOptions: {
    columns,
    height: 'auto',
    pagerConfig: { pageSize: 10, pageSizes: [10, 20, 50] },
    proxyConfig: {
      ajax: {
        query: async (
          { page }: { page: { currentPage: number; pageSize: number } },
          formValues: Record<string, any>,
        ) => {
          const res = await getLeadPageApi({
            pageIndex: page.currentPage,
            pageSize: page.pageSize,
            ...formValues,
          });
          return { items: res.list ?? [], total: res.count ?? 0 };
        },
      },
    },
    rowConfig: { keyField: 'leadId' },
    toolbarConfig: { search: true },
  },
});

// ---- 弹窗组 ----

const formModal = ref<InstanceType<typeof LeadFormModal>>();
const followUpModal = ref<InstanceType<typeof FollowUpModal>>();
const importModal = ref<InstanceType<typeof ImportModal>>();
const mergeModal = ref<InstanceType<typeof MergeModal>>();
const statsModal = ref<InstanceType<typeof StatsModal>>();

function openCreate() {
  formModal.value?.openCreate();
}

function openEdit(row: LeadItem) {
  formModal.value?.openEdit(row);
}

function openFollowUp(row: LeadItem) {
  followUpModal.value?.open(row);
}

function openImport() {
  importModal.value?.open();
}

function openStats() {
  statsModal.value?.open();
}

/**
 * 命中既有线索时列出候选，用户确认后合并：较早（leadId 较小）的线索默认为主线索，
 * 新线索作为被并入的 dup
 */
function promptMerge(newLeadId: number, duplicates: LeadDuplicate[]) {
  if (duplicates.length === 0) return;
  mergeModal.value?.open(newLeadId, duplicates);
}

/** 新建保存后可能触发查重合并（保持原有交互链路） */
function handleLeadSaved(payload?: {
  duplicates: LeadDuplicate[];
  leadId: number;
}) {
  gridApi.query();
  if (payload && payload.duplicates.length > 0) {
    promptMerge(payload.leadId, payload.duplicates);
  }
}

async function handleDelete(row: LeadItem) {
  await ElMessageBox.confirm(`确认删除线索「${row.companyName}」？`, '提示', {
    type: 'warning',
  });
  await deleteLeadApi(row.leadId);
  ElMessage.success('删除成功');
  await gridApi.query();
}

async function handleConvert(row: LeadItem) {
  await ElMessageBox.confirm(
    `确认将线索「${row.companyName}」转化为客户？`,
    '提示',
    { type: 'warning' },
  );
  try {
    const customerId = await convertLeadApi(row.leadId);
    ElMessage.success(`转化成功，客户 ID：${customerId}`);
    await gridApi.query();
  } catch {
    // 错误提示由请求层统一弹出
  }
}

// ---- 页首统计（PRD F2）：数值在 Page description 区轻量展示 ----

const statsLoading = ref(false);
const statsRows = ref<LeadStatItem[]>([]);

const statsTotal = computed(() =>
  statsRows.value.reduce((sum, r) => sum + r.total, 0),
);
const statsConverted = computed(() =>
  statsRows.value.reduce((sum, r) => sum + r.converted, 0),
);

/** 页头统计一句话（替代原统计卡行，避免与 grid 表单区争抢纵向空间） */
const statsSummary = computed(
  () => `总线索 ${statsTotal.value} 条 · 已转化 ${statsConverted.value} 条 · 完整明细见「统计」`,
);

async function fetchStats() {
  statsLoading.value = true;
  try {
    statsRows.value = await getLeadStatsApi({});
  } finally {
    statsLoading.value = false;
  }
}

onMounted(() => {
  // 统计常驻页头（PRD F2），失败静默降级，不阻断列表
  void fetchStats().catch(() => {});
});
</script>

<template>
  <Page
    auto-content-height
    :description="`手动录入 + Excel 批量导入，自动查重命中可合并 · ${statsSummary}`"
    title="线索管理"
  >
    <template #extra>
      <ElButton :icon="Download" @click="openImport">Excel 导入</ElButton>
      <ElButton :icon="Bell" @click="openStats">统计</ElButton>
      <ElButton type="primary" :icon="Plus" @click="openCreate">录入线索</ElButton>
    </template>

    <Grid>
      <template #intention-tag="{ row }">
        <template v-if="(row as LeadItem).intention">
          <StatusCell
            :text="(row as LeadItem).intention"
            :tone="INTENTION_TONE[(row as LeadItem).intention] ?? 'info'"
          />
        </template>
        <span v-else class="text-gray-400">-</span>
      </template>
      <template #status-tag="{ row }">
        <StatusCell
          :text="(row as LeadItem).status"
          :tone="STATUS_TONE[(row as LeadItem).status] ?? 'info'"
        />
      </template>
      <template #row-operations="{ row }">
        <ElButton link type="primary" @click="openFollowUp(row as LeadItem)">跟进</ElButton>
        <ElButton link type="primary" @click="openEdit(row as LeadItem)">编辑</ElButton>
        <ElButton
          v-if="(row as LeadItem).status !== '已转化'"
          link
          type="success"
          @click="handleConvert(row as LeadItem)"
        >
          转化
        </ElButton>
        <ElButton link type="danger" @click="handleDelete(row as LeadItem)">删除</ElButton>
      </template>
    </Grid>

    <LeadFormModal ref="formModal" @saved="handleLeadSaved" />
    <FollowUpModal ref="followUpModal" @saved="gridApi.query()" />
    <ImportModal ref="importModal" @imported="gridApi.query()" />
    <MergeModal ref="mergeModal" @merged="gridApi.query()" />
    <StatsModal ref="statsModal" />
  </Page>
</template>
