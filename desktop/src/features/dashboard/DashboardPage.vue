<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';
import { Button, Table, Tag, message } from 'ant-design-vue';
import type { ColumnsType } from 'ant-design-vue/es/table';
import { customersApi, docTypesApi, documentsApi, productsApi } from '@/api';
import type { DocTypeDTO, DocumentDTO } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';
import { formatMoney, statusColor, statusLabel } from '@/utils/format';

const router = useRouter();
const session = useSessionStore();

const loading = ref(false);
const recent = ref<DocumentDTO[]>([]);
const docTotal = ref(0);
const customerTotal = ref(0);
const productTotal = ref(0);
const docTypes = ref<DocTypeDTO[]>([]);

async function load(): Promise<void> {
  loading.value = true;
  try {
    const [docs, customers, products, types] = await Promise.all([
      documentsApi.list({ page: 1, page_size: 8 }),
      customersApi.list({ page: 1, page_size: 1 }),
      productsApi.list({ page: 1, page_size: 1 }),
      docTypesApi.list(true),
    ]);
    recent.value = docs.items;
    docTotal.value = docs.total;
    customerTotal.value = customers.total;
    productTotal.value = products.total;
    docTypes.value = types;
  } catch (e) {
    message.error(describeError(e));
  } finally {
    loading.value = false;
  }
}

onMounted(() => {
  void load();
});

const columns: ColumnsType = [
  { title: '单号', dataIndex: 'doc_no', width: 170 },
  { title: '单据类型', dataIndex: 'doc_type_name', width: 110 },
  { title: '标题', dataIndex: 'title', ellipsis: true },
  { title: '客户', dataIndex: 'customer_name', ellipsis: true },
  { title: '单据日期', dataIndex: 'doc_date', width: 110 },
  { title: '金额', dataIndex: 'total_amount', width: 130, align: 'right' },
  { title: '状态', dataIndex: 'status', width: 90 },
];

function openDoc(doc: DocumentDTO): void {
  if (doc.status === 'DRAFT') {
    void router.push(`/documents/${doc.id}/edit`);
  } else {
    void router.push(`/documents/${doc.id}`);
  }
}

function quickCreate(type: DocTypeDTO): void {
  void router.push({ path: '/documents/new', query: { type: type.id } });
}
</script>

<template>
  <div class="page">
    <div class="df-card welcome-card">
      <div>
        <h2>你好，{{ session.displayName || '同事' }}</h2>
        <p class="df-muted">欢迎使用 DocForge 单据坊。选客户、选商品、自动带价，开单只需几步。</p>
      </div>
      <div class="quick-actions">
        <Button v-if="session.can('document.create')" type="primary" size="large" @click="router.push('/documents/new')">＋ 新建单据</Button>
        <Button v-if="session.can('document.view')" size="large" @click="router.push('/documents')">单据列表</Button>
      </div>
    </div>

    <div class="stat-grid">
      <div class="df-card stat-card">
        <div class="stat-label">单据总数</div>
        <div class="stat-value">{{ docTotal }}</div>
        <div class="stat-hint">含草稿、已确认与已作废</div>
      </div>
      <div class="df-card stat-card">
        <div class="stat-label">客户</div>
        <div class="stat-value">{{ customerTotal }}</div>
        <div class="stat-hint">可在「客户管理」维护</div>
      </div>
      <div class="df-card stat-card">
        <div class="stat-label">商品</div>
        <div class="stat-value">{{ productTotal }}</div>
        <div class="stat-hint">单价按客户 + 商品记忆</div>
      </div>
      <div class="df-card stat-card">
        <div class="stat-label">快捷开单</div>
        <div class="quick-grid">
          <button
            v-for="t in docTypes.slice(0, 4)"
            :key="t.id"
            type="button"
            class="quick-chip"
            :disabled="!session.can('document.create')"
            @click="quickCreate(t)"
          >
            + {{ t.name }}
          </button>
          <span v-if="docTypes.length === 0" class="df-hint">暂无启用的单据类型</span>
        </div>
      </div>
    </div>

    <div class="df-card">
      <h3 class="df-card-title">最近单据</h3>
      <Table
        :columns="columns"
        :data-source="recent"
        :loading="loading"
        row-key="id"
        :pagination="false"
        size="middle"
        :custom-row="(record) => ({ onClick: () => openDoc(record as DocumentDTO), style: 'cursor:pointer' })"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'total_amount'">
            <span class="df-money">￥{{ formatMoney(record.total_amount) }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <Tag :color="statusColor(record.status)">{{ statusLabel(record.status) }}</Tag>
          </template>
        </template>
      </Table>
      <div v-if="!loading && recent.length === 0" class="df-empty">还没有单据，点击「新建单据」开始制作第一张单据。</div>
    </div>
  </div>
</template>

<style scoped>
.welcome-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  background: linear-gradient(100deg, #ffffff 55%, #eef6ff 100%);
}
.welcome-card h2 {
  margin: 0 0 6px;
  font-size: 20px;
}
.welcome-card p {
  margin: 0;
}
.quick-actions {
  display: flex;
  gap: 10px;
}
.stat-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
}
.stat-card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-height: 112px;
}
.stat-label {
  font-size: 13px;
  color: #667085;
}
.stat-value {
  font-size: 30px;
  font-weight: 800;
  color: #1c2430;
  line-height: 1.1;
}
.stat-hint {
  font-size: 12px;
  color: #98a2b3;
}
.quick-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.quick-chip {
  border: 1px solid #cfe3ff;
  background: #f0f7ff;
  color: #1660d6;
  border-radius: 8px;
  padding: 6px 12px;
  font-size: 13px;
  cursor: pointer;
  font-weight: 600;
}
.quick-chip:hover:not(:disabled) {
  background: #e0efff;
}
.quick-chip:disabled {
  opacity: 0.5;
  cursor: default;
}
@media (max-width: 1200px) {
  .stat-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
