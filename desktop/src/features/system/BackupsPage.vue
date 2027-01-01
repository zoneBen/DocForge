<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { Alert, Button, Modal, Popconfirm, Table, message } from 'ant-design-vue';
import type { ColumnsType } from 'ant-design-vue/es/table';
import { backupsApi } from '@/api';
import type { BackupInfo } from '@/api/types';
import { describeError } from '@/utils/errors';
import { formatBytes, formatDateTime } from '@/utils/format';

const loading = ref(false);
const creating = ref(false);
const restoring = ref('');
const rows = ref<BackupInfo[]>([]);

const columns: ColumnsType = [
  { title: '备份文件', dataIndex: 'name' },
  { title: '大小', dataIndex: 'size_bytes', width: 120 },
  { title: '创建时间', dataIndex: 'created_at', width: 190 },
  { title: '操作', dataIndex: 'actions', width: 200 },
];

async function load(): Promise<void> {
  loading.value = true;
  try {
    rows.value = await backupsApi.list();
  } catch (e) {
    message.error(describeError(e));
  } finally {
    loading.value = false;
  }
}

onMounted(load);

async function createBackup(): Promise<void> {
  creating.value = true;
  try {
    const info = await backupsApi.create();
    message.success(`备份完成：${info.name}（${formatBytes(info.size_bytes)}）`);
    await load();
  } catch (e) {
    message.error(describeError(e));
  } finally {
    creating.value = false;
  }
}

async function download(b: BackupInfo): Promise<void> {
  try {
    const res = await backupsApi.download(b.name);
    const bin = atob(res.base64);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i += 1) bytes[i] = bin.charCodeAt(i);
    const blob = new Blob([bytes], { type: 'application/zip' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = b.name;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 5000);
  } catch (e) {
    message.error(describeError(e));
  }
}

function confirmRestore(b: BackupInfo): void {
  Modal.confirm({
    title: '还原备份',
    content: `将使用 ${b.name} 覆盖当前数据库与上传文件，当前数据会被替换。请输入确认后继续。`,
    okText: '确认还原',
    okType: 'danger',
    cancelText: '取消',
    onOk: async () => {
      restoring.value = b.name;
      try {
        const res = await backupsApi.restore(b.name);
        message.success(res.message || '备份已还原，请刷新页面');
        await load();
      } catch (e) {
        message.error(describeError(e));
      } finally {
        restoring.value = '';
      }
    },
  });
}
</script>

<template>
  <div class="page">
    <div class="page-heading">
      <div>
        <h2>数据备份与还原</h2>
        <div class="subtitle">备份 ZIP 包含数据库导出（database.sql）与上传文件（Logo/印章/签名/归档等）。</div>
      </div>
      <Button type="primary" :loading="creating" @click="createBackup">立即备份</Button>
    </div>

    <Alert
      type="info"
      show-icon
      style="margin-bottom: 12px"
      message="服务端默认每日自动备份并按保留期（默认 30 天）清理旧备份。还原会覆盖当前数据库与文件，请谨慎操作。"
    />

    <div class="df-card">
      <Table :columns="columns" :data-source="rows" :loading="loading" row-key="name" size="middle" :pagination="false">
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'size_bytes'">
            {{ formatBytes(record.size_bytes) }}
          </template>
          <template v-else-if="column.dataIndex === 'created_at'">
            {{ formatDateTime(record.created_at) }}
          </template>
          <template v-else-if="column.dataIndex === 'actions'">
            <Button size="small" type="link" @click="download(record as BackupInfo)">下载</Button>
            <Popconfirm title="确定要从该备份还原？当前数据将被覆盖。" @confirm="confirmRestore(record as BackupInfo)">
              <Button size="small" type="link" danger :loading="restoring === record.name">还原</Button>
            </Popconfirm>
          </template>
        </template>
      </Table>
      <div v-if="!loading && rows.length === 0" class="df-empty">暂无备份，点击「立即备份」生成第一份备份。</div>
    </div>
  </div>
</template>
