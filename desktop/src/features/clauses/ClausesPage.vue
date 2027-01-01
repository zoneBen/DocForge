<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue';
import { Button, Input, Popconfirm, Select, Switch, Table, Tag, Modal, message } from 'ant-design-vue';
import type { ColumnsType } from 'ant-design-vue/es/table';
import { clausesApi } from '@/api';
import type { ClauseDTO } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';

const session = useSessionStore();

const loading = ref(false);
const rows = ref<ClauseDTO[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const q = ref('');
const category = ref('');
const enabled = ref('');
const categories = ref<string[]>([]);

const modalOpen = ref(false);
const editing = ref<ClauseDTO | null>(null);
const saving = ref(false);
const formError = ref('');
const form = reactive({ code: '', category: '', title: '', content: '', sort_no: 0, enabled: true });

const contentPlaceholder = '支持换行；可用占位符：{{doc.no}} {{doc.date}} {{doc.date+30d}} {{doc.date+1m}} {{partner.name}} {{company.name}} {{today}}';
const columns: ColumnsType = [
  { title: '排序', dataIndex: 'sort_no', width: 70, align: 'center' },
  { title: '编码', dataIndex: 'code', width: 180 },
  { title: '分类', dataIndex: 'category', width: 100 },
  { title: '标题', dataIndex: 'title', width: 160, ellipsis: true },
  { title: '条款正文', dataIndex: 'content', ellipsis: true },
  { title: '状态', dataIndex: 'enabled', width: 80 },
  { title: '操作', dataIndex: 'actions', width: 130, fixed: 'right' },
];

async function load(): Promise<void> {
  loading.value = true;
  try {
    const res = await clausesApi.list({ page: page.value, page_size: pageSize.value, q: q.value, category: category.value, enabled: enabled.value || undefined });
    rows.value = res.items;
    total.value = res.total;
    categories.value = (await clausesApi.categories()).categories;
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
  Object.assign(form, { code: '', category: '', title: '', content: '', sort_no: 0, enabled: true });
  modalOpen.value = true;
}

function openEdit(c: ClauseDTO): void {
  editing.value = c;
  formError.value = '';
  Object.assign(form, { code: c.code, category: c.category, title: c.title, content: c.content, sort_no: c.sort_no, enabled: c.enabled });
  modalOpen.value = true;
}

async function save(): Promise<void> {
  if (!form.content.trim()) {
    formError.value = '条款正文不能为空';
    return;
  }
  saving.value = true;
  formError.value = '';
  try {
    const payload = { ...form };
    if (editing.value) {
      await clausesApi.update(editing.value.id, payload);
      message.success('条款已更新');
    } else {
      await clausesApi.create(payload);
      message.success('条款已创建');
    }
    modalOpen.value = false;
    await load();
  } catch (e) {
    formError.value = describeError(e);
  } finally {
    saving.value = false;
  }
}

async function toggleEnabled(c: ClauseDTO, value: boolean): Promise<void> {
  try {
    await clausesApi.update(c.id, { code: c.code, category: c.category, title: c.title, content: c.content, sort_no: c.sort_no, enabled: value });
    message.success(value ? '条款已启用' : '条款已停用');
    await load();
  } catch (e) {
    message.error(describeError(e));
  }
}

async function remove(c: ClauseDTO): Promise<void> {
  try {
    await clausesApi.remove(c.id);
    message.success('条款已删除');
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
        <h2>条款库</h2>
        <div class="subtitle">统一维护常用条款；正文支持换行与 <span v-pre>{{doc.no}}</span>、<span v-pre>{{doc.date+30d}}</span> 等白名单占位符。</div>
      </div>
      <Button v-if="session.can('clause.write')" type="primary" @click="openCreate">＋ 新建条款</Button>
    </div>

    <div class="df-card">
      <div class="df-toolbar" style="margin-bottom: 12px">
        <Input v-model:value="q" placeholder="搜索编码 / 标题 / 正文 / 分类" style="width: 260px" allow-clear @press-enter="search" />
        <Select v-model:value="category" style="width: 150px" placeholder="分类" allow-clear :options="categories.map((c) => ({ value: c, label: c }))" @change="search" />
        <Select v-model:value="enabled" style="width: 130px" :options="[{ value: '', label: '全部状态' }, { value: 'true', label: '仅启用' }, { value: 'false', label: '仅停用' }]" @change="search" />
        <Button @click="search">查询</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        row-key="id"
        size="middle"
        :scroll="{ x: 1060 }"
        :pagination="{ current: page, pageSize, total, showSizeChanger: true, showTotal: (t: number) => `共 ${t} 条` }"
        @change="onTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'category'">
            <Tag v-if="record.category">{{ record.category }}</Tag>
            <span v-else class="df-muted">-</span>
          </template>
          <template v-else-if="column.dataIndex === 'title'">
            {{ record.title || '-' }}
          </template>
          <template v-else-if="column.dataIndex === 'content'">
            <span class="content-preview">{{ record.content }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'enabled'">
            <Switch
              v-if="session.can('clause.write')"
              size="small"
              :checked="record.enabled"
              @change="(v: unknown) => toggleEnabled(record as ClauseDTO, Boolean(v))"
            />
            <Tag v-else :color="record.enabled ? 'green' : 'default'">{{ record.enabled ? '启用' : '停用' }}</Tag>
          </template>
          <template v-else-if="column.dataIndex === 'actions'">
            <template v-if="session.can('clause.write')">
              <Button size="small" type="link" @click="openEdit(record as ClauseDTO)">编辑</Button>
              <Popconfirm title="确定删除该条款？同时会从条款绑定中移除。" @confirm="remove(record as ClauseDTO)">
                <Button size="small" type="link" danger>删除</Button>
              </Popconfirm>
            </template>
            <span v-else class="df-hint">只读</span>
          </template>
        </template>
      </Table>
    </div>

    <Modal v-model:open="modalOpen" :title="editing ? '编辑条款' : '新建条款'" width="640px" :confirm-loading="saving" ok-text="保存" cancel-text="取消" @ok="save">
      <div v-if="formError" class="form-error">{{ formError }}</div>
      <div class="df-form-grid two">
        <div class="df-field">
          <label>条款编码</label>
          <Input v-model:value="form.code" placeholder="留空自动生成（如 T0001）；内置条款编码不可改" />
        </div>
        <div class="df-field">
          <label>分类</label>
          <Input v-model:value="form.category" placeholder="付款 / 交期 / 质量 / 验收 等" />
        </div>
        <div class="df-field">
          <label>条款标题</label>
          <Input v-model:value="form.title" placeholder="可空" />
        </div>
        <div class="df-field">
          <label>排序</label>
          <Input v-model:value="form.sort_no" type="number" />
        </div>
      </div>
      <div class="df-field" style="margin-top: 12px">
        <label class="required">条款正文</label>
        <Input.TextArea v-model:value="form.content" :auto-size="{ minRows: 6, maxRows: 14 }" :placeholder="contentPlaceholder" />
      </div>
      <div style="margin-top: 12px">
        <span class="df-muted">状态：</span>
        <Switch v-model:checked="form.enabled" checked-children="启用" un-checked-children="停用" />
      </div>
    </Modal>
  </div>
</template>

<style scoped>
.content-preview {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  color: #5b6472;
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
