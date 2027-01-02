<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue';
import { Button, Input, InputNumber, Modal, Popconfirm, Select, Switch, Table, Tag, message } from 'ant-design-vue';
import type { ColumnsType } from 'ant-design-vue/es/table';
import { employeesApi } from '@/api';
import type { EmployeeDTO } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';

const session = useSessionStore();

const loading = ref(false);
const rows = ref<EmployeeDTO[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const q = ref('');
const roleFilter = ref('');
const enabledFilter = ref('');

const roleOptions = ['销售', '仓库', '老板', '财务', '采购', '行政', '其他'].map((r) => ({ value: r, label: r }));

const modalOpen = ref(false);
const editing = ref<EmployeeDTO | null>(null);
const saving = ref(false);
const formError = ref('');
const form = reactive({
  code: '',
  name: '',
  role: '销售',
  phone: '',
  remark: '',
  enabled: true,
  sort_no: 100,
});

const columns: ColumnsType = [
  { title: '编码', dataIndex: 'code', width: 100 },
  { title: '姓名', dataIndex: 'name', width: 140 },
  { title: '角色', dataIndex: 'role', width: 100 },
  { title: '联系电话', dataIndex: 'phone', width: 150 },
  { title: '备注', dataIndex: 'remark', ellipsis: true },
  { title: '排序', dataIndex: 'sort_no', width: 70, align: 'center' },
  { title: '状态', dataIndex: 'enabled', width: 80 },
  { title: '操作', dataIndex: 'actions', width: 140, fixed: 'right' },
];

async function load(): Promise<void> {
  loading.value = true;
  try {
    const res = await employeesApi.list({
      page: page.value,
      page_size: pageSize.value,
      q: q.value,
      role: roleFilter.value || undefined,
      enabled: enabledFilter.value || undefined,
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

function onTableChange(p: { current?: number; pageSize?: number }): void {
  page.value = p.current ?? 1;
  pageSize.value = p.pageSize ?? 20;
  void load();
}

function openCreate(): void {
  editing.value = null;
  formError.value = '';
  Object.assign(form, { code: '', name: '', role: '销售', phone: '', remark: '', enabled: true, sort_no: 100 });
  modalOpen.value = true;
}

function openEdit(e: EmployeeDTO): void {
  editing.value = e;
  formError.value = '';
  Object.assign(form, {
    code: e.code,
    name: e.name,
    role: e.role || '销售',
    phone: e.phone,
    remark: e.remark,
    enabled: e.enabled,
    sort_no: e.sort_no,
  });
  modalOpen.value = true;
}

async function save(): Promise<void> {
  formError.value = '';
  if (!form.name.trim()) {
    formError.value = '员工姓名不能为空';
    return;
  }
  saving.value = true;
  try {
    const payload = {
      code: form.code.trim(),
      name: form.name.trim(),
      role: form.role,
      phone: form.phone,
      remark: form.remark,
      enabled: form.enabled,
      sort_no: form.sort_no ?? 100,
    };
    if (editing.value) {
      await employeesApi.update(editing.value.id, payload);
      message.success('员工已更新');
    } else {
      await employeesApi.create(payload);
      message.success('员工已创建');
    }
    modalOpen.value = false;
    await load();
  } catch (e) {
    formError.value = describeError(e);
  } finally {
    saving.value = false;
  }
}

async function remove(e: EmployeeDTO): Promise<void> {
  try {
    await employeesApi.remove(e.id);
    message.success('员工已删除（历史单据保留员工快照）');
    await load();
  } catch (err) {
    message.error(describeError(err));
  }
}
</script>

<template>
  <div class="page">
    <div class="page-heading">
      <div>
        <h2>员工管理</h2>
        <div class="subtitle">本公司员工档案（销售、仓库、老板等角色）；开单时选择经手员工，模板可用 <span v-pre>{{employee.name}}</span> / <span v-pre>{{employee.role}}</span>。</div>
      </div>
      <Button v-if="session.can('masterdata.employee.edit')" type="primary" @click="openCreate">＋ 新建员工</Button>
    </div>

    <div class="df-card">
      <div class="df-toolbar" style="margin-bottom: 12px">
        <Input v-model:value="q" placeholder="搜索编码 / 姓名 / 电话" style="width: 240px" allow-clear @press-enter="search" />
        <Select v-model:value="roleFilter" style="width: 130px" placeholder="全部角色" allow-clear :options="roleOptions" @change="search" />
        <Select v-model:value="enabledFilter" style="width: 130px" :options="[{ value: '', label: '全部状态' }, { value: 'true', label: '仅启用' }, { value: 'false', label: '仅停用' }]" @change="search" />
        <Button @click="search">查询</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="rows"
        :loading="loading"
        row-key="id"
        size="middle"
        :scroll="{ x: 900 }"
        :pagination="{ current: page, pageSize, total, showSizeChanger: true, showTotal: (t: number) => `共 ${t} 条` }"
        @change="onTableChange"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'role'">
            <Tag color="blue">{{ record.role || '-' }}</Tag>
          </template>
          <template v-else-if="column.dataIndex === 'enabled'">
            <Tag :color="record.enabled ? 'green' : 'default'">{{ record.enabled ? '启用' : '停用' }}</Tag>
          </template>
          <template v-else-if="column.dataIndex === 'actions'">
            <template v-if="session.can('masterdata.employee.edit')">
              <Button size="small" type="link" @click="openEdit(record as EmployeeDTO)">编辑</Button>
              <Popconfirm title="确定删除该员工？历史单据保留员工快照。" @confirm="remove(record as EmployeeDTO)">
                <Button size="small" type="link" danger>删除</Button>
              </Popconfirm>
            </template>
            <span v-else class="df-hint">只读</span>
          </template>
        </template>
      </Table>
      <div v-if="!loading && rows.length === 0" class="df-empty">暂无员工，点击「新建员工」添加销售 / 仓库 / 老板等人员。</div>
    </div>

    <Modal v-model:open="modalOpen" :title="editing ? '编辑员工' : '新建员工'" width="520px" :confirm-loading="saving" ok-text="保存" cancel-text="取消" @ok="save">
      <div v-if="formError" class="form-error">{{ formError }}</div>
      <div class="df-form-grid two">
        <div class="df-field">
          <label>员工编码</label>
          <Input v-model:value="form.code" placeholder="留空自动生成（如 E0001）" />
        </div>
        <div class="df-field">
          <label class="required">姓名</label>
          <Input v-model:value="form.name" placeholder="员工姓名" />
        </div>
        <div class="df-field">
          <label>角色</label>
          <Select v-model:value="form.role" :options="roleOptions" />
        </div>
        <div class="df-field">
          <label>联系电话</label>
          <Input v-model:value="form.phone" />
        </div>
        <div class="df-field">
          <label>排序</label>
          <InputNumber v-model:value="form.sort_no" style="width: 100%" :min="0" :max="9999" />
        </div>
        <div class="df-field">
          <label>状态</label>
          <div><Switch v-model:checked="form.enabled" checked-children="启用" un-checked-children="停用" /></div>
        </div>
        <div class="df-field" style="grid-column: span 2">
          <label>备注</label>
          <Input v-model:value="form.remark" />
        </div>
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
