<script setup lang="ts">
import type { VbenFormProps } from '#/adapter/form';
import type { VxeTableGridColumns } from '#/adapter/vxe-table';

import type { ContractItem } from '#/api/core/contract';
import type { CustomerItem } from '#/api/core/customer';

import { onMounted, ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Plus } from '@vben/icons';

import { ElButton, ElMessage, ElMessageBox } from 'element-plus';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import { getCustomerPageApi } from '#/api/core/customer';
import { deleteContractApi, getContractPageApi } from '#/api/core/contract';

import ContractFormModal from './form-modal.vue';

defineOptions({ name: 'CrmContract' });

const customers = ref<CustomerItem[]>([]);

async function fetchCustomers() {
  const res = await getCustomerPageApi({ pageIndex: 1, pageSize: 1000 });
  customers.value = res.list ?? [];
}

function customerName(customerId: number) {
  return (
    customers.value.find((c) => c.customerId === customerId)?.companyName ??
    String(customerId)
  );
}

/** RFC3339 时间取日期部分展示 */
function formatDate(value: null | string) {
  return value ? value.slice(0, 10) : '-';
}

/** 金额两位小数展示 */
function formatMoney(value: number) {
  return value.toFixed(2);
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

const columns: VxeTableGridColumns<ContractItem> = [
  { field: 'contractName', title: '合同名称', minWidth: 180 },
  {
    field: 'customerId',
    formatter: ({ cellValue }) => customerName(cellValue),
    title: '客户',
    minWidth: 140,
  },
  {
    align: 'right',
    field: 'amount',
    formatter: ({ cellValue }) => formatMoney(cellValue),
    title: '合同金额（元）',
    width: 130,
  },
  {
    field: 'signDate',
    formatter: ({ cellValue }) => formatDate(cellValue),
    title: '签订日',
    width: 120,
  },
  {
    field: 'serviceStart',
    formatter: ({ cellValue }) => formatDate(cellValue),
    title: '服务起',
    width: 120,
  },
  {
    field: 'serviceEnd',
    formatter: ({ cellValue }) => formatDate(cellValue),
    title: '服务止',
    width: 120,
  },
  {
    align: 'right',
    field: 'annualFee',
    formatter: ({ cellValue }) => formatMoney(cellValue),
    title: '年服务费（元）',
    width: 130,
  },
  {
    field: 'annualFeeDue',
    formatter: ({ cellValue }) => formatDate(cellValue),
    title: '年费到期日',
    width: 120,
  },
  {
    field: 'contractId',
    fixed: 'right',
    slots: { default: 'row-operations' },
    title: '操作',
    width: 160,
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
          const res = await getContractPageApi({
            pageIndex: page.currentPage,
            pageSize: page.pageSize,
            customerId: formValues.customerId || undefined,
          });
          return { items: res.list ?? [], total: res.count ?? 0 };
        },
      },
    },
    rowConfig: { keyField: 'contractId' },
    toolbarConfig: { search: true },
  },
});

const formModal = ref<InstanceType<typeof ContractFormModal>>();

function openCreate() {
  formModal.value?.openCreate();
}

function openEdit(row: ContractItem) {
  formModal.value?.openEdit(row);
}

async function handleDelete(row: ContractItem) {
  await ElMessageBox.confirm(`确认删除合同「${row.contractName}」？`, '提示', {
    type: 'warning',
  });
  await deleteContractApi(row.contractId);
  ElMessage.success('删除成功');
  await gridApi.query();
}

onMounted(fetchCustomers);
</script>

<template>
  <Page
    auto-content-height
    title="合同登记"
    description="合同金额、服务期与年费登记 · 年费到期日供提醒引擎扫描"
  >
    <template #extra>
      <ElButton type="primary" :icon="Plus" @click="openCreate">新增合同</ElButton>
    </template>

    <Grid>
      <template #row-operations="{ row }">
        <ElButton
          link
          type="primary"
          @click="openEdit(row as ContractItem)"
        >
          编辑
        </ElButton>
        <ElButton
          link
          type="danger"
          @click="handleDelete(row as ContractItem)"
        >
          删除
        </ElButton>
      </template>
    </Grid>

    <ContractFormModal ref="formModal" @saved="gridApi.query()" />
  </Page>
</template>
