<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Button, Input, Select, Table, Tag, message } from 'ant-design-vue';
import type { ColumnsType } from 'ant-design-vue/es/table';
import { customersApi, docTypesApi, documentsApi } from '@/api';
import type { CustomerDTO, DocTypeDTO, DocumentDTO } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';
import { formatMoney, statusColor, statusLabel } from '@/utils/format';

const router = useRouter();
const route = useRoute();
const session = useSessionStore();

const loading = ref(false);
const rows = ref<DocumentDTO[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const docTypeId = ref('');
const status = ref('');
const customerId = ref<string>('');
const dateFrom = ref('');
const dateTo = ref('');
const q = ref('');

const docTypes = ref<DocTypeDTO[]>([]);
const customers = ref<CustomerDTO[]>([]);

const columns: ColumnsType = [
  { title: '单号', dataIndex: 'doc_no', width: 175 },
  { title: '单据类型', dataIndex: 'doc_type_name', width: 100 },
  { title: '标题', dataIndex: 'title', ellipsis: true },
  { title: '客户', dataIndex: 'customer_name', ellipsis: true },
  { title: '单据日期', dataIndex: 'doc_date', width: 108 },
  { title: '金额', dataIndex: 'total_amount', width: 140, align: 'right' },
  { title: '状态', dataIndex: 'status', width: 90 },
  { title: '操作', dataIndex: 'actions', width: 150, fixed: 'right' },
];

async function load(): Promise<void> {
  loading.value = true;
  try {
    const res = await documentsApi.list({
      page: page.value,
      page_size: pageSize.value,
      doc_type_id: docTypeId.value || undefined,
      status: status.value || undefined,
      customer_id: customerId.value || undefined,
      date_from: dateFrom.value || undefined,
      date_to: dateTo.value || undefined,
      q: q.value || undefined,
    });
    rows.value = res.items;
    total.value = res.total;
  } catch (e) {
    message.error(describeError(e));
  } finally {
    loading.value = false;
  }
}

async function loadRefs(): Promise<void> {
  try {
    const [types, custs] = await Promise.all([docTypesApi.list(), customersApi.list({ page: 1, page_size: 200 })]);
    docTypes.value = types;
    customers.value = custs.items;
  } catch {
    // non-fatal
  }
}

onMounted(() => {
  if (typeof route.query.customer_id === 'string') customerId.value = route.query.customer_id;
  if (typeof route.query.status === 'string') status.value = route.query.status;
  if (typeof route.query.doc_type_id === 'string') docTypeId.value = route.query.doc_type_id;
  void loadRefs();
  void load();
});

function search(): void {
  page.value = 1;
  void load();
}

function resetFilters(): void {
  docTypeId.value = '';
  status.value = '';
  customerId.value = '';
  dateFrom.value = '';
  dateTo.value = '';
  q.value = '';
  search();
}

function onTableChange(p: { current?: number; pageSize?: number }): void {
  page.value = p.current ?? 1;
  pageSize.value = p.pageSize ?? 20;
  void load();
}

function openDoc(d: DocumentDTO): void {
  if (d.status === 'DRAFT') {
    void router.push(`/documents/${d.id}/edit`);
  } else {
    void router.push(`/documents/${d.id}`);
  }
}
</script>

<template>
  <div class="page">
    <div class="page-heading">
      <div>
        <h2>单据列表</h2>
        <div class="subtitle">查看与管理所有单据；草稿可继续编辑，已确认单据锁定内容并可打印归档。</div>
      </div>
      <Button v-if="session.can('document.create')" type="primary" @click="router.push('/documents/new')">＋ 新建单据</Button>
    </div>

    <div class="df-card">
      <div class="df-toolbar" style="margin-bottom: 12px">
        <Input v-model:value="q" placeholder="单号 / 标题 / 客户名称" style="width: 220px" allow-clear @press-enter="search" />
        <Select v-model:value="docTypeId" placeholder="单据类型" style="width: 140px" allow-clear :options="docTypes.map((t) => ({ value: t.id, label: t.name }))" @change="search" />
        <Select
          v-model:value="status"
          placeholder="状态"
          style="width: 120px"
          allow-clear
          :options="[{ value: 'DRAFT', label: '草稿' }, { value: 'CONFIRMED', label: '已确认' }, { value: 'VOID', label: '已作废' }]"
          @change="search"
        />
        <Select
          v-model:value="customerId"
          placeholder="客户"
          style="width: 200px"
          allow-clear
          show-search
          option-filter-prop="label"
          :options="customers.map((c) => ({ value: c.id, label: `${c.code} ${c.name}` }))"
          @change="search"
        />
        <Input v-model:value="dateFrom" type="date" style="width: 140px" @change="search" />
        <span class="df-muted">至</span>
        <Input v-model:value="dateTo" type="date" style="width: 140px" @change="search" />
        <Button @click="search">查询</Button>
        <Button @click="resetFilters">重置</Button>
      </div>

      <Table
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        row-key="id"
        size="middle"
        :scroll="{ x: 1100 }"
        :pagination="{ current: page, pageSize, total, showSizeChanger: true, showTotal: (t: number) => `共 ${t} 条` }"
        @change="onTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'doc_no'">
            <a @click="openDoc(record as DocumentDTO)">{{ record.doc_no }}</a>
          </template>
          <template v-else-if="column.dataIndex === 'total_amount'">
            <span class="df-money">￥{{ formatMoney(record.total_amount) }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <Tag :color="statusColor(record.status)">{{ statusLabel(record.status) }}</Tag>
          </template>
          <template v-else-if="column.dataIndex === 'actions'">
            <Button size="small" type="link" @click="openDoc(record as DocumentDTO)">
              {{ record.status === 'DRAFT' && session.can('document.edit') ? '编辑' : '查看' }}
            </Button>
          </template>
        </template>
      </Table>
    </div>
  </div>
</template>
