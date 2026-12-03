<script setup lang="ts">
import type { LeadFollowUpItem, LeadItem } from '#/api/core/lead';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import {
  ElButton,
  ElMessage,
  ElTimeline,
  ElTimelineItem,
  ElInput,
} from 'element-plus';

import {
  addLeadFollowUpApi,
  getLeadFollowUpsApi,
} from '#/api/core/lead';

/** 线索跟进记录弹窗：只读时间线 + 追加跟进（提交后不可修改） */
const emits = defineEmits<{ saved: [] }>();

const followUpLead = ref<LeadItem | null>(null);
const followUpList = ref<LeadFollowUpItem[]>([]);
const followUpLoading = ref(false);
const followUpContent = ref('');
const submitting = ref(false);

/** RFC3339 时间统一展示：YYYY-MM-DD HH:mm */
function formatDateTime(value: null | string) {
  return value ? value.replace('T', ' ').slice(0, 16) : '-';
}

async function fetchFollowUps(leadId: number) {
  followUpLoading.value = true;
  try {
    followUpList.value = await getLeadFollowUpsApi(leadId);
  } catch {
    followUpList.value = [];
  } finally {
    followUpLoading.value = false;
  }
}

async function handleFollowUp() {
  if (!followUpLead.value) return;
  if (!followUpContent.value.trim()) {
    ElMessage.warning('跟进内容不能为空');
    return;
  }
  submitting.value = true;
  try {
    await addLeadFollowUpApi(followUpLead.value.leadId, followUpContent.value);
    ElMessage.success('跟进记录已添加');
    followUpContent.value = '';
    await fetchFollowUps(followUpLead.value.leadId);
    emits('saved');
  } catch {
    // 错误提示由请求层统一弹出
  } finally {
    submitting.value = false;
  }
}

const [Modal, modalApi] = useVbenModal({
  destroyOnClose: true,
  footer: false,
});

function open(row: LeadItem) {
  followUpLead.value = row;
  followUpContent.value = '';
  followUpList.value = [];
  modalApi.setState({ title: `跟进记录 · ${row.companyName}` }).open();
  void fetchFollowUps(row.leadId);
}

defineExpose({ open });
</script>

<template>
  <Modal :fullscreen-button="false" class="w-[520px]">
    <div v-loading="followUpLoading" class="flex flex-col gap-4 p-3">
      <div>
        <div class="mb-2 font-semibold">历史跟进</div>
        <ElTimeline v-if="followUpList.length > 0" class="px-1">
          <ElTimelineItem
            v-for="item in followUpList"
            :key="item.followUpId"
            :timestamp="formatDateTime(item.createdAt)"
          >
            {{ item.content }}
          </ElTimelineItem>
        </ElTimeline>
        <div v-else class="text-sm text-gray-400">暂无跟进记录</div>
      </div>

      <div>
        <div class="mb-2 font-semibold">添加跟进</div>
        <ElInput
          v-model="followUpContent"
          type="textarea"
          :rows="4"
          maxlength="1000"
          show-word-limit
          placeholder="记录本次跟进情况（提交后不可修改）"
        />
        <div class="mt-3 flex justify-end">
          <ElButton
            type="primary"
            :loading="submitting"
            :disabled="!followUpContent.trim()"
            @click="handleFollowUp"
          >
            提交
          </ElButton>
        </div>
      </div>
    </div>
  </Modal>
</template>
