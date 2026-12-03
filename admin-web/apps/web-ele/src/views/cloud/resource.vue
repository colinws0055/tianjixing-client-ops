<script setup lang="ts">
import type { VbenFormProps } from '#/adapter/form';
import type { VxeTableGridColumns } from '#/adapter/vxe-table';

import type { CloudResourceItem } from '#/api/core/cloudResource';

import { ref } from 'vue';

import { Page } from '@vben/common-ui';

import { ElButton, ElInputNumber, ElMessage } from 'element-plus';

import { useVbenVxeGrid } from '#/adapter/vxe-table';
import { getCustomerPageApi } from '#/api/core/customer';
import {
  getCloudResourcePageApi,
  setCloudResourcePriceApi,
} from '#/api/core/cloudResource';

import { StatusCell } from '#/views/components';

defineOptions({ name: 'CloudResource' });

/** 资源类型取值域，与后端 provider.Type* 常量一致 */
const TYPE_OPTIONS = [
  { label: 'ECS 实例', value: 'ecs' },
  { label: '域名', value: 'domain' },
  { label: 'SSL 证书', value: 'cert' },
  { label: 'OSS', value: 'oss' },
];

const customers = ref<Awaited<ReturnType<typeof getCustomerPageApi>>['list']>([]);

async function fetchCustomers() {
  const res = await getCustomerPageApi({ pageIndex: 1, pageSize: 1000 });
  customers.value = res.list ?? [];
}

function typeLabel(type: string) {
  return TYPE_OPTIONS.find((o) => o.value === type)?.label ?? type;
}

/** RFC3339 时间取日期部分展示 */
function formatDate(value: null | string) {
  return value ? value.slice(0, 10) : '-';
}

function formatMoney(value: number) {
  return value.toFixed(2);
}

/** 距到期剩余天数（负数=已过期；null=未设置到期） */
function daysUntil(value: null | string): number | null {
  if (!value) return null;
  const diff = new Date(value).getTime() - Date.now();
  return Math.ceil(diff / 86_400_000);
}

/** 剩余天数文案 */
function daysText(value: null | string) {
  const days = daysUntil(value);
  if (days === null) return '-';
  if (days < 0) return `已过期 ${-days} 天`;
  return `${days} 天`;
}

/** 到期临期色阶：已过期=红、≤30天=橙、≤90天=黄、其他=灰 */
function expireTone(value: null | string): 'danger' | 'info' | 'warning' {
  const days = daysUntil(value);
  if (days === null) return 'info';
  if (days < 0) return 'danger';
  if (days <= 30) return 'warning';
  return 'info';
}

const formOptions: VbenFormProps = {
  collapsed: false,
  schema: [
    {
      component: 'Select',
      componentProps: {
        allowClear: true,
        options: TYPE_OPTIONS,
        placeholder: '资源类型',
      },
      fieldName: 'type',
      label: '资源类型',
    },
    {
      component: 'ApiSelect',
      componentProps: {
        allowClear: true,
        api: async () => {
          const res = await getCustomerPageApi({ pageIndex: 1, pageSize: 1000 });
          return (res.list ?? []).map((c) => ({
            label: c.companyName,
            value: c.customerId,
          }));
        },
        placeholder: '请选择客户',
      },
      fieldName: 'customerId',
      label: '客户',
    },
  ],
  submitOnChange: false,
};

const columns: VxeTableGridColumns<CloudResourceItem> = [
  { field: 'name', title: '名称', minWidth: 140 },
  {
    field: 'type',
    formatter: ({ cellValue }) => typeLabel(cellValue),
    title: '类型',
    width: 100,
  },
  { field: 'instanceId', title: '实例 ID', minWidth: 140 },
  { field: 'region', title: '地域', width: 100 },
  { field: 'spec', title: '规格', minWidth: 100 },
  {
    field: 'expireAt',
    slots: { default: 'expire-cell' },
    title: '到期时间',
    width: 120,
  },
  {
    field: 'remainDays',
    slots: { default: 'remain-days' },
    title: '剩余天数',
    width: 110,
  },
  {
    align: 'right',
    field: 'costPrice',
    formatter: ({ cellValue }) => formatMoney(cellValue),
    title: '成本价（元）',
    width: 120,
  },
  {
    field: 'salePrice',
    slots: { default: 'sale-price' },
    title: '售价（元）',
    width: 150,
  },
  {
    align: 'right',
    field: 'margin',
    formatter: ({ cellValue }) => formatMoney(cellValue),
    title: '差价（元）',
    width: 110,
  },
  {
    field: 'operation',
    fixed: 'right',
    slots: { default: 'row-operations' },
    title: '操作',
    width: 170,
  },
];

const [Grid, gridApi] = useVbenVxeGrid({
  formOptions,
  gridOptions: {
    columns,
    height: 'auto',
    pagerConfig: { pageSize: 10, pageSizes: [10, 20, 50] },
    proxyConfig: {
      ajax: {
        query: async (
          { page }: { page: { currentPage: number; pageSize: number } },
          formValues: Record<string, any>,
        ) => {
          const res = await getCloudResourcePageApi({
            pageIndex: page.currentPage,
            pageSize: page.pageSize,
            type: formValues.type || undefined,
            customerId: formValues.customerId || undefined,
          });
          return { items: res.list ?? [], total: res.count ?? 0 };
        },
      },
    },
    rowConfig: { keyField: 'id' },
    toolbarConfig: { search: true },
  },
});

// ---- 售价行内编辑（沿用原页面的行级编辑态切换） ----
const editingId = ref<number | undefined>(undefined);
const editingPrice = ref(0);
const priceSaving = ref(false);

function startEdit(row: CloudResourceItem) {
  editingId.value = row.id;
  editingPrice.value = row.salePrice;
}

function cancelEdit() {
  editingId.value = undefined;
  editingPrice.value = 0;
}

async function savePrice(row: CloudResourceItem) {
  if (editingPrice.value < 0) {
    ElMessage.warning('售价不能为负数');
    return;
  }
  priceSaving.value = true;
  try {
    // 回执为更新后的资源行（差价按新售价算），刷新列表直接覆盖
    await setCloudResourcePriceApi(row.id, editingPrice.value);
    ElMessage.success('售价已更新');
    cancelEdit();
    await gridApi.query();
  } catch {
    // 错误提示由请求层统一弹出
  } finally {
    priceSaving.value = false;
  }
}

/** 深链新开跳转控制台（deepLink 可能为空串，此时按钮禁用） */
function openDeepLink(row: CloudResourceItem) {
  if (row.deepLink) {
    window.open(row.deepLink, '_blank', 'noopener');
  }
}

void fetchCustomers();
</script>

<template>
  <Page
    auto-content-height
    title="云资源"
    description="阿里云资源同步台账 · 成本价为内部数据，仅此页可见"
  >
    <Grid>
      <template #expire-cell="{ row }">
        <StatusCell
          :text="formatDate((row as CloudResourceItem).expireAt)"
          :tone="expireTone((row as CloudResourceItem).expireAt)"
        />
      </template>
      <template #remain-days="{ row }">
        <StatusCell
          :text="daysText((row as CloudResourceItem).expireAt)"
          :tone="expireTone((row as CloudResourceItem).expireAt)"
        />
      </template>
      <template #sale-price="{ row }">
        <template v-if="editingId === (row as CloudResourceItem).id">
          <ElInputNumber
            v-model="editingPrice"
            :controls="false"
            :min="0"
            :precision="2"
            size="small"
            class="w-28"
          />
        </template>
        <span v-else class="float-right">
          {{ formatMoney((row as CloudResourceItem).salePrice) }}
        </span>
      </template>
      <template #row-operations="{ row }">
        <template v-if="editingId === (row as CloudResourceItem).id">
          <ElButton
            link
            :loading="priceSaving"
            type="primary"
            @click="savePrice(row as CloudResourceItem)"
          >
            保存
          </ElButton>
          <ElButton link @click="cancelEdit">取消</ElButton>
        </template>
        <template v-else>
          <ElButton
            link
            :disabled="!(row as CloudResourceItem).deepLink"
            type="primary"
            @click="openDeepLink(row as CloudResourceItem)"
          >
            跳转控制台
          </ElButton>
          <ElButton
            link
            type="primary"
            @click="startEdit(row as CloudResourceItem)"
          >
            改售价
          </ElButton>
        </template>
      </template>
    </Grid>
  </Page>
</template>
