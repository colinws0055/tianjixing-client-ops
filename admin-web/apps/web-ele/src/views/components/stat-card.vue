<script setup lang="ts">
/**
 * 页首统计卡（对应原型 stat-card）：彩色图标 + 数值 + 标签 + 脚注。
 * 供线索来源统计、工单状态统计等页首概览行复用。
 */
import { computed } from 'vue';

import { EllipsisText } from '@vben/common-ui';

const props = withDefaults(
  defineProps<{
    /** 数值 */
    value: number | string;
    /** 标签（数值含义） */
    label: string;
    /** 脚注说明（如“转化 3 条 · 转化率 25%”），可空 */
    foot?: string;
    /** 图标组件（lucide，如 @vben/icons 的 Plus） */
    icon?: unknown;
    /** 色调：blue|green|orange|red|purple|cyan，对应原型 tone-* */
    tone?: 'blue' | 'cyan' | 'green' | 'orange' | 'purple' | 'red';
    /** 数值后缀单位（如 “条”），弱化展示 */
    unit?: string;
  }>(),
  { tone: 'blue' },
);

const toneClass = computed(() => `stat-tone-${props.tone}`);
</script>

<template>
  <div class="stat-card flex items-center gap-3 rounded-lg border border-border bg-card px-4 py-3">
    <div
      v-if="icon"
      :class="toneClass"
      class="flex size-10 shrink-0 items-center justify-center rounded-md"
    >
      <component :is="icon" class="size-5" />
    </div>
    <div class="min-w-0 flex-1">
      <div class="text-xl leading-tight font-bold tabular-nums">
        {{ value }}
        <span v-if="unit" class="text-xs font-normal text-gray-400">{{ unit }}</span>
      </div>
      <EllipsisText :line="1" class="text-[13px] text-gray-500">{{ label }}</EllipsisText>
      <div v-if="foot" class="mt-0.5 truncate text-xs text-gray-400">{{ foot }}</div>
    </div>
  </div>
</template>

<style scoped>
/* 色调：浅底深字（取原型 tone-* 令牌的浅色底 + 主色字），自动适配明暗主题难度高，
   这里用半透明主色底 + 高亮前景，两种主题下均可读 */
.stat-tone-blue { color: hsl(212 100% 45%); background: hsl(212 100% 45% / 10%); }
.stat-tone-green { color: hsl(140 84% 34%); background: hsl(140 84% 34% / 10%); }
.stat-tone-orange { color: hsl(28 92% 42%); background: hsl(28 92% 42% / 10%); }
.stat-tone-red { color: hsl(0 72% 45%); background: hsl(0 72% 45% / 10%); }
.stat-tone-purple { color: hsl(262 80% 50%); background: hsl(262 80% 50% / 10%); }
.stat-tone-cyan { color: hsl(180 90% 30%); background: hsl(180 90% 30% / 10%); }
</style>
