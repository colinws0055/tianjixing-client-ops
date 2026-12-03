<script setup lang="ts">
import type { VbenFormProps } from '#/adapter/form';
import type { VxeTableGridColumns } from '#/adapter/vxe-table';

import type { SysUserItem } from '#/api/core/sysUser';

import { ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Plus } from '@vben/icons';

import { ElButton, ElMessage, ElMessageBox } from 'element-plus';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import { getSysRolePageApi } from '#/api/core/sysRole';
import { deleteSysUserApi, getSysUserPageApi } from '#/api/core/sysUser';

import SysUserFormModal from './form-modal.vue';
import { StatusCell } from '#/views/components';

defineOptions({ name: 'AdminSysUser' });

/** 角色名映射：roleId → roleName（失败降级显示 ID） */
const roles = ref<{ roleId: number; roleName: string }[]>([]);

async function fetchRoles() {
  try {
    const res = await getSysRolePageApi({ pageIndex: 1, pageSize: 100 });
    roles.value = (res.list ?? []).map((r) => ({
      roleId: r.roleId,
      roleName: r.roleName,
    }));
  } catch {
    roles.value = [];
  }
}

function roleName(roleId: number) {
  return roles.value.find((r) => r.roleId === roleId)?.roleName ?? String(roleId);
}

/** 用户状态：2=启用、1=停用（与登录校验 status='2' 口径一致） */
function statusLabel(status: string) {
  return status === '2' ? '启用' : '停用';
}

const formOptions: VbenFormProps = {
  collapsed: false,
  schema: [
    {
      component: 'Input',
      componentProps: { allowClear: true, placeholder: '用户名' },
      fieldName: 'username',
      label: '用户名',
    },
  ],
  submitOnChange: false,
};

const columns: VxeTableGridColumns<SysUserItem> = [
  { field: 'username', title: '用户名', minWidth: 120 },
  { field: 'nickName', title: '昵称', minWidth: 120 },
  { field: 'phone', title: '手机号', width: 130 },
  { field: 'email', title: '邮箱', minWidth: 160 },
  {
    field: 'roleId',
    formatter: ({ cellValue }) => roleName(cellValue),
    title: '角色',
    minWidth: 120,
  },
  {
    field: 'status',
    slots: { default: 'status-tag' },
    title: '状态',
    width: 90,
  },
  {
    field: 'userId',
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
          const res = await getSysUserPageApi({
            pageIndex: page.currentPage,
            pageSize: page.pageSize,
            username: formValues.username || undefined,
          });
          return { items: res.list ?? [], total: res.count ?? 0 };
        },
      },
    },
    rowConfig: { keyField: 'userId' },
    toolbarConfig: { search: true },
  },
});

const formModal = ref<InstanceType<typeof SysUserFormModal>>();

function openCreate() {
  formModal.value?.openCreate();
}

function openEdit(row: SysUserItem) {
  formModal.value?.openEdit(row);
}

async function handleDelete(row: SysUserItem) {
  await ElMessageBox.confirm(`确认删除用户「${row.username}」？`, '提示', {
    type: 'warning',
  });
  await deleteSysUserApi(row.userId);
  ElMessage.success('删除成功');
  await gridApi.query();
}

void fetchRoles();
</script>

<template>
  <Page
    auto-content-height
    title="用户管理"
    description="内部用户与角色分配 · 新建用户须指定角色否则无法登录"
  >
    <template #extra>
      <ElButton type="primary" :icon="Plus" @click="openCreate">新增用户</ElButton>
    </template>

    <Grid>
      <template #status-tag="{ row }">
        <StatusCell
          :text="statusLabel((row as SysUserItem).status)"
          :tone="(row as SysUserItem).status === '2' ? 'success' : 'danger'"
        />
      </template>
      <template #row-operations="{ row }">
        <ElButton
          link
          type="primary"
          @click="openEdit(row as SysUserItem)"
        >
          编辑
        </ElButton>
        <ElButton
          link
          type="danger"
          @click="handleDelete(row as SysUserItem)"
        >
          删除
        </ElButton>
      </template>
    </Grid>

    <SysUserFormModal ref="formModal" @saved="gridApi.query()" />
  </Page>
</template>
