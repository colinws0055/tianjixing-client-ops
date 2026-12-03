<script setup lang="ts">
import type { TicketDetail } from '#/api/core/ticket';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { ElMessage } from 'element-plus';

import { useVbenForm } from '#/adapter/form';
import { updateTicketApi } from '#/api/core/ticket';

/** 工单编辑弹窗（仅标题与问题描述，从详情抽屉内打开） */
const emits = defineEmits<{ saved: [] }>();

const editingId = ref(0);

const [Form, formApi] = useVbenForm({
  commonConfig: { componentProps: { class: 'w-full' } },
  layout: 'horizontal',
  schema: [
    {
      component: 'Input',
      componentProps: { maxlength: 255, placeholder: '工单标题' },
      fieldName: 'title',
      label: '标题',
      rules: 'required',
    },
    {
      component: 'Textarea',
      componentProps: {
        maxlength: 2000,
        placeholder: '描述问题现象、影响范围与期望',
        rows: 4,
        showWordLimit: true,
      },
      fieldName: 'content',
      label: '问题描述',
      rules: 'required',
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
      content: string;
      title: string;
    };
    modalApi.lock();
    try {
      await updateTicketApi({
        id: editingId.value,
        title: values.title,
        content: values.content,
      });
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
    const { row } = modalApi.getData<{ row?: TicketDetail }>();
    await formApi.resetForm();
    if (row) {
      await formApi.setValues({ title: row.title, content: row.content });
    }
  },
});

function open(row: TicketDetail) {
  editingId.value = row.id;
  modalApi.setData({ row }).setState({ title: '编辑工单' }).open();
}

defineExpose({ open });
</script>

<template>
  <Modal :fullscreen-button="false" class="w-[520px]">
    <div class="p-2">
      <Form />
    </div>
  </Modal>
</template>
