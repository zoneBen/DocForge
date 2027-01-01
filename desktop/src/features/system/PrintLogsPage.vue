<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { Button, Input, Modal, Table, Tag, message } from 'ant-design-vue';
import type { ColumnsType } from 'ant-design-vue/es/table';
import { printLogsApi } from '@/api';
import type { PrintLogDTO } from '@/api/types';
import { describeError } from '@/utils/errors';
import { formatDateTime } from '@/utils/format';
import PdfPreview from '@/components/PdfPreview.vue';

const loading = ref(false);
const rows = ref<PrintLogDTO[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const documentId = ref('');

const previewOpen = ref(false);
const previewBytes = ref<Uint8Array | null>(null);
const previewInfo = ref('');

const columns: ColumnsType = [
  { title: '时间', dataIndex: 'created_at', width: 150 },
  { title: '单号', dataIndex: 'doc_no', width: 165 },
  { title: '单据类型', dataIndex: 'doc_type_name', width: 100 },
  { title: '客户', dataIndex: 'customer_name', ellipsis: true },
  { title: '模板 / 版本', dataIndex: 'template', width: 190, ellipsis: true },
  { title: '操作人', dataIndex: 'user_name', width: 100 },
  { title: '份数', dataIndex: 'copies', width: 60, align: 'center' },
  { title: '页数', dataIndex: 'page_count', width: 60, align: 'center' },
  { title: '结果', dataIndex: 'result', width: 90 },
  { title: '操作', dataIndex: 'actions', width: 110, fixed: 'right' },
];

async function load(): Promise<void> {
  loading.value = true;
  try {
    const res = await printLogsApi.list({ page: page.value, page_size: pageSize.value, document_id: documentId.value || undefined });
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

async function openFile(log: PrintLogDTO): Promise<void> {
  try {
    const res = await printLogsApi.file(log.id);
    const bin = atob(res.base64);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i += 1) bytes[i] = bin.charCodeAt(i);
    previewBytes.value = bytes;
    previewInfo.value = `${log.doc_no} · 模板 ${log.template_name || '-'} v${log.template_version} · ${log.page_count} 页`;
    previewOpen.value = true;
  } catch (e) {
    message.error(describeError(e));
  }
}
</script>

<template>
  <div class="page">
    <div class="page-heading">
      <div>
        <h2>打印记录</h2>
        <div class="subtitle">记录每次 PDF 渲染与归档：操作人、模板版本、页数、结果与文件哈希。</div>
      </div>
    </div>

    <div class="df-card">
      <div class="df-toolbar" style="margin-bottom: 12px">
        <Input v-model:value="documentId" placeholder="按单据 ID 过滤" style="width: 200px" allow-clear @press-enter="search" />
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
          <template v-if="column.dataIndex === 'created_at'">
            {{ formatDateTime(record.created_at) }}
          </template>
          <template v-else-if="column.dataIndex === 'template'">
            {{ record.template_name || '-' }}<span v-if="record.template_version"> v{{ record.template_version }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'result'">
            <Tag :color="record.result === 'SUCCESS' ? 'green' : 'red'">{{ record.result === 'SUCCESS' ? '成功' : '失败' }}</Tag>
            <span v-if="record.result !== 'SUCCESS'" class="error-text" :title="record.error_message">{{ record.error_message }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'actions'">
            <Button v-if="record.file_id" size="small" type="link" @click="openFile(record as PrintLogDTO)">预览 PDF</Button>
            <span v-else class="df-muted">-</span>
          </template>
        </template>
      </Table>
    </div>

    <Modal v-model:open="previewOpen" title="打印文件预览" width="760px" :footer="null">
      <div class="df-hint" style="margin-bottom: 8px">{{ previewInfo }}</div>
      <PdfPreview :bytes="previewBytes" :min-height="420" />
    </Modal>
  </div>
</template>

<style scoped>
.error-text {
  color: #c03535;
  font-size: 12px;
}
</style>
