<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue';
import { Button, Input, Modal, Select, Switch, Table, Tag, message } from 'ant-design-vue';
import type { ColumnsType } from 'ant-design-vue/es/table';
import { usersApi } from '@/api';
import type { UserDTO } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';
import { formatDateTime, roleLabel } from '@/utils/format';

const session = useSessionStore();

const loading = ref(false);
const rows = ref<UserDTO[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const q = ref('');

const modalOpen = ref(false);
const editing = ref<UserDTO | null>(null);
const saving = ref(false);
const formError = ref('');
const form = reactive({ username: '', display_name: '', password: '', role: 'CLERK', enabled: true });

const pwdOpen = ref(false);
const pwdTarget = ref<UserDTO | null>(null);
const newPwd = ref('');
const pwdSaving = ref(false);

const roleOptions = [
  { value: 'ADMIN', label: '管理员（全部权限）' },
  { value: 'CLERK', label: '制单员（开单与基础资料维护）' },
  { value: 'VIEWER', label: '只读（查看与打印）' },
];

const columns: ColumnsType = [
  { title: '用户名', dataIndex: 'username', width: 140 },
  { title: '显示名', dataIndex: 'display_name', width: 160 },
  { title: '角色', dataIndex: 'role', width: 110 },
  { title: '状态', dataIndex: 'enabled', width: 90 },
  { title: '需改密', dataIndex: 'must_change_password', width: 90 },
  { title: '最近登录', dataIndex: 'last_login_at', width: 160 },
  { title: '创建时间', dataIndex: 'created_at', width: 160 },
  { title: '操作', dataIndex: 'actions', width: 190, fixed: 'right' },
];

async function load(): Promise<void> {
  loading.value = true;
  try {
    const res = await usersApi.list({ page: page.value, page_size: pageSize.value, q: q.value });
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
  Object.assign(form, { username: '', display_name: '', password: '', role: 'CLERK', enabled: true });
  modalOpen.value = true;
}

function openEdit(u: UserDTO): void {
  editing.value = u;
  formError.value = '';
  Object.assign(form, { username: u.username, display_name: u.display_name, password: '', role: u.role, enabled: u.enabled });
  modalOpen.value = true;
}

async function save(): Promise<void> {
  formError.value = '';
  if (!editing.value) {
    if (!form.username.trim() || !form.password) {
      formError.value = '请填写用户名和初始密码';
      return;
    }
  } else if (!form.display_name.trim()) {
    formError.value = '请填写显示名';
    return;
  }
  saving.value = true;
  try {
    if (editing.value) {
      await usersApi.update(editing.value.id, { display_name: form.display_name, role: form.role, enabled: form.enabled });
      message.success('用户已更新');
    } else {
      await usersApi.create({ username: form.username, display_name: form.display_name, password: form.password, role: form.role, enabled: form.enabled, must_change_password: true });
      message.success('用户已创建');
    }
    modalOpen.value = false;
    await load();
  } catch (e) {
    formError.value = describeError(e);
  } finally {
    saving.value = false;
  }
}

function openReset(u: UserDTO): void {
  pwdTarget.value = u;
  newPwd.value = '';
  pwdOpen.value = true;
}

async function resetPassword(): Promise<void> {
  if (!pwdTarget.value) return;
  if (newPwd.value.length < 8) {
    message.warning('新密码长度至少 8 位');
    return;
  }
  pwdSaving.value = true;
  try {
    await usersApi.resetPassword(pwdTarget.value.id, newPwd.value);
    message.success('密码已重置，用户下次登录需修改密码');
    pwdOpen.value = false;
    await load();
  } catch (e) {
    message.error(describeError(e));
  } finally {
    pwdSaving.value = false;
  }
}
</script>

<template>
  <div class="page">
    <div class="page-heading">
      <div>
        <h2>用户与角色</h2>
        <div class="subtitle">固定三角色：管理员 ADMIN、制单员 CLERK、只读 VIEWER；权限由服务端强制校验。</div>
      </div>
      <Button type="primary" @click="openCreate">＋ 新建用户</Button>
    </div>

    <div class="df-card">
      <div class="df-toolbar" style="margin-bottom: 12px">
        <Input v-model:value="q" placeholder="搜索用户名 / 显示名" style="width: 240px" allow-clear @press-enter="search" />
        <Button @click="search">查询</Button>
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
          <template v-if="column.dataIndex === 'role'">
            <Tag :color="record.role === 'ADMIN' ? 'blue' : record.role === 'CLERK' ? 'green' : 'default'">{{ roleLabel(record.role) }}</Tag>
          </template>
          <template v-else-if="column.dataIndex === 'enabled'">
            <Tag :color="record.enabled ? 'green' : 'default'">{{ record.enabled ? '启用' : '停用' }}</Tag>
          </template>
          <template v-else-if="column.dataIndex === 'must_change_password'">
            <Tag v-if="record.must_change_password" color="orange">需改密</Tag>
            <span v-else class="df-muted">-</span>
          </template>
          <template v-else-if="column.dataIndex === 'last_login_at'">
            {{ record.last_login_at ? formatDateTime(record.last_login_at) : '-' }}
          </template>
          <template v-else-if="column.dataIndex === 'created_at'">
            {{ formatDateTime(record.created_at) }}
          </template>
          <template v-else-if="column.dataIndex === 'actions'">
            <Button size="small" type="link" @click="openEdit(record as UserDTO)">编辑</Button>
            <Button size="small" type="link" @click="openReset(record as UserDTO)">重置密码</Button>
          </template>
        </template>
      </Table>
    </div>

    <Modal v-model:open="modalOpen" :title="editing ? '编辑用户' : '新建用户'" width="480px" :confirm-loading="saving" ok-text="保存" cancel-text="取消" @ok="save">
      <div v-if="formError" class="form-error">{{ formError }}</div>
      <div class="df-field" style="margin-bottom: 12px">
        <label class="required">用户名</label>
        <Input v-model:value="form.username" :disabled="Boolean(editing)" placeholder="3-32 位字母、数字、下划线、点或短横线" />
      </div>
      <div class="df-field" style="margin-bottom: 12px">
        <label>显示名</label>
        <Input v-model:value="form.display_name" placeholder="如 李四" />
      </div>
      <div v-if="!editing" class="df-field" style="margin-bottom: 12px">
        <label class="required">初始密码</label>
        <Input.Password v-model:value="form.password" placeholder="至少 8 位；首次登录需修改" />
      </div>
      <div class="df-field" style="margin-bottom: 12px">
        <label class="required">角色</label>
        <Select v-model:value="form.role" :options="roleOptions" />
      </div>
      <div class="df-field">
        <label>状态</label>
        <div><Switch v-model:checked="form.enabled" checked-children="启用" un-checked-children="停用" /></div>
      </div>
      <div v-if="editing && editing.id === session.user?.id" class="df-hint" style="margin-top: 8px">不能停用或降级当前登录的管理员账号。</div>
    </Modal>

    <Modal v-model:open="pwdOpen" :title="`重置密码：${pwdTarget?.display_name || ''}`" :confirm-loading="pwdSaving" ok-text="确认重置" cancel-text="取消" @ok="resetPassword">
      <div class="df-field">
        <label class="required">新密码</label>
        <Input.Password v-model:value="newPwd" placeholder="至少 8 位；重置后该用户所有会话将失效" />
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
