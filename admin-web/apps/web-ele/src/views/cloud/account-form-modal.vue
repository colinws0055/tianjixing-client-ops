<script setup lang="ts">
import type { CloudAccountItem } from '#/api/core/cloudAccount';

import { computed, ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { ElMessage } from 'element-plus';

import { useVbenForm } from '#/adapter/form';
import { getCustomerPageApi } from '#/api/core/customer';
import {
  createCloudAccountApi,
  updateCloudAccountApi,
} from '#/api/core/cloudAccount';

/**
 * 云账号新增/编辑弹窗。红线约束保留：
 * - AK/SK 提交后清空、任何位置不回显明文（编辑态留空表示不修改）
 * - 编辑时所属客户与云厂商不可改
 */
const emits = defineEmits<{ saved: [] }>();

const editingId = ref<number | undefined>(undefined);
const isEdit = computed(() => editingId.value !== undefined);

/** 表单日期串 → 后端可解析的 ISO 时间；空值回 null */
function toIsoDate(value: null | string) {
  if (!value) return null;
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? null : d.toISOString();
}

async function loadCustomerOptions() {
  const res = await getCustomerPageApi({ pageIndex: 1, pageSize: 1000 });
  return (res.list ?? []).map((c) => ({
    label: c.companyName,
    value: c.customerId,
  }));
}

const [Form, formApi] = useVbenForm({
  commonConfig: { componentProps: { class: 'w-full' } },
  layout: 'horizontal',
  schema: [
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
      component: 'Select',
      componentProps: {
        options: [{ label: '阿里云（aliyun）', value: 'aliyun' }],
        placeholder: '请选择云厂商',
      },
      fieldName: 'provider',
      label: '云厂商',
    },
    {
      component: 'Input',
      componentProps: {
        autocomplete: 'new-password',
        maxlength: 128,
        placeholder: '必填',
        showpassword: true,
        type: 'password',
      },
      fieldName: 'accessKey',
      label: 'AccessKey',
    },
    {
      component: 'Input',
      componentProps: {
        autocomplete: 'new-password',
        maxlength: 128,
        placeholder: '必填',
        showpassword: true,
        type: 'password',
      },
      fieldName: 'secretKey',
      label: 'SecretKey',
    },
    {
      component: 'Input',
      componentProps: { maxlength: 255, placeholder: '用途（可空）' },
      fieldName: 'purpose',
      label: '用途',
    },
    {
      component: 'DatePicker',
      componentProps: {
        placeholder: '可空',
        type: 'date',
        valueFormat: 'YYYY-MM-DD',
      },
      fieldName: 'expireAt',
      label: '到期时间',
    },
    {
      component: 'RadioGroup',
      componentProps: {
        options: [
          { label: '启用', value: 1 },
          { label: '停用', value: 2 },
        ],
      },
      defaultValue: 1,
      fieldName: 'status',
      label: '状态',
    },
  ],
  showDefaultActions: false,
  wrapperClass: 'grid-cols-1',
});

const [Modal, modalApi] = useVbenModal({
  destroyOnClose: true,
  description: 'AK/SK 加密存储，保存后任何页面不再显示明文，仅保留末 4 位。',
  async onConfirm() {
    const { valid } = await formApi.validate();
    if (!valid) return;
    const values = (await formApi.getValues()) as {
      accessKey: string;
      customerId: number;
      expireAt: null | string;
      provider: string;
      purpose: string;
      secretKey: string;
      status: number;
    };
    // 编辑态：重置须同时填 AK 与 SK，或都留空（沿用原校验口径）
    if (isEdit.value && !!values.accessKey !== !!values.secretKey) {
      ElMessage.warning('重置须同时填写 accessKey 与 secretKey，或都留空');
      return;
    }
    modalApi.lock();
    try {
      if (editingId.value === undefined) {
        await createCloudAccountApi({
          ...values,
          expireAt: toIsoDate(values.expireAt),
        });
      } else {
        await updateCloudAccountApi({
          id: editingId.value,
          purpose: values.purpose,
          expireAt: toIsoDate(values.expireAt),
          status: values.status,
          accessKey: values.accessKey,
          secretKey: values.secretKey,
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
    const { row } = modalApi.getData<{ row?: CloudAccountItem }>();
    await formApi.resetForm();
    // 编辑态：客户/厂商锁定，AK/SK 留空表示不修改（placeholder 提示）
    await formApi.updateSchema([
      {
        componentProps: {
          disabled: editingId.value !== undefined,
        },
        fieldName: 'customerId',
      },
      {
        componentProps: {
          disabled: editingId.value !== undefined,
        },
        fieldName: 'provider',
      },
      {
        componentProps: {
          placeholder:
            editingId.value !== undefined ? '留空表示不修改' : '必填',
        },
        fieldName: 'accessKey',
      },
      {
        componentProps: {
          placeholder:
            editingId.value !== undefined ? '留空表示不修改' : '必填',
        },
        fieldName: 'secretKey',
      },
    ]);
    if (row) {
      await formApi.setValues({
        customerId: row.customerId,
        provider: row.provider,
        accessKey: '',
        secretKey: '',
        purpose: row.purpose,
        expireAt: row.expireAt ? row.expireAt.slice(0, 10) : null,
        status: row.status,
      });
    }
  },
});

function openCreate() {
  editingId.value = undefined;
  modalApi.setData({ row: undefined }).setState({ title: '新增云账号' }).open();
}

function openEdit(row: CloudAccountItem) {
  editingId.value = row.id;
  modalApi.setData({ row }).setState({ title: '编辑云账号' }).open();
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
