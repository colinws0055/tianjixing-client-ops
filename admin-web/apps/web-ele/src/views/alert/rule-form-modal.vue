<script setup lang="ts">
import type { AlertRuleItem } from '#/api/core/alertRule';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { ElMessage } from 'element-plus';

import { useVbenForm, z } from '#/adapter/form';
import {
  createAlertRuleApi,
  updateAlertRuleApi,
} from '#/api/core/alertRule';

/**
 * 提醒规则新增/编辑弹窗。
 * 提前量为逗号分隔严格递增整数（0–365），校验口径与原页面一致；
 * 用量阈值仅 usage_threshold 类型显示（dependencies 联动）。
 */
const emits = defineEmits<{ saved: [] }>();

const TYPE_OPTIONS = [
  { label: '资源到期', value: 'resource_expire' },
  { label: '用量阈值（月成本）', value: 'usage_threshold' },
  { label: 'AK 过期', value: 'ak_expire' },
  { label: '年费到期', value: 'annual_fee_expire' },
];

const USAGE_TYPE = 'usage_threshold';

const editingId = ref<number | undefined>(undefined);

/** "1,7,30" → 严格递增整数数组；不合法返回 null（沿用原校验） */
function parseDays(text: string): null | number[] {
  const parts = text
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean);
  if (parts.length === 0) return null;
  const days: number[] = [];
  for (const p of parts) {
    const n = Number.parseInt(p, 10);
    if (!Number.isInteger(n) || String(n) !== p) return null;
    if (n < 0 || n > 365) return null;
    days.push(n);
  }
  for (let i = 1; i < days.length; i++) {
    if (days[i]! <= days[i - 1]!) return null;
  }
  return days;
}

const daysValidator = z
  .string()
  .refine((v) => parseDays(v) !== null, {
    message: '提前量须为 0–365 的整数，逗号分隔且严格递增（不得重复）',
  });

/** "[1,7,30]" → "1,7,30"（编辑回填用） */
function daysToText(days: string) {
  try {
    const arr = JSON.parse(days) as number[];
    return Array.isArray(arr) ? arr.join(',') : days;
  } catch {
    return days;
  }
}

const [Form, formApi] = useVbenForm({
  commonConfig: { componentProps: { class: 'w-full' } },
  layout: 'horizontal',
  schema: [
    {
      component: 'Select',
      componentProps: {
        options: TYPE_OPTIONS,
        placeholder: '请选择事件类型',
      },
      defaultValue: 'resource_expire',
      fieldName: 'type',
      label: '事件类型',
      rules: 'selectRequired',
    },
    {
      component: 'Input',
      componentProps: { placeholder: '如 1,7,30（逗号分隔，严格递增，0–365）' },
      defaultValue: '1,7,30',
      fieldName: 'days',
      help: '到期前 N 天提醒；0 表示到期当天。须严格递增且不得重复。',
      label: '提前量（天）',
      rules: daysValidator,
    },
    {
      component: 'InputNumber',
      componentProps: { max: 10_000_000, min: 1, placeholder: '月成本阈值（元）' },
      defaultValue: 1000,
      dependencies: {
        if: (values) => (values.type ?? '') === USAGE_TYPE,
        rules: (values) =>
          (values.type ?? '') === USAGE_TYPE
            ? z.number().min(1, '用量阈值必填且范围为 1–10000000 元')
            : null,
        triggerFields: ['type'],
      },
      fieldName: 'usageThreshold',
      help: '月成本累计超过该阈值时提醒（单位：元）。',
      label: '用量阈值（元）',
    },
    {
      component: 'Input',
      componentProps: { placeholder: 'https://…（留空表示不推送群消息）' },
      fieldName: 'webhook',
      label: 'Webhook',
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
  async onConfirm() {
    const { valid } = await formApi.validate();
    if (!valid) return;
    const values = (await formApi.getValues()) as {
      days: string;
      status: number;
      type: string;
      usageThreshold: number;
      webhook: string;
    };
    modalApi.lock();
    try {
      const payload = {
        type: values.type,
        days: JSON.stringify(parseDays(values.days) ?? []),
        usageThreshold:
          values.type === USAGE_TYPE ? values.usageThreshold : 0,
        webhook: values.webhook.trim(),
        status: values.status,
      };
      if (editingId.value === undefined) {
        await createAlertRuleApi(payload);
      } else {
        await updateAlertRuleApi({ ...payload, id: editingId.value });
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
    const { row } = modalApi.getData<{ row?: AlertRuleItem }>();
    await formApi.resetForm();
    // 编辑态：事件类型不可改（后端按类型唯一）
    await formApi.updateSchema([
      {
        componentProps: {
          disabled: editingId.value !== undefined,
        },
        fieldName: 'type',
      },
    ]);
    if (row) {
      await formApi.setValues({
        type: row.type,
        days: daysToText(row.days),
        usageThreshold: row.usageThreshold || 1000,
        webhook: row.webhook,
        status: row.status,
      });
    }
  },
});

function openCreate() {
  editingId.value = undefined;
  modalApi.setData({ row: undefined }).setState({ title: '新增提醒规则' }).open();
}

function openEdit(row: AlertRuleItem) {
  editingId.value = row.id;
  modalApi.setData({ row }).setState({ title: '编辑提醒规则' }).open();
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
