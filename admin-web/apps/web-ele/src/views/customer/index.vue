<script setup lang="ts">
import type { VbenFormProps } from '#/adapter/form';
import type { VxeTableGridColumns } from '#/adapter/vxe-table';

import type { CustomerItem } from '#/api/core/customer';

import { ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Plus } from '@vben/icons';

import { ElButton, ElMessage, ElMessageBox } from 'element-plus';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import { deleteCustomerApi, getCustomerPageApi } from '#/api/core/customer';

import CustomerDetailDrawer from './detail-drawer.vue';
import CustomerFormModal from './form-modal.vue';

defineOptions({ name: 'CrmCustomer' });

// ---- 列表（useVbenVxeGrid：筛选表单 + 表格 + 分页一体） ----

const formOptions: VbenFormProps = {
  collapsed: false,
  schema: [
    {
      component: 'Input',
      componentProps: { placeholder: '公司名', allowClear: true },
      fieldName: 'companyName',
      label: '公司名',
    },
    {
      component: 'Input',
      componentProps: { placeholder: '行业', allowClear: true },
      fieldName: 'industry',
      label: '行业',
    },
  ],
  submitOnChange: false,
};

const columns: VxeTableGridColumns<CustomerItem> = [
  { field: 'companyName', title: '公司名', minWidth: 180 },
  { field: 'industry', title: '行业', minWidth: 120 },
  {
    field: 'fromLeadId',
    formatter: ({ cellValue }) => (cellValue > 0 ? '线索转化' : '手建'),
    title: '来源',
    width: 100,
  },
  { field: 'remark', title: '备注', minWidth: 160 },
  {
    field: 'customerId',
    fixed: 'right',
    slots: { default: 'row-operations' },
    title: '操作',
    width: 200,
  },
];

const [Grid, gridApi] = useVbenVxeGrid({
  formOptions,
  gridOptions: {
    columns,
    height: 'auto',
    keepSource: true,
    pagerConfig: {
      pageSize: 10,
      pageSizes: [10, 20, 50],
    },
    proxyConfig: {
      ajax: {
        query: async (
          { page }: { page: { currentPage: number; pageSize: number } },
          formValues: Record<string, any>,
        ) => {
          const res = await getCustomerPageApi({
            pageIndex: page.currentPage,
            pageSize: page.pageSize,
            ...formValues,
          });
          return { items: res.list ?? [], total: res.count ?? 0 };
        },
      },
    },
    rowConfig: { keyField: 'customerId' },
    toolbarConfig: { search: true },
  },
});

// ---- 新增 / 编辑弹窗 ----

const formModal = ref<InstanceType<typeof CustomerFormModal>>();

function openCreate() {
  formModal.value?.openCreate();
}

function openEdit(row: CustomerItem) {
  formModal.value?.openEdit(row);
}

async function handleDelete(row: CustomerItem) {
  await ElMessageBox.confirm(`确认删除客户「${row.companyName}」？`, '提示', {
    type: 'warning',
  });
  await deleteCustomerApi(row.customerId);
  ElMessage.success('删除成功');
  await gridApi.query();
}

// ---- 详情抽屉 ----

const detailDrawer = ref<InstanceType<typeof CustomerDetailDrawer>>();

function openDetail(row: CustomerItem) {
  detailDrawer.value?.open(row.customerId, row.companyName);
}
</script>

<template>
  <Page
    auto-content-height
    title="客户档案"
    description="客户主体档案与联系人绑定维护 · 手机号与线索库联动查重"
  >
    <template #extra>
      <ElButton type="primary" :icon="Plus" @click="openCreate">新建客户</ElButton>
    </template>

    <Grid>
      <template #row-operations="{ row }">
        <ElButton
          link
          type="primary"
          @click="openDetail(row as CustomerItem)"
        >
          详情
        </ElButton>
        <ElButton
          link
          type="primary"
          @click="openEdit(row as CustomerItem)"
        >
          编辑
        </ElButton>
        <ElButton
          link
          type="danger"
          @click="handleDelete(row as CustomerItem)"
        >
          删除
        </ElButton>
      </template>
    </Grid>

    <CustomerFormModal ref="formModal" @saved="gridApi.query()" />
    <CustomerDetailDrawer ref="detailDrawer" @changed="gridApi.query()" />
  </Page>
</template>
