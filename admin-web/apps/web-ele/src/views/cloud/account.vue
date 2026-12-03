<script setup lang="ts">
import type { VbenFormProps } from '#/adapter/form';
import type { VxeTableGridColumns } from '#/adapter/vxe-table';

import type { CloudAccountItem } from '#/api/core/cloudAccount';

import { ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Plus } from '@vben/icons';

import { ElButton, ElMessage, ElMessageBox } from 'element-plus';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import { getCustomerPageApi } from '#/api/core/customer';
import {
  deleteCloudAccountApi,
  getCloudAccountPageApi,
} from '#/api/core/cloudAccount';

import CloudAccountFormModal from './account-form-modal.vue';
import { StatusCell } from '#/views/components';

defineOptions({ name: 'CloudAccount' });

const customers = ref<Awaited<ReturnType<typeof getCustomerPageApi>>['list']>([]);

async function fetchCustomers() {
  const res = await getCustomerPageApi({ pageIndex: 1, pageSize: 1000 });
  customers.value = res.list ?? [];
}

function customerName(customerId: number) {
  return (
    customers.value?.find((c) => c.customerId === customerId)?.companyName ??
    String(customerId)
  );
}

/** RFC3339 时间取日期部分展示 */
function formatDate(value: null | string) {
  return value ? value.slice(0, 10) : '-';
}

/** 距到期剩余天数（负数=已过期；null=未设置到期） */
function daysUntil(value: null | string): number | null {
  if (!value) return null;
  const diff = new Date(value).getTime() - Date.now();
  return Math.ceil(diff / 86_400_000);
}

/** 到期临期色阶：已过期=红、≤30天=橙、≤90天=黄、其他=灰 */
function expireTone(value: null | string): 'danger' | 'info' | 'warning' {
  const days = daysUntil(value);
  if (days === null) return 'info';
  if (days < 0) return 'danger';
  if (days <= 30) return 'warning';
  return 'info';
}

const formOptions: VbenFormProps = {
  collapsed: false,
  schema: [
    {
      component: 'ApiSelect',
      componentProps: {
        allowClear: true,
        api: async () => {
          const res = await getCustomerPageApi({ pageIndex: 1, pageSize: 1000 });
          return (res.list ?? []).map((c) => ({
            label: c.companyName,
            value: c.customerId,
          }));
        },
        placeholder: '请选择客户',
      },
      fieldName: 'customerId',
      label: '客户',
    },
  ],
  submitOnChange: false,
};

const columns: VxeTableGridColumns<CloudAccountItem> = [
  {
    field: 'customerId',
    formatter: ({ cellValue }) => customerName(cellValue),
    title: '客户',
    minWidth: 140,
  },
  { field: 'provider', title: '云厂商', width: 100 },
  {
    field: 'akTail',
    formatter: ({ cellValue }) => cellValue || '-',
    title: 'AK（末 4 位）',
    width: 120,
  },
  { field: 'purpose', title: '用途', minWidth: 160 },
  {
    field: 'expireAt',
    slots: { default: 'expire-cell' },
    title: '到期时间',
    width: 120,
  },
  {
    field: 'status',
    slots: { default: 'status-tag' },
    title: '状态',
    width: 90,
  },
  {
    field: 'operation',
    fixed: 'right',
    slots: { default: 'row-operations' },
    title: '操作',
    width: 140,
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
          const res = await getCloudAccountPageApi({
            pageIndex: page.currentPage,
            pageSize: page.pageSize,
            customerId: formValues.customerId || undefined,
          });
          return { items: res.list ?? [], total: res.count ?? 0 };
        },
      },
    },
    rowConfig: { keyField: 'id' },
    toolbarConfig: { search: true },
  },
});

const formModal = ref<InstanceType<typeof CloudAccountFormModal>>();

function openCreate() {
  formModal.value?.openCreate();
}

function openEdit(row: CloudAccountItem) {
  formModal.value?.openEdit(row);
}

async function handleDelete(row: CloudAccountItem) {
  await ElMessageBox.confirm(
    `确认删除客户「${customerName(row.customerId)}」的云账号（AK 末 4 位 ${row.akTail || '-'}）？`,
    '提示',
    { type: 'warning' },
  );
  await deleteCloudAccountApi(row.id);
  ElMessage.success('删除成功');
  await gridApi.query();
}

void fetchCustomers();
</script>

<template>
  <Page
    auto-content-height
    title="云账号管理"
    description="客户阿里云 AK/SK 加密托管 · 供资源同步与费用拉取"
  >
    <template #extra>
      <ElButton type="primary" :icon="Plus" @click="openCreate">新增云账号</ElButton>
    </template>

    <Grid>
      <template #expire-cell="{ row }">
        <StatusCell
          :text="formatDate((row as CloudAccountItem).expireAt)"
          :tone="expireTone((row as CloudAccountItem).expireAt)"
        />
      </template>
      <template #status-tag="{ row }">
        <StatusCell
          :text="(row as CloudAccountItem).status === 1 ? '启用' : '停用'"
          :tone="(row as CloudAccountItem).status === 1 ? 'success' : 'danger'"
        />
      </template>
      <template #row-operations="{ row }">
        <ElButton
          link
          type="primary"
          @click="openEdit(row as CloudAccountItem)"
        >
          编辑
        </ElButton>
        <ElButton
          link
          type="danger"
          @click="handleDelete(row as CloudAccountItem)"
        >
          删除
        </ElButton>
      </template>
    </Grid>

    <CloudAccountFormModal ref="formModal" @saved="gridApi.query()" />
  </Page>
</template>
