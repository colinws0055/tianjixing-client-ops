<script setup lang="ts">
/**
 * 状态列统一彩色徽标（列表页状态字段共用）。
 * tone 决定配色：primary 蓝 / success 绿 / warning 橙 / danger 红 / info 灰，
 * 全局后台各列表的状态语义在此集中映射，保持一致的颜色语言。
 */
withDefaults(
  defineProps<{
    text: string;
    tone?: 'danger' | 'info' | 'primary' | 'success' | 'warning';
  }>(),
  { tone: 'info' },
);
</script>

<template>
  <span class="status-cell" :data-tone="tone">{{ text }}</span>
</template>

<style scoped>
.status-cell {
  display: inline-flex;
  align-items: center;
  padding: 1px 8px;
  border-radius: 4px;
  font-size: 12px;
  line-height: 20px;
  white-space: nowrap;
}

/* 浅底深字，明暗主题下均可读（与 Element Plus 徽标色系一致的自绘样式） */
.status-cell[data-tone='primary'] {
  color: hsl(212 100% 40%);
  background: hsl(212 100% 45% / 12%);
}

.status-cell[data-tone='success'] {
  color: hsl(140 84% 30%);
  background: hsl(140 84% 40% / 14%);
}

.status-cell[data-tone='warning'] {
  color: hsl(28 92% 38%);
  background: hsl(28 92% 45% / 14%);
}

.status-cell[data-tone='danger'] {
  color: hsl(0 72% 44%);
  background: hsl(0 72% 48% / 12%);
}

.status-cell[data-tone='info'] {
  color: hsl(220 9% 42%);
  background: hsl(220 9% 40% / 12%);
}
</style>
