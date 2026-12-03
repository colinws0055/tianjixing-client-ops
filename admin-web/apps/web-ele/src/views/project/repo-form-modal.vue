<script setup lang="ts">
import type { RepoInfoForm, RepoInfoItem } from '#/api/core/repoInfo';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { ElMessage } from 'element-plus';

import { useVbenForm } from '#/adapter/form';
import {
  createRepoInfoApi,
  updateRepoInfoApi,
} from '#/api/core/repoInfo';

/** 仓库新增/编辑弹窗（项目详情抽屉内） */
const emits = defineEmits<{ saved: [] }>();

const projectId = ref(0);
const editingId = ref<number | undefined>(undefined);

const [Form, formApi] = useVbenForm({
  commonConfig: { componentProps: { class: 'w-full' } },
  layout: 'horizontal',
  schema: [
    {
      component: 'Input',
      componentProps: { maxlength: 255, placeholder: 'git 仓库地址' },
      fieldName: 'repoUrl',
      label: '仓库地址',
      rules: 'required',
    },
    {
      component: 'Input',
      componentProps: { maxlength: 64, placeholder: '分支（可空，如 main）' },
      fieldName: 'branch',
      label: '分支',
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
    const values = (await formApi.getValues()) as RepoInfoForm;
    modalApi.lock();
    try {
      if (editingId.value === undefined) {
        await createRepoInfoApi({ ...values, projectId: projectId.value });
      } else {
        await updateRepoInfoApi({ ...values, repoId: editingId.value });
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
    const { row } = modalApi.getData<{ row?: RepoInfoItem }>();
    await formApi.resetForm();
    if (row) {
      await formApi.setValues({
        repoUrl: row.repoUrl,
        branch: row.branch,
        remark: row.remark,
      });
    }
  },
});

function openCreate(pid: number) {
  projectId.value = pid;
  editingId.value = undefined;
  modalApi.setData({ row: undefined }).setState({ title: '新增仓库' }).open();
}

function openEdit(row: RepoInfoItem) {
  projectId.value = row.projectId;
  editingId.value = row.repoId;
  modalApi.setData({ row }).setState({ title: '编辑仓库' }).open();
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
