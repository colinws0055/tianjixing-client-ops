<script setup lang="ts">
import type { SysUserForm, SysUserItem } from '#/api/core/sysUser';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { ElMessage } from 'element-plus';

import { useVbenForm } from '#/adapter/form';
import { getSysRolePageApi } from '#/api/core/sysRole';
import { createSysUserApi, updateSysUserApi } from '#/api/core/sysUser';

/**
 * 系统用户新增/编辑弹窗。
 * 角色必选（无角色的用户登录时查 sys_role 失败，无法登录——BUG 修复保留）；
 * 新建必须设密码，编辑留空不修改；用户名编辑态锁定。
 */
const emits = defineEmits<{ saved: [] }>();

const editingId = ref<number | undefined>(undefined);

async function loadRoleOptions() {
  const res = await getSysRolePageApi({ pageIndex: 1, pageSize: 100 });
  return (res.list ?? []).map((r) => ({
    label: r.roleName,
    value: r.roleId,
  }));
}

const [Form, formApi] = useVbenForm({
  commonConfig: { componentProps: { class: 'w-full' } },
  layout: 'horizontal',
  schema: [
    {
      component: 'Input',
      componentProps: { maxlength: 64, placeholder: '登录用户名' },
      fieldName: 'username',
      label: '用户名',
      rules: 'required',
    },
    {
      component: 'Input',
      componentProps: { maxlength: 128, placeholder: '显示昵称' },
      fieldName: 'nickName',
      label: '昵称',
      rules: 'required',
    },
    {
      component: 'Input',
      componentProps: { maxlength: 11, placeholder: '11 位手机号' },
      fieldName: 'phone',
      label: '手机号',
      rules: 'required',
    },
    {
      component: 'Input',
      componentProps: { maxlength: 128, placeholder: '邮箱（可空）' },
      fieldName: 'email',
      label: '邮箱',
    },
    {
      component: 'ApiSelect',
      componentProps: {
        api: loadRoleOptions,
        filterable: true,
        placeholder: '必选（无角色无法登录）',
      },
      fieldName: 'roleId',
      label: '角色',
      rules: 'selectRequired',
    },
    {
      component: 'Input',
      componentProps: {
        autocomplete: 'new-password',
        placeholder: '必填',
        showpassword: true,
        type: 'password',
      },
      fieldName: 'password',
      label: '密码',
    },
    {
      component: 'RadioGroup',
      componentProps: {
        options: [
          { label: '启用', value: '2' },
          { label: '停用', value: '1' },
        ],
      },
      defaultValue: '2',
      fieldName: 'status',
      label: '状态',
    },
    {
      component: 'Input',
      componentProps: { maxlength: 255, placeholder: '备注（可空）' },
      fieldName: 'remark',
      label: '备注',
    },
  ],
  showDefaultActions: false,
  wrapperClass: 'grid-cols-1',
});

const [Modal, modalApi] = useVbenModal({
  destroyOnClose: true,
  async onConfirm() {
    const { valid } = await formApi.validate();
    if (!valid) return;
    const values = (await formApi.getValues()) as SysUserForm;
    if (editingId.value === undefined && !values.password) {
      ElMessage.warning('新建用户必须设置密码');
      return;
    }
    modalApi.lock();
    try {
      if (editingId.value === undefined) {
        await createSysUserApi({ ...values });
      } else {
        await updateSysUserApi({ ...values, userId: editingId.value });
      }
      ElMessage.success('保存成功');
      modalApi.close();
      emits('saved');
    } catch {
      // 错误提示由请求层统一弹出
    } finally {
      modalApi.unlock();
    }
  },
  async onOpenChange(isOpen: boolean) {
    if (!isOpen) return;
    const { row } = modalApi.getData<{ row?: SysUserItem }>();
    await formApi.resetForm();
    // 用户名编辑态锁定；密码占位区分新建/编辑
    await formApi.updateSchema([
      {
        componentProps: { disabled: editingId.value !== undefined },
        fieldName: 'username',
      },
      {
        componentProps: {
          placeholder:
            editingId.value === undefined ? '必填' : '留空则不修改',
        },
        fieldName: 'password',
      },
    ]);
    if (row) {
      await formApi.setValues({
        username: row.username,
        nickName: row.nickName,
        phone: row.phone,
        email: row.email,
        roleId: row.roleId,
        password: '',
        status: row.status,
        remark: row.remark,
      });
    }
  },
});

function openCreate() {
  editingId.value = undefined;
  modalApi.setData({ row: undefined }).setState({ title: '新增用户' }).open();
}

function openEdit(row: SysUserItem) {
  editingId.value = row.userId;
  modalApi.setData({ row }).setState({ title: '编辑用户' }).open();
}

defineExpose({ openCreate, openEdit });
</script>

<template>
  <Modal :fullscreen-button="false" class="w-[480px]">
    <div class="p-2">
      <Form />
    </div>
  </Modal>
</template>
