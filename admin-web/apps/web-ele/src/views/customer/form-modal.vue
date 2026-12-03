<script setup lang="ts">
import type { CustomerForm, CustomerItem } from '#/api/core/customer';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { ElMessage } from 'element-plus';

import { useVbenForm } from '#/adapter/form';
import { createCustomerApi, updateCustomerApi } from '#/api/core/customer';

/**
 * 客户新增/编辑弹窗：useVbenModal（遮罩/圆角/统一 footer）+ useVbenForm
 * （schema 驱动、行内校验）。编辑态经 modalApi.setData 传入行数据。
 */
const emits = defineEmits<{ saved: [] }>();

const editingId = ref<number | undefined>(undefined);

const [Form, formApi] = useVbenForm({
  commonConfig: {
    componentProps: { class: 'w-full' },
  },
  layout: 'vertical',
  schema: [
    {
      component: 'Input',
      componentProps: { maxlength: 255, placeholder: '请输入公司名' },
      fieldName: 'companyName',
      label: '公司名',
      rules: 'required',
    },
    {
      component: 'Input',
      componentProps: { maxlength: 64, placeholder: '请输入行业' },
      fieldName: 'industry',
      label: '行业',
    },
    {
      component: 'Textarea',
      componentProps: {
        maxlength: 255,
        placeholder: '备注（可空）',
        rows: 3,
        showWordLimit: true,
      },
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
    const values = (await formApi.getValues()) as CustomerForm;
    modalApi.lock();
    try {
      if (editingId.value === undefined) {
        await createCustomerApi({ ...values });
      } else {
        await updateCustomerApi({ ...values, customerId: editingId.value });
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
    const { row } = modalApi.getData<{ row?: CustomerItem }>();
    await formApi.resetForm();
    if (row) {
      await formApi.setValues({
        companyName: row.companyName,
        industry: row.industry,
        remark: row.remark,
      });
    }
  },
});

function openCreate() {
  editingId.value = undefined;
  modalApi.setData({ row: undefined }).setState({ title: '新增客户' }).open();
}

function openEdit(row: CustomerItem) {
  editingId.value = row.customerId;
  modalApi.setData({ row }).setState({ title: '编辑客户' }).open();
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
