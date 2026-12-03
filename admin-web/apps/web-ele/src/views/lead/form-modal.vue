<script setup lang="ts">
import type { LeadForm, LeadItem } from '#/api/core/lead';
import type { LeadDuplicate } from '#/api/core/lead';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { ElMessage } from 'element-plus';

import { useVbenForm, z } from '#/adapter/form';
import {
  createLeadWithDupApi,
  updateLeadApi,
} from '#/api/core/lead';

/**
 * 线索新增/编辑弹窗。手机号格式校验走 schema（11 位大陆手机号）。
 * 新建命中重复时由父页接管合并流程（saved 事件携带 duplicates）。
 */
const emits = defineEmits<{
  saved: [payload?: { duplicates: LeadDuplicate[]; leadId: number }];
}>();

const PHONE_PATTERN = /^1\d{10}$/;

const editingId = ref<number | undefined>(undefined);

const [Form, formApi] = useVbenForm({
  commonConfig: { componentProps: { class: 'w-full' } },
  layout: 'horizontal',
  schema: [
    {
      component: 'Input',
      componentProps: { maxlength: 255, placeholder: '公司名' },
      fieldName: 'companyName',
      label: '公司名',
      rules: 'required',
    },
    {
      component: 'Input',
      componentProps: { maxlength: 64, placeholder: '联系人（可空）' },
      fieldName: 'contact',
      label: '联系人',
    },
    {
      component: 'Input',
      componentProps: { maxlength: 11, placeholder: '11 位手机号' },
      fieldName: 'phone',
      label: '手机号',
      rules: z.string().regex(PHONE_PATTERN, '手机号格式不正确，应为 11 位大陆手机号'),
    },
    {
      component: 'Input',
      componentProps: { maxlength: 64, placeholder: '来源渠道（可空）' },
      fieldName: 'source',
      label: '来源渠道',
    },
    {
      component: 'Select',
      componentProps: {
        allowClear: true,
        options: [
          { label: '高', value: '高' },
          { label: '中', value: '中' },
          { label: '低', value: '低' },
        ],
        placeholder: '意向等级',
      },
      fieldName: 'intention',
      label: '意向等级',
    },
    {
      component: 'Select',
      componentProps: {
        options: [
          { label: '新线索', value: '新线索' },
          { label: '跟进中', value: '跟进中' },
          { label: '已丢失', value: '已丢失' },
        ],
        placeholder: '状态',
      },
      defaultValue: '新线索',
      fieldName: 'status',
      label: '状态',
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
    const values = (await formApi.getValues()) as LeadForm;
    modalApi.lock();
    try {
      if (editingId.value === undefined) {
        const res = await createLeadWithDupApi({ ...values });
        ElMessage.success('保存成功');
        modalApi.close();
        emits('saved', { duplicates: res.duplicates ?? [], leadId: res.leadId });
      } else {
        await updateLeadApi({ ...values, leadId: editingId.value });
        ElMessage.success('保存成功');
        modalApi.close();
        emits('saved');
      }
    } catch {
      // 错误提示由请求层统一弹出
    } finally {
      modalApi.unlock();
    }
  },
  async onOpenChange(isOpen: boolean) {
    if (!isOpen) return;
    const { row } = modalApi.getData<{ row?: LeadItem }>();
    await formApi.resetForm();
    if (row) {
      await formApi.setValues({
        companyName: row.companyName,
        contact: row.contact,
        phone: row.phone,
        source: row.source,
        intention: row.intention || undefined,
        status: row.status,
      });
    }
  },
});

function openCreate() {
  editingId.value = undefined;
  modalApi.setData({ row: undefined }).setState({ title: '录入线索' }).open();
}

function openEdit(row: LeadItem) {
  editingId.value = row.leadId;
  modalApi.setData({ row }).setState({ title: '编辑线索' }).open();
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
