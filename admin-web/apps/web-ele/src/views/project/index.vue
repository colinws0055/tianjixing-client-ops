<script setup lang="ts">
import type { VbenFormProps } from '#/adapter/form';
import type { VxeTableGridColumns } from '#/adapter/vxe-table';

import type { ProjectItem } from '#/api/core/project';

import { onMounted, ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Plus } from '@vben/icons';

import { ElButton, ElMessage, ElMessageBox } from 'element-plus';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import { getCustomerPageApi } from '#/api/core/customer';
import { deleteProjectApi, getProjectPageApi } from '#/api/core/project';

import ProjectDetailDrawer from './detail-drawer.vue';
import ProjectFormModal from './form-modal.vue';
import { StatusCell } from '#/views/components';

defineOptions({ name: 'CrmProject' });

const STATUS_OPTIONS = ['进行中', '待交付', '已交付', '维护期'];

const FORM_OPTIONS = [
  { label: 'Web', value: 'web' },
  { label: '小程序', value: 'miniapp' },
  { label: '云服务', value: 'cloud' },
];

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

function formLabels(forms: string) {
  return forms
    .split(',')
    .map((f) => FORM_OPTIONS.find((o) => o.value === f)?.label ?? f)
    .join('、');
}

/** 项目状态徽标色阶：进行中=蓝、待交付=橙、已交付=绿、维护期=灰 */
const PROJECT_STATUS_TONE: Record<
  string,
  'danger' | 'info' | 'primary' | 'success' | 'warning'
> = {
  进行中: 'primary',
  待交付: 'warning',
  已交付: 'success',
  维护期: 'info',
};

const formOptions: VbenFormProps = {
  collapsed: false,
  schema: [
    {
      component: 'Input',
      componentProps: { allowClear: true, placeholder: '项目名称' },
      fieldName: 'projectName',
      label: '项目名称',
    },
    {
      component: 'Select',
      componentProps: {
        allowClear: true,
        options: STATUS_OPTIONS.map((s) => ({ label: s, value: s })),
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
          const res = await getCustomerPageApi({ pageIndex: 1, pageSize: 1000 });
          return (res.list ?? []).map((c) => ({
            label: c.companyName,
            value: c.customerId,
          }));
        },
        filterable: true,
        placeholder: '请选择客户',
      },
      fieldName: 'customerId',
      label: '客户',
    },
  ],
  submitOnChange: false,
};

const columns: VxeTableGridColumns<ProjectItem> = [
  { field: 'projectName', title: '项目名称', minWidth: 180 },
  {
    field: 'customerId',
    formatter: ({ cellValue }) => customerName(cellValue),
    title: '客户',
    minWidth: 140,
  },
  {
    field: 'forms',
    formatter: ({ cellValue }) => formLabels(cellValue),
    title: '最终形态',
    minWidth: 120,
  },
  {
    field: 'status',
    slots: { default: 'status-tag' },
    title: '状态',
    width: 100,
  },
  {
    field: 'projectId',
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
    pagerConfig: { pageSize: 10, pageSizes: [10, 20, 50] },
    proxyConfig: {
      ajax: {
        query: async (
          { page }: { page: { currentPage: number; pageSize: number } },
          formValues: Record<string, any>,
        ) => {
          const res = await getProjectPageApi({
            pageIndex: page.currentPage,
            pageSize: page.pageSize,
            projectName: formValues.projectName || undefined,
            status: formValues.status || undefined,
            customerId: formValues.customerId || undefined,
          });
          return { items: res.list ?? [], total: res.count ?? 0 };
        },
      },
    },
    rowConfig: { keyField: 'projectId' },
    toolbarConfig: { search: true },
  },
});

const formModal = ref<InstanceType<typeof ProjectFormModal>>();
const detailDrawer = ref<InstanceType<typeof ProjectDetailDrawer>>();

function openCreate() {
  formModal.value?.openCreate();
}

function openEdit(row: ProjectItem) {
  formModal.value?.openEdit(row);
}

async function handleDelete(row: ProjectItem) {
  await ElMessageBox.confirm(`确认删除项目「${row.projectName}」？`, '提示', {
    type: 'warning',
  });
  await deleteProjectApi(row.projectId);
  ElMessage.success('删除成功');
  await gridApi.query();
}

function openDetail(row: ProjectItem) {
  detailDrawer.value?.open(row.projectId, row.projectName);
}

onMounted(fetchCustomers);
</script>

<template>
  <Page
    auto-content-height
    title="项目管理"
    description="项目按状态流转：进行中 → 待交付 → 已交付 → 维护期 · 附交付清单与资料收集"
  >
    <template #extra>
      <ElButton type="primary" :icon="Plus" @click="openCreate">新增项目</ElButton>
    </template>

    <Grid>
      <template #status-tag="{ row }">
        <StatusCell
          :text="(row as ProjectItem).status"
          :tone="PROJECT_STATUS_TONE[(row as ProjectItem).status] ?? 'info'"
        />
      </template>
      <template #row-operations="{ row }">
        <ElButton
          link
          type="primary"
          @click="openDetail(row as ProjectItem)"
        >
          详情
        </ElButton>
        <ElButton
          link
          type="primary"
          @click="openEdit(row as ProjectItem)"
        >
          编辑
        </ElButton>
        <ElButton
          link
          type="danger"
          @click="handleDelete(row as ProjectItem)"
        >
          删除
        </ElButton>
      </template>
    </Grid>

    <ProjectFormModal ref="formModal" @saved="gridApi.query()" />
    <ProjectDetailDrawer ref="detailDrawer" @changed="gridApi.query()" />
  </Page>
</template>
