<script setup lang="ts">
import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { ElMessage } from 'element-plus';

import { useVbenForm } from '#/adapter/form';
import { createChecklistItemApi } from '#/api/core/checklist';

/** 补入清单项弹窗（项目详情抽屉内） */
const emits = defineEmits<{ saved: [] }>();

const FORM_OPTIONS = [
  { label: 'Web', value: 'web' },
  { label: '小程序', value: 'miniapp' },
  { label: '云服务', value: 'cloud' },
];

const projectId = ref(0);

const [Form, formApi] = useVbenForm({
  commonConfig: { componentProps: { class: 'w-full' } },
  layout: 'horizontal',
  schema: [
    {
      component: 'Input',
      componentProps: { maxlength: 255, placeholder: '清单项名称' },
      fieldName: 'itemName',
      label: '项名',
      rules: 'required',
    },
    {
      component: 'Select',
      componentProps: { options: FORM_OPTIONS, placeholder: '请选择形态' },
      defaultValue: 'web',
      fieldName: 'form',
      label: '来源形态',
      rules: 'selectRequired',
    },
    {
      component: 'InputNumber',
      componentProps: { min: 0, placeholder: '排序号' },
      defaultValue: 0,
      fieldName: 'sort',
      label: '排序',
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
      form: string;
      itemName: string;
      sort: number;
    };
    modalApi.lock();
    try {
      await createChecklistItemApi({ projectId: projectId.value, ...values });
      ElMessage.success('已补入清单项');
      modalApi.close();
      emits('saved');
    } catch {
      // 错误提示由请求层统一弹出
    } finally {
      modalApi.unlock();
    }
  },
  async onOpenChange(isOpen: boolean) {
    if (isOpen) await formApi.resetForm();
  },
});

function open(pid: number) {
  projectId.value = pid;
  modalApi.setState({ title: '补入清单项' }).open();
}

defineExpose({ open });
</script>

<template>
  <Modal :fullscreen-button="false" class="w-[480px]">
    <div class="p-2">
      <Form />
    </div>
  </Modal>
</template>
