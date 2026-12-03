<script setup lang="ts">
import type { VbenFormProps } from '#/adapter/form';
import type { VxeTableGridColumns } from '#/adapter/vxe-table';

import type { AlertRecordItem } from '#/api/core/alertRecord';

import { Page } from '@vben/common-ui';

import { ElButton, ElMessage, ElMessageBox } from 'element-plus';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import { claimAlertRecordApi, getAlertRecordPageApi } from '#/api/core/alertRecord';

import { StatusCell } from '#/views/components';

defineOptions({ name: 'AlertRecord' });

/** 事件类型四选一，与提醒规则页一致 */
const TYPE_OPTIONS = [
  { label: '资源到期', value: 'resource_expire' },
  { label: '用量阈值（月成本）', value: 'usage_threshold' },
  { label: 'AK 过期', value: 'ak_expire' },
  { label: '年费到期', value: 'annual_fee_expire' },
];

/** 状态映射：pending 待发送（或发送失败重试中） */
const STATUS_OPTIONS = [
  { label: '待发送', value: 'pending' },
  { label: '已发送', value: 'sent' },
  { label: '已认领', value: 'claimed' },
  { label: '已静默', value: 'muted' },
];

/** 提醒状态徽标色阶：待发送=橙、已发送=蓝、已认领=绿、已静默=灰 */
const STATUS_TONE: Record<
  string,
  'danger' | 'info' | 'primary' | 'success' | 'warning'
> = {
  pending: 'warning',
  sent: 'primary',
  claimed: 'success',
  muted: 'info',
};

function typeLabel(type: string) {
  return TYPE_OPTIONS.find((o) => o.value === type)?.label ?? type;
}

function statusLabel(status: string) {
  return STATUS_OPTIONS.find((o) => o.value === status)?.label ?? status;
}

/** RFC3339 时间取日期部分展示 */
function formatDate(value: null | string) {
  return value ? value.slice(0, 10) : '-';
}

/** 仅 pending/sent 可认领（后端守卫同口径） */
function claimable(row: AlertRecordItem) {
  return row.status === 'pending' || row.status === 'sent';
}

const formOptions: VbenFormProps = {
  collapsed: false,
  schema: [
    {
      component: 'Select',
      componentProps: {
        allowClear: true,
        options: TYPE_OPTIONS,
        placeholder: '事件类型',
      },
      fieldName: 'type',
      label: '事件类型',
    },
    {
      component: 'Select',
      componentProps: {
        allowClear: true,
        options: STATUS_OPTIONS,
        placeholder: '状态',
      },
      fieldName: 'status',
      label: '状态',
    },
  ],
  submitOnChange: false,
};

const columns: VxeTableGridColumns<AlertRecordItem> = [
  {
    field: 'type',
    formatter: ({ cellValue }) => typeLabel(cellValue),
    title: '事件类型',
    minWidth: 140,
  },
  { field: 'objectName', title: '对象', minWidth: 160 },
  { field: 'days', title: '命中档位（天）', width: 110 },
  {
    field: 'status',
    slots: { default: 'status-tag' },
    title: '状态',
    width: 90,
  },
  {
    field: 'claimedAt',
    formatter: ({ cellValue }) => formatDate(cellValue),
    title: '认领时间',
    width: 120,
  },
  {
    field: 'createdAt',
    formatter: ({ cellValue }) => formatDate(cellValue),
    title: '触发时间',
    width: 120,
  },
  {
    field: 'operation',
    fixed: 'right',
    slots: { default: 'row-operations' },
    title: '操作',
    width: 100,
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
          const res = await getAlertRecordPageApi({
            pageIndex: page.currentPage,
            pageSize: page.pageSize,
            type: formValues.type || undefined,
            status: formValues.status || undefined,
          });
          return { items: res.list ?? [], total: res.count ?? 0 };
        },
      },
    },
    rowConfig: { keyField: 'id' },
    toolbarConfig: { search: true },
  },
});

async function handleClaim(row: AlertRecordItem) {
  try {
    await ElMessageBox.confirm(
      `确认认领「${typeLabel(row.type)}：${row.objectName}」？认领后同类提醒保持静默。`,
      '提示',
      { type: 'warning' },
    );
  } catch {
    return; // 用户取消
  }
  await claimAlertRecordApi(row.id);
  ElMessage.success('认领成功');
  await gridApi.query();
}
</script>

<template>
  <Page
    auto-content-height
    title="提醒记录"
    description="提醒引擎命中的事件记录 · 认领后同类事件保持静默"
  >
    <Grid>
      <template #status-tag="{ row }">
        <StatusCell
          :text="statusLabel((row as AlertRecordItem).status)"
          :tone="STATUS_TONE[(row as AlertRecordItem).status] ?? 'info'"
        />
      </template>
      <template #row-operations="{ row }">
        <ElButton
          v-if="claimable(row as AlertRecordItem)"
          link
          type="primary"
          @click="handleClaim(row as AlertRecordItem)"
        >
          认领
        </ElButton>
        <span v-else class="text-xs text-gray-400">—</span>
      </template>
    </Grid>
  </Page>
</template>
