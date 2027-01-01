<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';
import { Button, Input, Modal, Popconfirm, Select, Table, message } from 'ant-design-vue';
import type { ColumnsType } from 'ant-design-vue/es/table';
import { customersApi, priceMemoryApi } from '@/api';
import type { CustomerDTO, PriceMemoryDTO } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';
import { formatDateTime } from '@/utils/format';

const router = useRouter();
const session = useSessionStore();

const loading = ref(false);
const rows = ref<PriceMemoryDTO[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const q = ref('');
const customerId = ref<string>('');
const customers = ref<CustomerDTO[]>([]);

const editOpen = ref(false);
const editing = ref<PriceMemoryDTO | null>(null);
const saving = ref(false);
const editForm = reactive({ price: '', remark: '' });
const editError = ref('');

const columns: ColumnsType = [
  { title: '客户', dataIndex: 'customer_name', ellipsis: true },
  { title: '商品', dataIndex: 'product_name', ellipsis: true },
  { title: '规格', dataIndex: 'product_spec', width: 130, ellipsis: true },
  { title: '最近单价', dataIndex: 'last_unit_price', width: 120, align: 'right' },
  { title: '最近备注', dataIndex: 'last_remark', width: 180, ellipsis: true },
  { title: '最近使用', dataIndex: 'last_used_at', width: 150 },
  { title: '来源单据', dataIndex: 'last_doc_no', width: 150 },
  { title: '操作人', dataIndex: 'updated_by_name', width: 100 },
  { title: '操作', dataIndex: 'actions', width: 150, fixed: 'right' },
];

async function load(): Promise<void> {
  loading.value = true;
  try {
    const res = await priceMemoryApi.list({ page: page.value, page_size: pageSize.value, q: q.value, customer_id: customerId.value || undefined });
    rows.value = res.items;
    total.value = res.total;
  } catch (e) {
    message.error(describeError(e));
  } finally {
    loading.value = false;
  }
}

async function loadCustomers(): Promise<void> {
  try {
    const res = await customersApi.list({ page: 1, page_size: 200 });
    customers.value = res.items;
  } catch {
    customers.value = [];
  }
}

onMounted(() => {
  void load();
  void loadCustomers();
});

function search(): void {
  page.value = 1;
  void load();
}

function onTableChange(p: { current?: number; pageSize?: number }): void {
  page.value = p.current ?? 1;
  pageSize.value = p.pageSize ?? 20;
  void load();
}

function openEdit(r: PriceMemoryDTO): void {
  editing.value = r;
  editForm.price = r.last_unit_price;
  editForm.remark = r.last_remark;
  editError.value = '';
  editOpen.value = true;
}

async function saveEdit(): Promise<void> {
  if (!editing.value) return;
  const price = Number(editForm.price);
  if (!Number.isFinite(price) || price < 0) {
    editError.value = '单价必须为不小于 0 的数字';
    return;
  }
  saving.value = true;
  try {
    await priceMemoryApi.update(editing.value.id, editForm.price.trim(), editForm.remark);
    message.success('价格备注记忆已更新');
    editOpen.value = false;
    await load();
  } catch (e) {
    editError.value = describeError(e);
  } finally {
    saving.value = false;
  }
}

async function remove(r: PriceMemoryDTO): Promise<void> {
  try {
    await priceMemoryApi.remove(r.id);
    message.success('已删除该条记忆');
    await load();
  } catch (e) {
    message.error(describeError(e));
  }
}

async function clearByCustomer(): Promise<void> {
  if (!customerId.value) {
    message.warning('请先在筛选条件中选择客户');
    return;
  }
  try {
    const res = await priceMemoryApi.clear(customerId.value);
    message.success(`已清空该客户的 ${res.deleted} 条价格记忆`);
    await load();
  } catch (e) {
    message.error(describeError(e));
  }
}
</script>

<template>
  <div class="page">
    <div class="page-heading">
      <div>
        <h2>价格备注记忆</h2>
        <div class="subtitle">保存单据时自动记住「客户 + 商品」的最近单价与行备注，下次开单自动带出。</div>
      </div>
      <Popconfirm v-if="session.can('price_memo.write')" title="确定清空所选客户的全部价格记忆？" @confirm="clearByCustomer">
        <Button danger :disabled="!customerId">按客户清空</Button>
      </Popconfirm>
    </div>

    <div class="df-card">
      <div class="df-toolbar" style="margin-bottom: 12px">
        <Input v-model:value="q" placeholder="搜索客户 / 商品 / 备注" style="width: 240px" allow-clear @press-enter="search" />
        <Select
          v-model:value="customerId"
          style="width: 220px"
          placeholder="按客户筛选"
          allow-clear
          show-search
          option-filter-prop="label"
          :options="customers.map((c) => ({ value: c.id, label: `${c.code} ${c.name}` }))"
          @change="search"
        />
        <Button @click="search">查询</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        row-key="id"
        size="middle"
        :scroll="{ x: 1280 }"
        :pagination="{ current: page, pageSize, total, showSizeChanger: true, showTotal: (t: number) => `共 ${t} 条` }"
        @change="onTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'last_unit_price'">
            <span class="df-money">￥{{ record.last_unit_price }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'last_used_at'">
            {{ formatDateTime(record.last_used_at) }}
          </template>
          <template v-else-if="column.dataIndex === 'last_doc_no'">
            <a v-if="record.last_doc_id" @click="router.push(`/documents/${record.last_doc_id}`)">{{ record.last_doc_no || '查看单据' }}</a>
            <span v-else class="df-muted">-</span>
          </template>
          <template v-else-if="column.dataIndex === 'last_remark'">
            <span>{{ record.last_remark || '-' }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'actions'">
            <template v-if="session.can('price_memo.write')">
              <Button size="small" type="link" @click="openEdit(record as PriceMemoryDTO)">编辑</Button>
              <Popconfirm title="确定删除这条价格记忆？删除后下次开单不再自动带出。" @confirm="remove(record as PriceMemoryDTO)">
                <Button size="small" type="link" danger>删除</Button>
              </Popconfirm>
            </template>
            <span v-else class="df-hint">只读</span>
          </template>
        </template>
      </Table>
    </div>

    <Modal v-model:open="editOpen" title="编辑价格备注记忆" width="460px" :confirm-loading="saving" ok-text="保存" cancel-text="取消" @ok="saveEdit">
      <div v-if="editing" class="df-hint" style="margin-bottom: 12px">{{ editing.customer_name }} × {{ editing.product_name }} {{ editing.product_spec }}</div>
      <div v-if="editError" class="form-error">{{ editError }}</div>
      <div class="df-field" style="margin-bottom: 12px">
        <label>最近单价</label>
        <Input v-model:value="editForm.price" placeholder="0.0000" />
      </div>
      <div class="df-field">
        <label>最近备注</label>
        <Input v-model:value="editForm.remark" placeholder="可为空" />
      </div>
    </Modal>
  </div>
</template>

<style scoped>
.form-error {
  background: #fdecec;
  color: #c03535;
  padding: 8px 12px;
  border-radius: 8px;
  margin-bottom: 12px;
  font-size: 13px;
}
</style>
