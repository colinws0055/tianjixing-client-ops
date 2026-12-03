<script setup lang="ts">
import type { LeadStatItem } from '#/api/core/lead';

import { computed, ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import {
  ElButton,
  ElDatePicker,
  ElTable,
  ElTableColumn,
} from 'element-plus';

import { getLeadStatsApi } from '#/api/core/lead';

/** 线索转化统计弹窗（完整明细 + 日期区间筛选）；页首常驻概览卡在列表页 */
const statsRows = ref<LeadStatItem[]>([]);
const statsLoading = ref(false);
const statsRange = ref<[string, string] | null>(null);

const statsTotal = computed(() =>
  statsRows.value.reduce((sum, r) => sum + r.total, 0),
);
const statsConverted = computed(() =>
  statsRows.value.reduce((sum, r) => sum + r.converted, 0),
);
const statsRate = computed(() =>
  statsTotal.value === 0
    ? '0.0'
    : ((statsConverted.value / statsTotal.value) * 100).toFixed(1),
);

function formatRate(rate: number) {
  return `${(rate * 100).toFixed(1)}%`;
}

async function fetchStats() {
  statsLoading.value = true;
  try {
    const [startDate, endDate] = statsRange.value ?? [undefined, undefined];
    statsRows.value = await getLeadStatsApi({ startDate, endDate });
  } finally {
    statsLoading.value = false;
  }
}

const [Modal, modalApi] = useVbenModal({
  destroyOnClose: true,
  footer: false,
});

function open() {
  modalApi.setState({ title: '线索转化统计' }).open();
  void fetchStats();
}

defineExpose({ open });
</script>

<template>
  <Modal :fullscreen-button="false" class="w-[640px]">
    <div class="flex flex-col gap-4 p-3">
      <div class="flex items-center gap-2">
        <ElDatePicker
          v-model="statsRange"
          type="daterange"
          value-format="YYYY-MM-DD"
          start-placeholder="开始日期"
          end-placeholder="结束日期"
        />
        <ElButton type="primary" @click="fetchStats">查询</ElButton>
      </div>
      <div class="grid grid-cols-3 gap-3">
        <div class="rounded-md border border-border bg-card px-4 py-3">
          <div class="text-xs text-gray-500">总线索</div>
          <div class="text-xl font-semibold">{{ statsTotal }}</div>
        </div>
        <div class="rounded-md border border-border bg-card px-4 py-3">
          <div class="text-xs text-gray-500">已转化</div>
          <div class="text-xl font-semibold">{{ statsConverted }}</div>
        </div>
        <div class="rounded-md border border-border bg-card px-4 py-3">
          <div class="text-xs text-gray-500">转化率（%）</div>
          <div class="text-xl font-semibold">{{ statsRate }}</div>
        </div>
      </div>
      <ElTable v-loading="statsLoading" :data="statsRows" border>
        <ElTableColumn prop="source" label="来源渠道" />
        <ElTableColumn prop="total" label="线索数" width="100" />
        <ElTableColumn prop="converted" label="已转化" width="100" />
        <ElTableColumn label="转化率" width="120">
          <template #default="{ row }">{{ formatRate(row.rate) }}</template>
        </ElTableColumn>
      </ElTable>
    </div>
  </Modal>
</template>
