<script setup lang="ts">
import type { ProjectForm, ProjectItem } from '#/api/core/project';
import type { ContractItem } from '#/api/core/contract';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { ElMessage, ElMessageBox } from 'element-plus';

import { useVbenForm } from '#/adapter/form';
import { getCustomerPageApi } from '#/api/core/customer';
import { getContractPageApi } from '#/api/core/contract';
import {
  createProjectApi,
  updateProjectApi,
} from '#/api/core/project';

/**
 * 项目新增/编辑弹窗。业务口径保留：
 * - 客户 → 合同级联（换客户清合同）
 * - 最终形态多选必选
 * - 编辑时形态变更弹确认（后端将重置交付清单）
 */
const emits = defineEmits<{ saved: [] }>();

const FORM_OPTIONS = [
  { label: 'Web', value: 'web' },
  { label: '小程序', value: 'miniapp' },
  { label: '云服务', value: 'cloud' },
];

const editingId = ref<number | undefined>(undefined);
/** 编辑前项目的原形态串，用于形态变更确认 */
const editingOriginalForms = ref('');

async function loadCustomerOptions() {
  const res = await getCustomerPageApi({ pageIndex: 1, pageSize: 1000 });
  return (res.list ?? []).map((c) => ({
    label: c.companyName,
    value: c.customerId,
  }));
}

async function loadContracts(customerId: number) {
  if (!customerId) return [];
  const res = await getContractPageApi({ pageIndex: 1, pageSize: 1000, customerId });
  return (res.list ?? []).map((c: ContractItem) => ({
    label: c.contractName,
    value: c.contractId,
  }));
}

const [Form, formApi] = useVbenForm({
  commonConfig: { componentProps: { class: 'w-full' } },
  layout: 'horizontal',
  schema: [
    {
      component: 'Input',
      componentProps: { maxlength: 255, placeholder: '项目名称' },
      fieldName: 'projectName',
      label: '项目名称',
      rules: 'required',
    },
    {
      component: 'ApiSelect',
      componentProps: {
        api: loadCustomerOptions,
        filterable: true,
        placeholder: '请选择客户',
      },
      fieldName: 'customerId',
      label: '所属客户',
      rules: 'selectRequired',
    },
    {
      component: 'ApiSelect',
      componentProps: {
        allowClear: true,
        api: async () => [],
        filterable: true,
        placeholder: '可不关联',
      },
      dependencies: {
        componentProps: (values) => ({
          api: async () => loadContracts(values.customerId as number),
          disabled: !values.customerId,
        }),
        triggerFields: ['customerId'],
      },
      fieldName: 'contractId',
      label: '关联合同',
    },
    {
      component: 'CheckboxGroup',
      componentProps: {
        options: FORM_OPTIONS,
      },
      fieldName: 'forms',
      help: '变更形态将重置交付清单，已收集/已确认状态将丢失。',
      label: '最终形态',
      rules: 'selectRequired',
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
    const values = (await formApi.getValues()) as {
      contractId?: number;
      customerId: number;
      forms: string[];
      projectName: string;
    };
    // 形态变更确认（后端清旧插新，已收集/已确认状态将丢失——R2-2 裁决项）
    if (
      editingId.value !== undefined &&
      values.forms.join(',') !== editingOriginalForms.value
    ) {
      try {
        await ElMessageBox.confirm(
          '变更形态将重置交付清单，已收集/已确认状态将丢失，确认保存？',
          '提示',
          { type: 'warning' },
        );
      } catch {
        return; // 用户取消
      }
    }
    modalApi.lock();
    try {
      const payload = {
        projectName: values.projectName,
        customerId: values.customerId,
        contractId: values.contractId || 0,
        forms: values.forms.join(','),
      } as ProjectForm;
      if (editingId.value === undefined) {
        await createProjectApi(payload);
      } else {
        await updateProjectApi({ ...payload, projectId: editingId.value });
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
    const { row } = modalApi.getData<{ row?: ProjectItem }>();
    await formApi.resetForm();
    if (row) {
      editingOriginalForms.value = row.forms;
      await formApi.setValues({
        projectName: row.projectName,
        customerId: row.customerId,
        contractId: row.contractId || undefined,
        forms: row.forms ? row.forms.split(',') : [],
      });
    } else {
      editingOriginalForms.value = '';
    }
  },
});

function openCreate() {
  editingId.value = undefined;
  modalApi.setData({ row: undefined }).setState({ title: '新增项目' }).open();
}

function openEdit(row: ProjectItem) {
  editingId.value = row.projectId;
  modalApi.setData({ row }).setState({ title: '编辑项目' }).open();
}

defineExpose({ openCreate, openEdit });
</script>

<template>
  <Modal :fullscreen-button="false" class="w-[520px]">
    <div class="p-2">
      <Form />
    </div>
  </Modal>
</template>
