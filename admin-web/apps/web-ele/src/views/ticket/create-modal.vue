<script setup lang="ts">
import { useVbenModal } from '@vben/common-ui';

import { ElMessage } from 'element-plus';

import { useVbenForm } from '#/adapter/form';
import { getCustomerPageApi } from '#/api/core/customer';
import { getProjectPageApi } from '#/api/core/project';
import { createTicketApi } from '#/api/core/ticket';

/**
 * 内部代建工单弹窗：客户 → 项目级联（选客户后加载其项目）。
 */
const emits = defineEmits<{ saved: [] }>();

const [Form, formApi] = useVbenForm({
  commonConfig: { componentProps: { class: 'w-full' } },
  layout: 'horizontal',
  schema: [
    {
      component: 'ApiSelect',
      componentProps: {
        api: async () => {
          const res = await getCustomerPageApi({ pageIndex: 1, pageSize: 500 });
          return (res.list ?? []).map((c) => ({
            label: c.companyName,
            value: c.customerId,
          }));
        },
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
        api: async (customerId: number) => {
          if (!customerId) return [];
          const res = await getProjectPageApi({
            pageIndex: 1,
            pageSize: 500,
            customerId,
          });
          return (res.list ?? []).map((p) => ({
            label: p.projectName,
            value: p.projectId,
          }));
        },
        filterable: true,
        placeholder: '可不关联',
      },
      dependencies: {
        componentProps: (values) => ({
          api: async () => {
            if (!values.customerId) return [];
            const res = await getProjectPageApi({
              pageIndex: 1,
              pageSize: 500,
              customerId: values.customerId as number,
            });
            return (res.list ?? []).map((p) => ({
              label: p.projectName,
              value: p.projectId,
            }));
          },
          disabled: !values.customerId,
        }),
        triggerFields: ['customerId'],
      },
      fieldName: 'projectId',
      label: '关联项目',
    },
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
      customerId: number;
      projectId?: number;
      title: string;
    };
    modalApi.lock();
    try {
      await createTicketApi({
        customerId: values.customerId,
        projectId: values.projectId || 0,
        title: values.title,
        content: values.content,
      });
      ElMessage.success('工单已创建');
      modalApi.close();
      emits('saved');
    } catch {
      // 错误提示由请求层统一弹出
    } finally {
      modalApi.unlock();
    }
  },
  async onOpenChange(isOpen: boolean) {
    if (isOpen) {
      await formApi.resetForm();
    }
  },
});

function open() {
  modalApi.setState({ title: '代建工单' }).open();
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
