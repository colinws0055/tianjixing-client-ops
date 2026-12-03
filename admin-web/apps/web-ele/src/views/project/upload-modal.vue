<script setup lang="ts">
import type { ChecklistRow } from '#/api/core/project';

import { ref } from 'vue';

import { useVbenModal } from '@vben/common-ui';

import { ElMessage, ElUpload } from 'element-plus';
import { Download } from '@vben/icons';

import { uploadChecklistItemFileApi } from '#/api/core/checklist';

/** 清单项内部代录上传弹窗（项目详情抽屉内） */
const emits = defineEmits<{ uploaded: [] }>();

const uploadItem = ref<ChecklistRow | null>(null);
const uploadFile = ref<File | null>(null);
const uploading = ref(false);
/** 每次打开自增，作为 el-upload 的 key 强制重挂载，清掉上次残留的文件列表 */
const uploadSeq = ref(0);

function handleUploadChange(file: { raw?: File }) {
  uploadFile.value = file.raw ?? null;
}

async function handleUploadSubmit() {
  if (!uploadItem.value) return;
  if (!uploadFile.value) {
    ElMessage.warning('请先选择文件');
    return;
  }
  uploading.value = true;
  try {
    await uploadChecklistItemFileApi(uploadItem.value.id, uploadFile.value);
    ElMessage.success('上传成功，清单项已置「已收集」');
    modalApi.close();
    emits('uploaded');
  } catch {
    // 错误提示由请求层统一弹出
  } finally {
    uploading.value = false;
  }
}

const [Modal, modalApi] = useVbenModal({
  destroyOnClose: true,
  async onConfirm() {
    await handleUploadSubmit();
  },
});

function open(row: ChecklistRow) {
  uploadItem.value = row;
  uploadFile.value = null;
  uploadSeq.value += 1;
  modalApi.setState({ title: `代录上传：${row.itemName}` }).open();
}

defineExpose({ open });
</script>

<template>
  <Modal
    :fullscreen-button="false"
    class="w-[480px]"
    confirm-text="上传"
    :confirm-loading="uploading"
  >
    <div class="p-2">
      <p class="mb-3 text-sm text-gray-500">
        上传资料将归档到该清单项并置为「已收集」；支持
        jpg/jpeg/png/pdf/zip/docx，单个文件不超过 20MB。
      </p>
      <ElUpload
        :key="uploadSeq"
        drag
        :auto-upload="false"
        :limit="1"
        accept=".jpg,.jpeg,.png,.pdf,.zip,.docx"
        class="w-full"
        :on-change="handleUploadChange"
        :on-remove="() => (uploadFile = null)"
      >
        <div class="flex flex-col items-center gap-1 py-2 text-gray-400">
          <el-icon :size="36"><Download class="rotate-180" /></el-icon>
          <div class="text-sm">拖拽文件到此处，或点击选择</div>
        </div>
      </ElUpload>
    </div>
  </Modal>
</template>
