<script setup lang="ts">
import type { ContactItem, TimelineItem } from '#/api/core/customer';

import { ref } from 'vue';

import { useVbenDrawer } from '@vben/common-ui';

import { ElButton, ElMessage, ElMessageBox } from 'element-plus';

import {
  deleteContactApi,
  getContactPageApi,
  getTimelinePageApi,
} from '#/api/core/customer';

import ContactFormModal from './contact-modal.vue';

/**
 * 客户详情抽屉：联系人子表 + 操作时间线。
 * useVbenDrawer 提供主题化遮罩/头部/内容区，联系人增改走子 ContactFormModal。
 */
const emits = defineEmits<{ changed: [] }>();

const customerId = ref(0);
const contacts = ref<ContactItem[]>([]);
const timeline = ref<TimelineItem[]>([]);
const loading = ref(false);

const contactModal = ref<InstanceType<typeof ContactFormModal>>();

async function loadDetail() {
  if (!customerId.value) return;
  loading.value = true;
  try {
    const [contactRes, timelineRes] = await Promise.all([
      getContactPageApi(customerId.value),
      getTimelinePageApi(customerId.value),
    ]);
    contacts.value = contactRes.list ?? [];
    timeline.value = timelineRes.list ?? [];
  } finally {
    loading.value = false;
  }
}

/** RFC3339 时间统一展示：YYYY-MM-DD HH:mm */
function formatDateTime(value: null | string) {
  return value ? value.replace('T', ' ').slice(0, 16) : '-';
}

function openContactCreate() {
  contactModal.value?.openCreate(customerId.value);
}

function openContactEdit(row: ContactItem) {
  contactModal.value?.openEdit(row);
}

async function handleContactDelete(row: ContactItem) {
  await ElMessageBox.confirm(`确认删除联系人「${row.contactName}」？`, '提示', {
    type: 'warning',
  });
  await deleteContactApi(row.contactId);
  ElMessage.success('删除成功');
  await loadDetail();
  emits('changed');
}

function handleContactSaved() {
  loadDetail();
  emits('changed');
}

const [Drawer, drawerApi] = useVbenDrawer({
  class: 'w-[560px] max-w-[90vw]',
  async onOpenChange(isOpen: boolean) {
    if (isOpen) {
      await loadDetail();
    }
  },
});

function open(id: number, companyName: string) {
  customerId.value = id;
  drawerApi.setState({ title: companyName || '客户详情' }).open();
}

defineExpose({ open });
</script>

<template>
  <Drawer :close-on-click-modal="true" title="客户详情">
    <div v-loading="loading" class="flex flex-col gap-6 px-2 pb-4">
      <div>
        <div class="mb-2 flex items-center justify-between">
          <span class="font-semibold">联系人</span>
          <ElButton type="primary" size="small" @click="openContactCreate">
            新增联系人
          </ElButton>
        </div>
        <el-table :data="contacts" border size="small">
          <el-table-column prop="contactName" label="姓名" />
          <el-table-column prop="phone" label="手机号" />
          <el-table-column label="操作" width="120">
            <template #default="{ row }">
              <ElButton link type="primary" @click="openContactEdit(row)">编辑</ElButton>
              <ElButton link type="danger" @click="handleContactDelete(row)">删除</ElButton>
            </template>
          </el-table-column>
          <template #empty>
            <el-empty :image-size="60" description="暂无联系人，点击右上角新增" />
          </template>
        </el-table>
      </div>

      <div>
        <div class="mb-2 font-semibold">时间线</div>
        <el-timeline v-if="timeline.length > 0">
          <el-timeline-item
            v-for="item in timeline"
            :key="item.id"
            :timestamp="formatDateTime(item.createdAt)"
          >
            {{ item.event }}
          </el-timeline-item>
        </el-timeline>
        <div v-else class="text-sm text-gray-400">暂无时间线记录</div>
      </div>
    </div>

    <ContactFormModal ref="contactModal" @saved="handleContactSaved" />
  </Drawer>
</template>
