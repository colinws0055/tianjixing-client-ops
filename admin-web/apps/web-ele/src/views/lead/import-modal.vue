<script setup lang="ts">
import type { ImportResult } from '#/api/core/lead';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';
import { Download } from '@vben/icons';

import {
  ElButton,
  ElMessage,
  ElMessageBox,
  ElTable,
  ElTableColumn,
  ElUpload,
} from 'element-plus';

import {
  downloadLeadImportTemplateApi,
  importLeadApi,
  mergeLeadApi,
} from '#/api/core/lead';

/** Excel 导入弹窗：模板下载 + 上传 + 回执（失败/重复明细含一键并入） */
const emits = defineEmits<{ imported: [] }>();

const importFile = ref<File | null>(null);
const importing = ref(false);
const importResult = ref<ImportResult | null>(null);
/** 每次打开自增，强制重挂载 el-upload 清掉残留文件列表 */
const uploadSeq = ref(0);

async function handleDownloadTemplate() {
  try {
    await downloadLeadImportTemplateApi();
  } catch {
    // 错误提示由请求层统一弹出
  }
}

function handleFileChange(file: { raw?: File }) {
  importFile.value = file.raw ?? null;
  importResult.value = null;
}

async function handleImport() {
  if (!importFile.value) {
    ElMessage.warning('请先选择 xlsx 文件');
    return;
  }
  importing.value = true;
  try {
    importResult.value = await importLeadApi(importFile.value);
    ElMessage.success('导入完成');
    emits('imported');
  } catch {
    // 错误提示由请求层统一弹出
  } finally {
    importing.value = false;
  }
}

/**
 * 一键并入：row.leadId 为较早的已有线索（主），row.dupLeadId 为本批新入库行（被并入）
 */
async function handleImportMerge(row: ImportResult['duplicates'][number]) {
  await ElMessageBox.confirm(
    `将「新导入：${row.companyName}」并入「已有：${row.companyName}」，保留跟进记录，确认？`,
    '提示',
    { type: 'warning' },
  );
  try {
    await mergeLeadApi(row.leadId, row.dupLeadId);
    ElMessage.success('合并成功');
    emits('imported');
  } catch {
    // 错误提示由请求层统一弹出
  }
}

const [Modal, modalApi] = useVbenModal({
  destroyOnClose: true,
  footer: false,
});

function open() {
  importFile.value = null;
  importResult.value = null;
  uploadSeq.value += 1;
  modalApi.setState({ title: '导入线索' }).open();
}

defineExpose({ open });
</script>

<template>
  <Modal :fullscreen-button="false" class="w-[640px]">
    <div class="flex flex-col gap-3 p-3">
      <p class="text-sm">
        请先
        <a class="cursor-pointer text-blue-500" @click="handleDownloadTemplate">
          下载导入模板
        </a>
        ，按模板填写后上传 xlsx 文件。
      </p>
      <ElUpload
        :key="uploadSeq"
        drag
        :auto-upload="false"
        :limit="1"
        accept=".xlsx"
        class="w-full"
        :on-change="handleFileChange"
        :on-remove="() => (importFile = null)"
      >
        <div class="flex flex-col items-center gap-1 py-2 text-gray-400">
          <el-icon :size="36"><Download class="rotate-180" /></el-icon>
          <div class="text-sm">拖拽 xlsx 文件到此处，或点击选择</div>
        </div>
      </ElUpload>
      <div class="flex justify-end">
        <ElButton type="primary" :loading="importing" @click="handleImport">
          开始导入
        </ElButton>
      </div>

      <div v-if="importResult">
        <div class="mb-2 flex gap-4 text-sm">
          <span>总行数：{{ importResult.total }}</span>
          <span class="text-green-600">成功：{{ importResult.success }}</span>
          <span class="text-red-500">失败：{{ importResult.failed }}</span>
        </div>
        <div v-if="importResult.errors.length > 0" class="mb-4">
          <div class="mb-1 font-semibold">失败明细</div>
          <ElTable :data="importResult.errors" border size="small">
            <ElTableColumn prop="row" label="行号" width="80" />
            <ElTableColumn prop="reason" label="失败原因" />
          </ElTable>
        </div>
        <div v-if="importResult.duplicates.length > 0">
          <div class="mb-1 font-semibold">重复明细（与已有或本批线索重复，已入库）</div>
          <ElTable :data="importResult.duplicates" border size="small">
            <ElTableColumn prop="row" label="行号" width="80" />
            <ElTableColumn prop="companyName" label="命中公司名" />
            <ElTableColumn prop="phone" label="命中手机号" />
            <ElTableColumn prop="reason" label="原因" />
            <ElTableColumn label="操作" width="110">
              <template #default="{ row }">
                <ElButton link type="primary" @click="handleImportMerge(row)">
                  一键并入
                </ElButton>
              </template>
            </ElTableColumn>
          </ElTable>
        </div>
      </div>
    </div>
  </Modal>
</template>
