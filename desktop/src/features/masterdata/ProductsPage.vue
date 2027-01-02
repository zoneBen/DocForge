<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue';
import { Button, Input, Select, Table, Modal, Switch, Popconfirm, message, Tag } from 'ant-design-vue';
import type { ColumnsType } from 'ant-design-vue/es/table';
import { productsApi } from '@/api';
import type { ProductDTO } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';

const session = useSessionStore();

const loading = ref(false);
const rows = ref<ProductDTO[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const q = ref('');
const enabledFilter = ref('');

const modalOpen = ref(false);
const editing = ref<ProductDTO | null>(null);
const saving = ref(false);
const formError = ref('');
const form = reactive({ code: '', name: '', spec: '', unit: '件', barcode: '', category: '', remark: '', enabled: true });

const columns: ColumnsType = [
  { title: '编码', dataIndex: 'code', width: 110 },
  { title: '商品名称', dataIndex: 'name', ellipsis: true },
  { title: '规格', dataIndex: 'spec', width: 150, ellipsis: true },
  { title: '单位', dataIndex: 'unit', width: 70 },
  { title: '条码', dataIndex: 'barcode', width: 140 },
  { title: '分类', dataIndex: 'category', width: 100 },
  { title: '状态', dataIndex: 'enabled', width: 80 },
  { title: '操作', dataIndex: 'actions', width: 190, fixed: 'right' },
];

async function load(): Promise<void> {
  loading.value = true;
  try {
    const res = await productsApi.list({ page: page.value, page_size: pageSize.value, q: q.value, enabled: enabledFilter.value || undefined });
    rows.value = res.items;
    total.value = res.total;
  } catch (e) {
    message.error(describeError(e));
  } finally {
    loading.value = false;
  }
}

onMounted(load);

function search(): void {
  page.value = 1;
  void load();
}

function onTableChange(p: { current?: number; pageSize?: number }): void {
  page.value = p.current ?? 1;
  pageSize.value = p.pageSize ?? 20;
  void load();
}

function openCreate(): void {
  editing.value = null;
  formError.value = '';
  Object.assign(form, { code: '', name: '', spec: '', unit: '件', barcode: '', category: '', remark: '', enabled: true });
  modalOpen.value = true;
}

function openEdit(p: ProductDTO): void {
  editing.value = p;
  formError.value = '';
  Object.assign(form, { code: p.code, name: p.name, spec: p.spec, unit: p.unit, barcode: p.barcode, category: p.category, remark: p.remark, enabled: p.enabled });
  modalOpen.value = true;
}

async function save(): Promise<void> {
  if (!form.name.trim()) {
    formError.value = '商品名称不能为空';
    return;
  }
  saving.value = true;
  formError.value = '';
  try {
    if (editing.value) {
      await productsApi.update(editing.value.id, { ...form });
      message.success('商品已更新');
    } else {
      await productsApi.create({ ...form });
      message.success('商品已创建');
    }
    modalOpen.value = false;
    await load();
  } catch (e) {
    formError.value = describeError(e);
  } finally {
    saving.value = false;
  }
}

async function toggleEnabled(p: ProductDTO, enabled: boolean): Promise<void> {
  try {
    const full = await productsApi.get(p.id);
    // 只提交可编辑字段（id/created_at 等 DTO 字段会被服务端拒绝）
    await productsApi.update(p.id, {
      code: full.code,
      name: full.name,
      spec: full.spec,
      unit: full.unit,
      barcode: full.barcode,
      category: full.category,
      remark: full.remark,
      enabled,
    });
    message.success(enabled ? '商品已启用' : '商品已停用');
    await load();
  } catch (e) {
    message.error(describeError(e));
  }
}

async function remove(p: ProductDTO): Promise<void> {
  try {
    await productsApi.remove(p.id);
    message.success('商品已删除');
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
        <h2>商品管理</h2>
        <div class="subtitle">商品资料不保存价格，单价与备注按「客户 + 商品」自动记忆。</div>
      </div>
      <Button v-if="session.can('masterdata.product.edit')" type="primary" @click="openCreate">＋ 新建商品</Button>
    </div>

    <div class="df-card">
      <div class="df-toolbar" style="margin-bottom: 12px">
        <Input v-model:value="q" placeholder="搜索编码 / 名称 / 规格 / 条码" style="width: 280px" allow-clear @press-enter="search" />
        <Select v-model:value="enabledFilter" style="width: 130px" :options="[{ value: '', label: '全部状态' }, { value: 'true', label: '仅启用' }, { value: 'false', label: '仅停用' }]" @change="search" />
        <Button @click="search">查询</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        row-key="id"
        size="middle"
        :scroll="{ x: 1000 }"
        :pagination="{ current: page, pageSize, total, showSizeChanger: true, showTotal: (t: number) => `共 ${t} 条` }"
        @change="onTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'enabled'">
            <Tag :color="record.enabled ? 'green' : 'default'">{{ record.enabled ? '启用' : '停用' }}</Tag>
          </template>
          <template v-else-if="column.dataIndex === 'actions'">
            <div class="row-actions">
              <Button v-if="session.can('masterdata.product.edit')" size="small" type="link" @click="openEdit(record as ProductDTO)">编辑</Button>
              <Switch
                v-if="session.can('masterdata.product.edit')"
                size="small"
                :checked="record.enabled"
                @change="(v: unknown) => toggleEnabled(record as ProductDTO, Boolean(v))"
              />
              <Popconfirm v-if="session.can('masterdata.product.edit')" title="确定删除该商品？被引用的商品只能停用。" @confirm="remove(record as ProductDTO)">
                <Button size="small" type="link" danger>删除</Button>
              </Popconfirm>
            </div>
          </template>
        </template>
      </Table>
    </div>

    <Modal v-model:open="modalOpen" :title="editing ? '编辑商品' : '新建商品'" width="640px" :confirm-loading="saving" ok-text="保存" cancel-text="取消" @ok="save">
      <div v-if="formError" class="form-error">{{ formError }}</div>
      <div class="df-form-grid two">
        <div class="df-field">
          <label>商品编码</label>
          <Input v-model:value="form.code" placeholder="留空自动生成（如 P0001）" />
        </div>
        <div class="df-field">
          <label class="required">商品名称</label>
          <Input v-model:value="form.name" />
        </div>
        <div class="df-field">
          <label>规格型号</label>
          <Input v-model:value="form.spec" />
        </div>
        <div class="df-field">
          <label>计量单位</label>
          <Input v-model:value="form.unit" placeholder="默认「件」" />
        </div>
        <div class="df-field">
          <label>条码</label>
          <Input v-model:value="form.barcode" />
        </div>
        <div class="df-field">
          <label>分类</label>
          <Input v-model:value="form.category" />
        </div>
        <div class="df-field">
          <label>状态</label>
          <div><Switch v-model:checked="form.enabled" checked-children="启用" un-checked-children="停用" /></div>
        </div>
        <div class="df-field" style="grid-column: span 2">
          <label>商品资料备注（内部说明）</label>
          <Input v-model:value="form.remark" />
        </div>
      </div>
    </Modal>
  </div>
</template>

<style scoped>
.row-actions {
  display: flex;
  align-items: center;
  gap: 2px;
}
.form-error {
  background: #fdecec;
  color: #c03535;
  padding: 8px 12px;
  border-radius: 8px;
  margin-bottom: 12px;
  font-size: 13px;
}
</style>
