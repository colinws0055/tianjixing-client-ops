<script setup lang="ts">
import type { VbenFormProps } from '#/adapter/form';
import type { VxeTableGridColumns } from '#/adapter/vxe-table';

import type { TicketItem } from '#/api/core/ticket';

import { ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Plus } from '@vben/icons';

import { ElButton } from 'element-plus';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import { getCustomerPageApi } from '#/api/core/customer';
import { getTicketPageApi } from '#/api/core/ticket';

import TicketCreateModal from './create-modal.vue';
import TicketDetailDrawer from './detail-drawer.vue';
import { StatusCell } from '#/views/components';

defineOptions({ name: 'Ticket' });

const STATUS_OPTIONS = [
  { label: '待处理', value: '待处理' },
  { label: '处理中', value: '处理中' },
  { label: '已关闭', value: '已关闭' },
];

/** 工单状态徽标色阶：待处理=橙、处理中=蓝、已关闭=灰 */
const STATUS_TONE: Record<
  string,
  'danger' | 'info' | 'primary' | 'success' | 'warning'
> = {
  待处理: 'warning',
  处理中: 'primary',
  已关闭: 'info',
};

const customers = ref<Awaited<ReturnType<typeof getCustomerPageApi>>['list']>([]);

/** 字典请求：失败只降级为空选项，不阻断列表加载 */
async function fetchCustomers() {
  try {
    const res = await getCustomerPageApi({ pageIndex: 1, pageSize: 500 });
    customers.value = res.list ?? [];
  } catch {
    customers.value = [];
  }
}

function customerName(customerId: number) {
  return (
    customers.value?.find((c) => c.customerId === customerId)?.companyName ??
    String(customerId)
  );
}

const formOptions: VbenFormProps = {
  collapsed: false,
  schema: [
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
    {
      component: 'ApiSelect',
      componentProps: {
        allowClear: true,
        api: async () => {
          const res = await getCustomerPageApi({ pageIndex: 1, pageSize: 500 });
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

const columns: VxeTableGridColumns<TicketItem> = [
  { field: 'id', title: '编号', width: 80 },
  { field: 'title', title: '标题', minWidth: 200 },
  {
    field: 'customerId',
    formatter: ({ cellValue }) => customerName(cellValue),
    title: '客户',
    minWidth: 140,
  },
  {
    field: 'channel',
    formatter: ({ cellValue }) =>
      cellValue === 'internal' ? '内部代建' : '小程序',
    title: '来源',
    width: 90,
  },
  {
    field: 'status',
    slots: { default: 'status-tag' },
    title: '状态',
    width: 90,
  },
  {
    field: 'createdAt',
    formatter: ({ cellValue }) => cellValue.slice(0, 10),
    title: '创建日期',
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
          const res = await getTicketPageApi({
            pageIndex: page.currentPage,
            pageSize: page.pageSize,
            status: formValues.status || undefined,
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

const createModal = ref<InstanceType<typeof TicketCreateModal>>();
const detailDrawer = ref<InstanceType<typeof TicketDetailDrawer>>();

function openCreate() {
  createModal.value?.open();
}

function openDetail(row: TicketItem) {
  detailDrawer.value?.open(row.id);
}

void fetchCustomers();
</script>

<template>
  <Page
    auto-content-height
    title="工单管理"
    description="客户小程序端提交 + 内部代建两个入口 · 三态流转：待处理 → 处理中 → 已关闭"
  >
    <template #extra>
      <ElButton type="primary" :icon="Plus" @click="openCreate">内部代建工单</ElButton>
    </template>

    <Grid>
      <template #status-tag="{ row }">
        <StatusCell
          :text="(row as TicketItem).status"
          :tone="STATUS_TONE[(row as TicketItem).status] ?? 'info'"
        />
      </template>
      <template #row-operations="{ row }">
        <ElButton
          link
          type="primary"
          @click="openDetail(row as TicketItem)"
        >
          详情
        </ElButton>
      </template>
    </Grid>

    <TicketCreateModal ref="createModal" @saved="gridApi.query()" />
    <TicketDetailDrawer ref="detailDrawer" @changed="gridApi.query()" />
  </Page>
</template>
