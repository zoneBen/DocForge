<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { Button, Input, Select, Table, Tag, message } from 'ant-design-vue';
import type { ColumnsType } from 'ant-design-vue/es/table';
import { auditApi } from '@/api';
import type { AuditLogDTO } from '@/api/types';
import { describeError } from '@/utils/errors';
import { formatDateTime } from '@/utils/format';

const loading = ref(false);
const rows = ref<AuditLogDTO[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const resource = ref('');
const action = ref('');
const q = ref('');
const from = ref('');
const to = ref('');

const resourceOptions = [
  'biz_document', 'md_customer', 'md_product', 'md_customer_product_memory', 'doc_type',
  'doc_clause', 'doc_clause_binding', 'doc_template', 'doc_template_binding', 'sys_company', 'sys_user', 'sys_file',
].map((v) => ({ value: v, label: v }));
const actionOptions = ['CREATE', 'UPDATE', 'DELETE', 'CONFIRM', 'VOID', 'DUPLICATE', 'RENDER', 'PRINT', 'BACKUP', 'RESTORE', 'UPLOAD', 'BINDING_UPDATE', 'TEMPLATE_SAVE', 'TEMPLATE_PUBLISH', 'TEMPLATE_RESTORE', 'PASSWORD_RESET'].map((v) => ({ value: v, label: v }));

const actionLabels: Record<string, string> = {
  CREATE: '新建', UPDATE: '更新', DELETE: '删除', CONFIRM: '确认', VOID: '作废', DUPLICATE: '复制',
  RENDER: '渲染', PRINT: '打印/归档', BACKUP: '备份', RESTORE: '还原', UPLOAD: '上传',
  BINDING_UPDATE: '绑定变更', TEMPLATE_SAVE: '保存模板', TEMPLATE_PUBLISH: '发布模板', TEMPLATE_RESTORE: '回滚模板',
  PASSWORD_RESET: '重置密码',
};

const columns: ColumnsType = [
  { title: '时间', dataIndex: 'created_at', width: 150 },
  { title: '操作人', dataIndex: 'username', width: 110 },
  { title: '动作', dataIndex: 'action', width: 110 },
  { title: '对象', dataIndex: 'resource', width: 210 },
  { title: '对象 ID', dataIndex: 'resource_id', width: 100 },
  { title: '详情', dataIndex: 'detail', ellipsis: true },
  { title: 'IP', dataIndex: 'ip', width: 120 },
];

async function load(): Promise<void> {
  loading.value = true;
  try {
    const res = await auditApi.list({
      page: page.value,
      page_size: pageSize.value,
      resource: resource.value || undefined,
      action: action.value || undefined,
      q: q.value || undefined,
      from: from.value || undefined,
      to: to.value || undefined,
    });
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

function reset(): void {
  resource.value = '';
  action.value = '';
  q.value = '';
  from.value = '';
  to.value = '';
  search();
}

function onTableChange(p: { current?: number; pageSize?: number }): void {
  page.value = p.current ?? 1;
  pageSize.value = p.pageSize ?? 20;
  void load();
}

function detailText(detail: unknown): string {
  if (detail === null || detail === undefined) return '-';
  if (typeof detail === 'string') return detail;
  try {
    return JSON.stringify(detail);
  } catch {
    return String(detail);
  }
}
</script>

<template>
  <div class="page">
    <div class="page-heading">
      <div>
        <h2>审计日志</h2>
        <div class="subtitle">记录客户、商品、条款、模板、单据、用户等写操作与确认、作废、打印、备份事件。</div>
      </div>
    </div>

    <div class="df-card">
      <div class="df-toolbar" style="margin-bottom: 12px">
        <Input v-model:value="q" placeholder="搜索操作人 / 对象 ID / 详情" style="width: 230px" allow-clear @press-enter="search" />
        <Select v-model:value="resource" placeholder="对象" style="width: 210px" allow-clear show-search option-filter-prop="label" :options="resourceOptions" @change="search" />
        <Select v-model:value="action" placeholder="动作" style="width: 140px" allow-clear show-search option-filter-prop="label" :options="actionOptions" @change="search" />
        <Input v-model:value="from" type="date" style="width: 140px" @change="search" />
        <span class="df-muted">至</span>
        <Input v-model:value="to" type="date" style="width: 140px" @change="search" />
        <Button @click="search">查询</Button>
        <Button @click="reset">重置</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        row-key="id"
        size="middle"
        :scroll="{ x: 1180 }"
        :pagination="{ current: page, pageSize, total, showSizeChanger: true, showTotal: (t: number) => `共 ${t} 条` }"
        @change="onTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'created_at'">
            {{ formatDateTime(record.created_at) }}
          </template>
          <template v-else-if="column.dataIndex === 'username'">
            {{ record.username || '-' }}
          </template>
          <template v-else-if="column.dataIndex === 'action'">
            <Tag :color="record.action === 'DELETE' || record.action === 'VOID' ? 'red' : record.action === 'CONFIRM' ? 'green' : 'blue'">
              {{ actionLabels[record.action] || record.action }}
            </Tag>
          </template>
          <template v-else-if="column.dataIndex === 'detail'">
            <span class="detail-text" :title="detailText(record.detail)">{{ detailText(record.detail) }}</span>
          </template>
        </template>
      </Table>
    </div>
  </div>
</template>

<style scoped>
.detail-text {
  font-size: 12.5px;
  color: #5b6472;
  word-break: break-all;
}
</style>
