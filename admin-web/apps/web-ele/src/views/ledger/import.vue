<script setup lang="ts">
import type { LedgerImportKind, LedgerImportResult } from '#/api/core/ledgerImport';

import type { TabPaneName } from 'element-plus';

import { reactive, ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Download } from '@vben/icons';

import {
  ElAlert,
  ElButton,
  ElCard,
  ElMessage,
  ElTabPane,
  ElTabs,
  ElTable,
  ElTableColumn,
  ElUpload,
} from 'element-plus';

import {
  downloadLedgerTemplateApi,
  importLedgerApi,
} from '#/api/core/ledgerImport';

defineOptions({ name: 'LedgerImport' });

/**
 * 台账一次性导入（PRD F21）：三模板各自独立的下载 + 上传 + 回执。
 * 导入即新建、不查重；回执失败行为行号与原因。
 */
const TABS: { kind: LedgerImportKind; label: string; tip: string }[] = [
  {
    kind: 'customer',
    label: '客户',
    tip: '公司名与手机号必填；手机号须为 11 位大陆手机号且未被占用。',
  },
  {
    kind: 'contract',
    label: '合同',
    tip: '按「客户公司名」挂靠既有客户；金额非负，日期 YYYY-MM-DD（文本格式）。',
  },
  {
    kind: 'resource',
    label: '云资源',
    tip: '「云账号ID」须为启用中且属于该客户的账号；资源类型 ecs/domain/cert/oss。',
  },
];

/** 每个 tab 一份独立的上传与回执状态 */
type PanelState = {
  file: File | null;
  importing: boolean;
  result: LedgerImportResult | null;
};

function emptyPanel(): PanelState {
  return { file: null, importing: false, result: null };
}

const activeKind = ref<LedgerImportKind>('customer');
const panels = reactive<Record<LedgerImportKind, PanelState>>({
  contract: emptyPanel(),
  customer: emptyPanel(),
  resource: emptyPanel(),
});

/** 切换 tab 自增，作为 el-upload 的 key 强制重挂载，清掉残留文件列表 */
const uploadSeq = reactive<Record<LedgerImportKind, number>>({
  contract: 0,
  customer: 0,
  resource: 0,
});

function handleTabChange(name: string | number) {
  const kind = name as LedgerImportKind;
  activeKind.value = kind;
  uploadSeq[kind] += 1;
}

/** 模板里按 tab 取回执（函数返回非空类型，规避模板中链式非空断言的 TS 报错） */
function resultOf(kind: LedgerImportKind): LedgerImportResult {
  return panels[kind]!.result as LedgerImportResult;
}

function hasResult(kind: LedgerImportKind): boolean {
  return panels[kind]!.result !== null;
}

async function handleDownloadTemplate() {
  try {
    await downloadLedgerTemplateApi(activeKind.value);
  } catch {
    // 错误提示由请求层统一弹出
  }
}

function handleFileChange(kind: LedgerImportKind, file: { raw?: File }) {
  panels[kind]!.file = file.raw ?? null;
  panels[kind]!.result = null;
}

async function handleImport() {
  const kind = activeKind.value;
  const panel = panels[kind]!;
  if (!panel.file) {
    ElMessage.warning('请先选择 xlsx 文件');
    return;
  }
  panel.importing = true;
  try {
    panel.result = await importLedgerApi(kind, panel.file);
    ElMessage.success('导入完成（导入即新建，重复上传会产生重复数据）');
  } catch {
    // 错误提示由请求层统一弹出（表头不匹配等返回 422）
  } finally {
    panel.importing = false;
  }
}
</script>

<template>
  <Page
    title="台账导入"
    description="客户 / 合同 / 云资源三类存量台账一次性导入 · 导入即新建、不查重"
  >
    <ElAlert
      :closable="false"
      class="mb-4"
      show-icon
      title="导入即新建，重复上传会产生重复数据；失败行为行号与原因，逐行回执。"
      type="warning"
    />

    <ElCard shadow="never">
      <ElTabs
        :model-value="activeKind"
        @tab-change="(name: TabPaneName) => handleTabChange(name)"
      >
        <ElTabPane
          v-for="tab in TABS"
          :key="tab.kind"
          :label="`${tab.label}台账`"
          :name="tab.kind"
        >
          <div class="mb-3 flex flex-wrap items-center gap-2 py-2">
            <ElButton :icon="Download" @click="handleDownloadTemplate">下载模板</ElButton>
            <span class="text-xs text-gray-400">{{ tab.tip }}</span>
          </div>
          <ElUpload
            :key="uploadSeq[tab.kind]"
            drag
            :auto-upload="false"
            :limit="1"
            accept=".xlsx"
            class="w-full"
            :on-change="(file: { raw?: File }) => handleFileChange(tab.kind, file)"
            :on-remove="() => (panels[tab.kind]!.file = null)"
          >
            <div class="flex flex-col items-center gap-1 py-2 text-gray-400">
              <el-icon :size="36"><Download class="rotate-180" /></el-icon>
              <div class="text-sm">拖拽 xlsx 文件到此处，或点击选择</div>
            </div>
          </ElUpload>
          <div class="mt-3 flex justify-end">
            <ElButton
              type="primary"
              :loading="panels[tab.kind]!.importing"
              @click="handleImport"
            >
              开始导入
            </ElButton>
          </div>

          <div v-if="hasResult(tab.kind)" class="mt-4">
            <div class="mb-2 flex gap-4 text-sm">
              <span>总行数：{{ resultOf(tab.kind).total }}</span>
              <span class="text-green-600">成功：{{ resultOf(tab.kind).success }}</span>
              <span class="text-red-500">失败：{{ resultOf(tab.kind).failed }}</span>
            </div>
            <template v-if="resultOf(tab.kind).errors.length > 0">
              <div class="mb-1 font-semibold">失败明细</div>
              <ElTable
                :data="resultOf(tab.kind).errors"
                border
                size="small"
              >
                <ElTableColumn prop="row" label="行号" width="80" />
                <ElTableColumn prop="reason" label="失败原因" />
              </ElTable>
            </template>
          </div>
        </ElTabPane>
      </ElTabs>
    </ElCard>
  </Page>
</template>
