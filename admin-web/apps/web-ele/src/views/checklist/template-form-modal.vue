<script setup lang="ts">
import type { ChecklistTemplateItem } from '#/api/core/checklistTemplate';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { ElMessage } from 'element-plus';

import { useVbenForm } from '#/adapter/form';
import {
  createChecklistTemplateApi,
  updateChecklistTemplateApi,
} from '#/api/core/checklistTemplate';

/**
 * 清单模板项新增/编辑弹窗（schema 驱动，行内校验）。
 */
const emits = defineEmits<{ saved: [] }>();

const FORM_TABS = [
  { label: 'Web', value: 'web' },
  { label: '小程序', value: 'miniapp' },
  { label: '云服务', value: 'cloud' },
];

const editingId = ref<number | undefined>(undefined);

const [Form, formApi] = useVbenForm({
  commonConfig: { componentProps: { class: 'w-full' } },
  layout: 'horizontal',
  schema: [
    {
      component: 'Select',
      componentProps: { options: FORM_TABS, placeholder: '请选择形态' },
      fieldName: 'form',
      label: '形态',
      rules: 'selectRequired',
    },
    {
      component: 'Input',
      componentProps: { maxlength: 255, placeholder: '清单项名称' },
      fieldName: 'itemName',
      label: '项名',
      rules: 'required',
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
      if (editingId.value === undefined) {
        await createChecklistTemplateApi({ ...values });
      } else {
        await updateChecklistTemplateApi({ ...values, id: editingId.value });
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
    const { row, defaultForm } = modalApi.getData<{
      defaultForm?: string;
      row?: ChecklistTemplateItem;
    }>();
    await formApi.resetForm();
    if (row) {
      await formApi.setValues({
        form: row.form,
        itemName: row.itemName,
        sort: row.sort,
      });
    } else if (defaultForm) {
      // 新增：默认带上列表当前形态页签
      await formApi.setValues({ form: defaultForm });
    }
  },
});

function openCreate(activeForm: string) {
  editingId.value = undefined;
  modalApi
    .setData({ row: undefined, defaultForm: activeForm })
    .setState({ title: '新增模板项' })
    .open();
}

function openEdit(row: ChecklistTemplateItem) {
  editingId.value = row.id;
  modalApi.setData({ row }).setState({ title: '编辑模板项' }).open();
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
