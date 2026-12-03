<script setup lang="ts">
import type { VxeTableGridColumns } from '#/adapter/vxe-table';

import type { ChecklistTemplateItem } from '#/api/core/checklistTemplate';

import { ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Plus } from '@vben/icons';

import { ElButton, ElMessage, ElMessageBox, ElTabs, ElTabPane } from 'element-plus';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import {
  deleteChecklistTemplateApi,
  getChecklistTemplatePageApi,
} from '#/api/core/checklistTemplate';

import TemplateFormModal from './template-form-modal.vue';

defineOptions({ name: 'ChecklistTemplate' });

/** 形态取值域与展示名，与后端 models.FormOrder 一致 */
const FORM_TABS = [
  { label: 'Web', value: 'web' },
  { label: '小程序', value: 'miniapp' },
  { label: '云服务', value: 'cloud' },
];

const activeForm = ref('web');

/** RFC3339 时间取日期部分展示 */
function formatDate(value: null | string) {
  return value ? value.slice(0, 10) : '-';
}

const columns: VxeTableGridColumns<ChecklistTemplateItem> = [
  { field: 'itemName', title: '项名', minWidth: 200 },
  { field: 'sort', title: '排序', width: 100 },
  {
    field: 'createdAt',
    formatter: ({ cellValue }) => formatDate(cellValue),
    title: '创建时间',
    width: 120,
  },
  {
    field: 'operation',
    fixed: 'right',
    slots: { default: 'row-operations' },
    title: '操作',
    width: 160,
  },
];

const [Grid, gridApi] = useVbenVxeGrid({
  gridOptions: {
    columns,
    height: 'auto',
    pagerConfig: { pageSize: 10, pageSizes: [10, 20, 50] },
    proxyConfig: {
      ajax: {
        query: async ({
          page,
        }: {
          page: { currentPage: number; pageSize: number };
        }) => {
          const res = await getChecklistTemplatePageApi({
            pageIndex: page.currentPage,
            pageSize: page.pageSize,
            form: activeForm.value,
          });
          return { items: res.list ?? [], total: res.count ?? 0 };
        },
      },
    },
    rowConfig: { keyField: 'id' },
  },
});

/** 切换形态页签即重新查询（形态是数据分区不是筛选条件） */
function handleTabChange() {
  gridApi.query();
}

const formModal = ref<InstanceType<typeof TemplateFormModal>>();

function openCreate() {
  formModal.value?.openCreate(activeForm.value);
}

function openEdit(row: ChecklistTemplateItem) {
  formModal.value?.openEdit(row);
}

async function handleDelete(row: ChecklistTemplateItem) {
  await ElMessageBox.confirm(
    `确认删除模板项「${row.itemName}」？删除只影响之后新生成的项目，已生成项目的清单不变。`,
    '提示',
    { type: 'warning' },
  );
  await deleteChecklistTemplateApi(row.id);
  ElMessage.success('删除成功');
  await gridApi.query();
}
</script>

<template>
  <Page
    title="清单模板"
    description="按最终形态（Web / 小程序 / 云服务）维护交付清单模板 · 新项目生成清单的依据"
  >
    <template #extra>
      <ElButton type="primary" :icon="Plus" @click="openCreate">新增模板项</ElButton>
    </template>

    <Grid>
      <template #toolbar-actions>
        <ElTabs v-model="activeForm" class="template-tabs" @tab-change="handleTabChange">
          <ElTabPane
            v-for="t in FORM_TABS"
            :key="t.value"
            :label="t.label"
            :name="t.value"
          />
        </ElTabs>
      </template>
      <template #row-operations="{ row }">
        <ElButton
          link
          type="primary"
          @click="openEdit(row as ChecklistTemplateItem)"
        >
          编辑
        </ElButton>
        <ElButton
          link
          type="danger"
          @click="handleDelete(row as ChecklistTemplateItem)"
        >
          删除
        </ElButton>
      </template>
    </Grid>

    <TemplateFormModal ref="formModal" @saved="gridApi.query()" />
  </Page>
</template>

<style scoped>
.template-tabs :deep(.el-tabs__header) {
  margin-bottom: 0;
}
</style>
