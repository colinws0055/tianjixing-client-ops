<script setup lang="ts">
import type { ContactItem } from '#/api/core/customer';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { ElMessage } from 'element-plus';

import { useVbenForm, z } from '#/adapter/form';
import { createContactApi, updateContactApi } from '#/api/core/customer';

/**
 * 客户联系人新增/编辑弹窗（详情抽屉内嵌套打开）。
 * 手机号格式沿用页面原有校验口径（11 位大陆手机号正则），走 schema 规则行内报错。
 */
const emits = defineEmits<{ saved: [] }>();

const PHONE_PATTERN = /^1\d{10}$/;

const customerId = ref(0);
const editingId = ref<number | undefined>(undefined);

const [Form, formApi] = useVbenForm({
  commonConfig: { componentProps: { class: 'w-full' } },
  layout: 'vertical',
  schema: [
    {
      component: 'Input',
      componentProps: { maxlength: 64, placeholder: '请输入联系人姓名' },
      fieldName: 'contactName',
      label: '姓名',
      rules: 'required',
    },
    {
      component: 'Input',
      componentProps: { maxlength: 11, placeholder: '11 位大陆手机号' },
      fieldName: 'phone',
      label: '手机号',
      rules: z
        .string()
        .regex(PHONE_PATTERN, '手机号格式不正确，应为 11 位大陆手机号'),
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
      contactName: string;
      phone: string;
    };
    modalApi.lock();
    try {
      if (editingId.value === undefined) {
        await createContactApi({ ...values, customerId: customerId.value });
      } else {
        await updateContactApi({
          ...values,
          contactId: editingId.value,
          customerId: customerId.value,
        });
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
    const { row } = modalApi.getData<{ row?: ContactItem }>();
    await formApi.resetForm();
    if (row) {
      await formApi.setValues({
        contactName: row.contactName,
        phone: row.phone,
      });
    }
  },
});

function openCreate(cid: number) {
  customerId.value = cid;
  editingId.value = undefined;
  modalApi.setData({ row: undefined }).setState({ title: '新增联系人' }).open();
}

function openEdit(row: ContactItem) {
  customerId.value = row.customerId;
  editingId.value = row.contactId;
  modalApi.setData({ row }).setState({ title: '编辑联系人' }).open();
}

defineExpose({ openCreate, openEdit });
</script>

<template>
  <Modal :fullscreen-button="false" class="w-[420px]">
    <div class="p-2">
      <Form />
    </div>
  </Modal>
</template>
