<script setup lang="ts">
import type { VbenFormProps } from '#/adapter/form';
import type { VxeTableGridColumns } from '#/adapter/vxe-table';

import type { AlertRuleItem } from '#/api/core/alertRule';

import { ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Plus } from '@vben/icons';

import { ElButton, ElMessage, ElSwitch } from 'element-plus';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import {
  getAlertRulePageApi,
  updateAlertRuleApi,
} from '#/api/core/alertRule';

import AlertRuleFormModal from './rule-form-modal.vue';

defineOptions({ name: 'AlertRule' });

/**
 * 事件类型四选一，与后端 models.Type* 常量一致；
 * usageThreshold 仅用量阈值类有效（其余后端恒存 0）
 */
const TYPE_OPTIONS = [
  { label: '资源到期', value: 'resource_expire' },
  { label: '用量阈值（月成本）', value: 'usage_threshold' },
  { label: 'AK 过期', value: 'ak_expire' },
  { label: '年费到期', value: 'annual_fee_expire' },
];

const USAGE_TYPE = 'usage_threshold';

function typeLabel(type: string) {
  return TYPE_OPTIONS.find((o) => o.value === type)?.label ?? type;
}

/** "[1,7,30]" → "1,7,30"（展示用） */
function daysToText(days: string) {
  try {
    const arr = JSON.parse(days) as number[];
    return Array.isArray(arr) ? arr.join(',') : days;
  } catch {
    return days;
  }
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
        options: [
          { label: '启用', value: 1 },
          { label: '停用', value: 2 },
        ],
        placeholder: '状态',
      },
      fieldName: 'status',
      label: '状态',
    },
  ],
  submitOnChange: false,
};

const columns: VxeTableGridColumns<AlertRuleItem> = [
  {
    field: 'type',
    formatter: ({ cellValue }) => typeLabel(cellValue),
    title: '事件类型',
    minWidth: 150,
  },
  {
    field: 'days',
    formatter: ({ cellValue }) => daysToText(cellValue),
    title: '提前量（天）',
    width: 120,
  },
  {
    field: 'usageThreshold',
    formatter: ({ row, cellValue }) =>
      row.type === USAGE_TYPE ? cellValue : '-',
    title: '用量阈值（元/月）',
    width: 140,
  },
  {
    field: 'webhook',
    formatter: ({ cellValue }) => cellValue || '未配置',
    title: 'Webhook',
    minWidth: 200,
  },
  {
    field: 'status',
    slots: { default: 'status-switch' },
    title: '启用',
    width: 80,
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
          const res = await getAlertRulePageApi({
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

const formModal = ref<InstanceType<typeof AlertRuleFormModal>>();

function openCreate() {
  formModal.value?.openCreate();
}

function openEdit(row: AlertRuleItem) {
  formModal.value?.openEdit(row);
}

/** 行内启停开关：直接走更新接口（携带本行其余字段）；
 * 规则为固定四类集合，不提供删除——停用某类提醒走此开关 */
async function handleStatusChange(row: AlertRuleItem, enabled: boolean) {
  const status = enabled ? 1 : 2;
  try {
    await updateAlertRuleApi({
      id: row.id,
      type: row.type,
      days: row.days,
      usageThreshold: row.usageThreshold,
      webhook: row.webhook,
      status,
    });
    ElMessage.success(status === 1 ? '已启用' : '已停用');
    await gridApi.query();
  } catch {
    // 失败回滚开关显示：重新拉列表还原
    await gridApi.query();
  }
}
</script>

<template>
  <Page
    auto-content-height
    title="提醒规则"
    description="事件分档提醒 → 企微群机器人 · 规则启停即时生效"
  >
    <template #extra>
      <ElButton type="primary" :icon="Plus" @click="openCreate">新增规则</ElButton>
    </template>

    <Grid>
      <template #status-switch="{ row }">
        <ElSwitch
          :model-value="(row as AlertRuleItem).status === 1"
          @change="(val: string | number | boolean) => handleStatusChange(row as AlertRuleItem, !!val)"
        />
      </template>
      <template #row-operations="{ row }">
        <ElButton
          link
          type="primary"
          @click="openEdit(row as AlertRuleItem)"
        >
          编辑
        </ElButton>
      </template>
    </Grid>

    <AlertRuleFormModal ref="formModal" @saved="gridApi.query()" />
  </Page>
</template>
