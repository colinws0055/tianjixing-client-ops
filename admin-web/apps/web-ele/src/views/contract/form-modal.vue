<script setup lang="ts">
import type { ContractForm, ContractItem } from '#/api/core/contract';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { ElMessage } from 'element-plus';

import { useVbenForm } from '#/adapter/form';
import { getCustomerPageApi } from '#/api/core/customer';
import { createContractApi, updateContractApi } from '#/api/core/contract';

/**
 * 合同新增/编辑弹窗：useVbenModal + useVbenForm（schema 驱动、行内校验）。
 * 金额/日期字段沿用页面原有口径（decimal 两位、YYYY-MM-DD）。
 */
const emits = defineEmits<{ saved: [] }>();

const editingId = ref<number | undefined>(undefined);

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
      component: 'Input',
      componentProps: { maxlength: 255, placeholder: '请输入合同名称' },
      fieldName: 'contractName',
      label: '合同名称',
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
      component: 'InputNumber',
      componentProps: { min: 0, precision: 2, placeholder: '合同金额' },
      fieldName: 'amount',
      label: '合同金额（元）',
    },
    {
      component: 'DatePicker',
      componentProps: {
        placeholder: '签订日',
        type: 'date',
        valueFormat: 'YYYY-MM-DD',
      },
      fieldName: 'signDate',
      label: '签订日',
    },
    {
      component: 'DatePicker',
      componentProps: {
        placeholder: '服务起',
        type: 'date',
        valueFormat: 'YYYY-MM-DD',
      },
      fieldName: 'serviceStart',
      label: '服务起',
    },
    {
      component: 'DatePicker',
      componentProps: {
        placeholder: '服务止',
        type: 'date',
        valueFormat: 'YYYY-MM-DD',
      },
      fieldName: 'serviceEnd',
      label: '服务止',
    },
    {
      component: 'InputNumber',
      componentProps: { min: 0, precision: 2, placeholder: '年服务费' },
      fieldName: 'annualFee',
      label: '年服务费（元）',
    },
    {
      component: 'DatePicker',
      componentProps: {
        placeholder: '年费到期日（空则按服务止推导）',
        type: 'date',
        valueFormat: 'YYYY-MM-DD',
      },
      fieldName: 'annualFeeDue',
      label: '年费到期日',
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
    const values = (await formApi.getValues()) as ContractForm;
    modalApi.lock();
    try {
      if (editingId.value === undefined) {
        await createContractApi({ ...values });
      } else {
        await updateContractApi({ ...values, contractId: editingId.value });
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
    const { row } = modalApi.getData<{ row?: ContractItem }>();
    await formApi.resetForm();
    if (row) {
      await formApi.setValues({
        contractName: row.contractName,
        customerId: row.customerId,
        amount: row.amount,
        signDate: row.signDate?.slice(0, 10) ?? null,
        serviceStart: row.serviceStart?.slice(0, 10) ?? null,
        serviceEnd: row.serviceEnd?.slice(0, 10) ?? null,
        annualFee: row.annualFee,
        annualFeeDue: row.annualFeeDue?.slice(0, 10) ?? null,
      });
    }
  },
});

function openCreate() {
  editingId.value = undefined;
  modalApi.setData({ row: undefined }).setState({ title: '新增合同' }).open();
}

function openEdit(row: ContractItem) {
  editingId.value = row.contractId;
  modalApi.setData({ row }).setState({ title: '编辑合同' }).open();
}

defineExpose({ openCreate, openEdit });
</script>

<template>
  <Modal :fullscreen-button="false" class="w-[560px]">
    <div class="p-2">
      <Form />
    </div>
  </Modal>
</template>
