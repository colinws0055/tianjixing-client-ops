<script setup lang="ts">
import type { LeadDuplicate } from '#/api/core/lead';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { ElMessage, ElRadio, ElRadioGroup } from 'element-plus';

import { mergeLeadApi } from '#/api/core/lead';

/** 发现重复线索弹窗：选择主线索，新线索将并入主线索 */
const emits = defineEmits<{ merged: [] }>();

const mergeNewLeadId = ref(0);
const mergeCandidates = ref<LeadDuplicate[]>([]);
const mergeMainId = ref(0);
const merging = ref(false);

async function handleMerge() {
  if (!mergeMainId.value || !mergeNewLeadId.value) return;
  merging.value = true;
  try {
    await mergeLeadApi(mergeMainId.value, mergeNewLeadId.value);
    ElMessage.success('合并成功');
    modalApi.close();
    emits('merged');
  } catch {
    // 错误提示由请求层统一弹出
  } finally {
    merging.value = false;
  }
}

const [Modal, modalApi] = useVbenModal({
  destroyOnClose: true,
  cancelText: '暂不合并',
  confirmText: '合并',
  async onConfirm() {
    await handleMerge();
  },
});

function open(newLeadId: number, duplicates: LeadDuplicate[]) {
  mergeNewLeadId.value = newLeadId;
  mergeCandidates.value = duplicates;
  // 较早（leadId 较小）的线索默认为主线索（沿用原逻辑）
  mergeMainId.value = Math.min(...duplicates.map((d) => d.leadId));
  modalApi.setState({ title: '发现重复线索' }).open();
}

defineExpose({ open });
</script>

<template>
  <Modal :fullscreen-button="false" class="w-[520px]">
    <div class="p-3">
      <p class="mb-3 text-sm text-gray-500">
        新线索与以下线索重复。选择主线索，新线索将并入主线索。
      </p>
      <ElRadioGroup v-model="mergeMainId" class="flex flex-col items-start gap-2">
        <ElRadio v-for="d in mergeCandidates" :key="d.leadId" :value="d.leadId">
          {{ d.companyName }}（{{ d.phone }}）· {{ d.reason }}
        </ElRadio>
      </ElRadioGroup>
    </div>
  </Modal>
</template>
