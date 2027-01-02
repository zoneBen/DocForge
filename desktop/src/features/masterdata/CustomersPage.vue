<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';
import { Button, Input, Select, Table, Modal, Switch, Popconfirm, message, Tag } from 'ant-design-vue';
import type { ColumnsType } from 'ant-design-vue/es/table';
import { customersApi } from '@/api';
import type { CustomerDTO } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError, fieldMessage } from '@/utils/errors';

const router = useRouter();
const session = useSessionStore();

const loading = ref(false);
const rows = ref<CustomerDTO[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const q = ref('');
const enabledFilter = ref<string>('');

const modalOpen = ref(false);
const editing = ref<CustomerDTO | null>(null);
const saving = ref(false);
const formError = ref('');
const form = reactive({
  code: '',
  name: '',
  short_name: '',
  contact: '',
  phone: '',
  email: '',
  address: '',
  tax_no: '',
  bank_name: '',
  bank_account: '',
  remark: '',
  enabled: true,
});

const columns: ColumnsType = [
  { title: '编码', dataIndex: 'code', width: 110 },
  { title: '客户名称', dataIndex: 'name', ellipsis: true },
  { title: '简称', dataIndex: 'short_name', width: 120, ellipsis: true },
  { title: '联系人', dataIndex: 'contact', width: 100 },
  { title: '电话', dataIndex: 'phone', width: 130 },
  { title: '单据数', dataIndex: 'doc_count', width: 80, align: 'center' },
  { title: '状态', dataIndex: 'enabled', width: 80 },
  { title: '操作', dataIndex: 'actions', width: 200, fixed: 'right' },
];

async function load(): Promise<void> {
  loading.value = true;
  try {
    const res = await customersApi.list({ page: page.value, page_size: pageSize.value, q: q.value, enabled: enabledFilter.value || undefined });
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
  Object.assign(form, { code: '', name: '', short_name: '', contact: '', phone: '', email: '', address: '', tax_no: '', bank_name: '', bank_account: '', remark: '', enabled: true });
  modalOpen.value = true;
}

function openEdit(c: CustomerDTO): void {
  editing.value = c;
  formError.value = '';
  Object.assign(form, {
    code: c.code, name: c.name, short_name: c.short_name, contact: c.contact, phone: c.phone, email: c.email,
    address: c.address, tax_no: c.tax_no, bank_name: c.bank_name, bank_account: c.bank_account, remark: c.remark, enabled: c.enabled,
  });
  modalOpen.value = true;
}

async function save(): Promise<void> {
  if (!form.name.trim()) {
    formError.value = '客户名称不能为空';
    return;
  }
  saving.value = true;
  formError.value = '';
  try {
    const payload = { ...form };
    if (editing.value) {
      await customersApi.update(editing.value.id, payload);
      message.success('客户已更新');
    } else {
      await customersApi.create(payload);
      message.success('客户已创建');
    }
    modalOpen.value = false;
    await load();
  } catch (e) {
    formError.value = describeError(e);
    const nameErr = fieldMessage(e, 'name') || fieldMessage(e, 'code');
    if (nameErr) formError.value = nameErr;
  } finally {
    saving.value = false;
  }
}

async function toggleEnabled(c: CustomerDTO, enabled: boolean): Promise<void> {
  try {
    const full = await customersApi.get(c.id);
    // 只提交可编辑字段（id/created_at/doc_count 等 DTO 字段会被服务端拒绝）
    await customersApi.update(c.id, {
      code: full.code,
      name: full.name,
      short_name: full.short_name,
      contact: full.contact,
      phone: full.phone,
      email: full.email,
      address: full.address,
      tax_no: full.tax_no,
      bank_name: full.bank_name,
      bank_account: full.bank_account,
      remark: full.remark,
      enabled,
    });
    message.success(enabled ? '客户已启用' : '客户已停用');
    await load();
  } catch (e) {
    message.error(describeError(e));
  }
}

async function remove(c: CustomerDTO): Promise<void> {
  try {
    await customersApi.remove(c.id);
    message.success('客户已删除');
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
        <h2>客户管理</h2>
        <div class="subtitle">维护客户资料；客户详情内可配置默认条款与专属打印模板。</div>
      </div>
      <Button v-if="session.can('masterdata.customer.edit')" type="primary" @click="openCreate">＋ 新建客户</Button>
    </div>

    <div class="df-card">
      <div class="df-toolbar" style="margin-bottom: 12px">
        <Input v-model:value="q" placeholder="搜索编码 / 名称 / 联系人 / 电话" style="width: 280px" allow-clear @press-enter="search" />
        <Select v-model:value="enabledFilter" style="width: 130px" :options="[{ value: '', label: '全部状态' }, { value: 'true', label: '仅启用' }, { value: 'false', label: '仅停用' }]" @change="search" />
        <Button @click="search">查询</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        row-key="id"
        size="middle"
        :scroll="{ x: 1080 }"
        :pagination="{ current: page, pageSize, total, showSizeChanger: true, showTotal: (t: number) => `共 ${t} 条` }"
        @change="onTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'name'">
            <a @click="router.push(`/customers/${record.id}`)">{{ record.name }}</a>
          </template>
          <template v-else-if="column.dataIndex === 'enabled'">
            <Tag :color="record.enabled ? 'green' : 'default'">{{ record.enabled ? '启用' : '停用' }}</Tag>
          </template>
          <template v-else-if="column.dataIndex === 'actions'">
            <div class="row-actions">
              <Button size="small" type="link" @click="router.push(`/customers/${record.id}`)">详情</Button>
              <Button v-if="session.can('masterdata.customer.edit')" size="small" type="link" @click="openEdit(record as CustomerDTO)">编辑</Button>
              <Switch
                v-if="session.can('masterdata.customer.edit')"
                size="small"
                :checked="record.enabled"
                @change="(v: unknown) => toggleEnabled(record as CustomerDTO, Boolean(v))"
              />
              <Popconfirm v-if="session.can('masterdata.customer.edit')" title="确定删除该客户？被引用的客户只能停用。" @confirm="remove(record as CustomerDTO)">
                <Button size="small" type="link" danger>删除</Button>
              </Popconfirm>
            </div>
          </template>
        </template>
      </Table>
    </div>

    <Modal v-model:open="modalOpen" :title="editing ? '编辑客户' : '新建客户'" width="720px" :confirm-loading="saving" ok-text="保存" cancel-text="取消" @ok="save">
      <div v-if="formError" class="form-error">{{ formError }}</div>
      <div class="df-form-grid">
        <div class="df-field">
          <label>客户编码</label>
          <Input v-model:value="form.code" placeholder="留空自动生成（如 C0001）" />
        </div>
        <div class="df-field">
          <label class="required">客户名称</label>
          <Input v-model:value="form.name" placeholder="客户全称" />
        </div>
        <div class="df-field">
          <label>简称</label>
          <Input v-model:value="form.short_name" placeholder="用于文件名与列表" />
        </div>
        <div class="df-field">
          <label>联系人</label>
          <Input v-model:value="form.contact" />
        </div>
        <div class="df-field">
          <label>联系电话</label>
          <Input v-model:value="form.phone" />
        </div>
        <div class="df-field">
          <label>邮箱</label>
          <Input v-model:value="form.email" />
        </div>
        <div class="df-field" style="grid-column: span 2">
          <label>地址</label>
          <Input v-model:value="form.address" />
        </div>
        <div class="df-field">
          <label>税号</label>
          <Input v-model:value="form.tax_no" />
        </div>
        <div class="df-field">
          <label>开户行</label>
          <Input v-model:value="form.bank_name" />
        </div>
        <div class="df-field">
          <label>银行账号</label>
          <Input v-model:value="form.bank_account" />
        </div>
        <div class="df-field">
          <label>状态</label>
          <div><Switch v-model:checked="form.enabled" checked-children="启用" un-checked-children="停用" /></div>
        </div>
        <div class="df-field" style="grid-column: span 3">
          <label>内部备注（不打印）</label>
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
