<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Button, Input, Modal, Popconfirm, Select, Switch, Table, Tabs, Tag, Spin, message } from 'ant-design-vue';
import type { ColumnsType } from 'ant-design-vue/es/table';
import { customerEmployeesApi, customersApi, docTypesApi, templatesApi } from '@/api';
import type { CustomerDTO, CustomerEmployeeDTO, DocTypeDTO, TemplateBindingDTO, TemplateDTO } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';
import ClauseBindingEditor from '@/components/ClauseBindingEditor.vue';

const route = useRoute();
const router = useRouter();
const session = useSessionStore();

const customerId = computed(() => String(route.params.id));
const loading = ref(false);
const customer = ref<CustomerDTO | null>(null);
const docTypes = ref<DocTypeDTO[]>([]);
const activeTab = ref('info');

// 默认条款
const clauseTypeId = ref('');
// 专属模板
const templateTypeId = ref('');
const activeTemplates = ref<TemplateDTO[]>([]);
const bindings = ref<TemplateBindingDTO[]>([]);
const selectedTemplateId = ref('');
const savingTemplate = ref(false);

// 联系人/员工
const contacts = ref<CustomerEmployeeDTO[]>([]);
const contactsLoading = ref(false);
const contactOpen = ref(false);
const editingContact = ref<CustomerEmployeeDTO | null>(null);
const contactSaving = ref(false);
const contactError = ref('');
const contactForm = reactive({
  name: '',
  role: '销售',
  phone: '',
  email: '',
  remark: '',
  is_primary: false,
  enabled: true,
});

const contactRoleOptions = ['销售', '仓库', '老板', '财务', '采购', '行政', '其他'].map((r) => ({ value: r, label: r }));

const contactColumns: ColumnsType = [
  { title: '姓名', dataIndex: 'name', width: 140 },
  { title: '角色', dataIndex: 'role', width: 100 },
  { title: '联系电话', dataIndex: 'phone', width: 140 },
  { title: '邮箱', dataIndex: 'email', ellipsis: true },
  { title: '主联系人', dataIndex: 'is_primary', width: 90, align: 'center' },
  { title: '状态', dataIndex: 'enabled', width: 80 },
  { title: '备注', dataIndex: 'remark', ellipsis: true },
  { title: '操作', dataIndex: 'actions', width: 130, fixed: 'right' },
];

const currentTemplateBinding = computed(() => bindings.value.find((b) => b.doc_type_id === templateTypeId.value && b.customer_id === customerId.value));

async function load(): Promise<void> {
  loading.value = true;
  try {
    const [c, types] = await Promise.all([customersApi.get(customerId.value), docTypesApi.list()]);
    customer.value = c;
    docTypes.value = types;
    if (!clauseTypeId.value && types.length > 0) clauseTypeId.value = types[0].id;
    if (!templateTypeId.value && types.length > 0) templateTypeId.value = types[0].id;
    await Promise.all([loadTemplates(), loadContacts()]);
  } catch (e) {
    message.error(describeError(e));
  } finally {
    loading.value = false;
  }
}

async function loadTemplates(): Promise<void> {
  if (!templateTypeId.value) return;
  try {
    const [tpls, bnds] = await Promise.all([templatesApi.list(templateTypeId.value, 'ACTIVE'), templatesApi.bindings(templateTypeId.value)]);
    activeTemplates.value = tpls;
    bindings.value = bnds;
    selectedTemplateId.value = currentTemplateBinding.value?.template_id ?? '';
  } catch (e) {
    message.error(describeError(e));
  }
}

async function loadContacts(): Promise<void> {
  contactsLoading.value = true;
  try {
    contacts.value = await customerEmployeesApi.list(customerId.value);
  } catch (e) {
    message.error(describeError(e));
  } finally {
    contactsLoading.value = false;
  }
}

watch(templateTypeId, () => {
  void loadTemplates();
});

onMounted(load);

async function saveTemplateBinding(): Promise<void> {
  if (!selectedTemplateId.value) {
    message.warning('请选择模板');
    return;
  }
  savingTemplate.value = true;
  try {
    bindings.value = await templatesApi.setBinding(templateTypeId.value, customerId.value, selectedTemplateId.value);
    message.success('专属模板已保存');
  } catch (e) {
    message.error(describeError(e));
  } finally {
    savingTemplate.value = false;
  }
}

async function clearTemplateBinding(): Promise<void> {
  message.info('如需取消专属模板，请在「模板管理 → 绑定」中把该客户绑定改为其他模板；未绑定专属模板的客户会自动使用类型默认模板。');
}

function openCreateContact(): void {
  editingContact.value = null;
  contactError.value = '';
  Object.assign(contactForm, {
    name: '',
    role: '销售',
    phone: '',
    email: '',
    remark: '',
    is_primary: contacts.value.length === 0,
    enabled: true,
  });
  contactOpen.value = true;
}

function openEditContact(c: CustomerEmployeeDTO): void {
  editingContact.value = c;
  contactError.value = '';
  Object.assign(contactForm, {
    name: c.name,
    role: c.role || '销售',
    phone: c.phone,
    email: c.email,
    remark: c.remark,
    is_primary: c.is_primary,
    enabled: c.enabled,
  });
  contactOpen.value = true;
}

async function saveContact(): Promise<void> {
  contactError.value = '';
  if (!contactForm.name.trim()) {
    contactError.value = '联系人姓名不能为空';
    return;
  }
  contactSaving.value = true;
  try {
    const payload = {
      name: contactForm.name.trim(),
      role: contactForm.role,
      phone: contactForm.phone,
      email: contactForm.email,
      remark: contactForm.remark,
      is_primary: contactForm.is_primary,
      enabled: contactForm.enabled,
    };
    if (editingContact.value) {
      await customerEmployeesApi.update(editingContact.value.id, payload);
      message.success('联系人已更新');
    } else {
      await customerEmployeesApi.create(customerId.value, payload);
      message.success('联系人已创建');
    }
    contactOpen.value = false;
    await loadContacts();
  } catch (e) {
    contactError.value = describeError(e);
  } finally {
    contactSaving.value = false;
  }
}

async function removeContact(c: CustomerEmployeeDTO): Promise<void> {
  try {
    await customerEmployeesApi.remove(c.id);
    message.success('联系人已删除');
    await loadContacts();
  } catch (e) {
    message.error(describeError(e));
  }
}
</script>

<template>
  <div class="page">
    <div class="page-heading">
      <div>
        <h2>
          {{ customer?.name || '客户详情' }}
          <Tag v-if="customer" :color="customer.enabled ? 'green' : 'default'" style="margin-left: 8px">{{ customer.enabled ? '启用' : '停用' }}</Tag>
        </h2>
        <div class="subtitle">编码 {{ customer?.code }} · 单据统计 {{ customer?.doc_count ?? 0 }} 张</div>
      </div>
      <div class="df-toolbar">
        <Button @click="router.push({ path: '/documents', query: { customer_id: customerId } })">查看单据</Button>
        <Button @click="router.push('/customers')">返回列表</Button>
      </div>
    </div>

    <Spin :spinning="loading">
      <div class="df-card">
        <Tabs v-model:active-key="activeTab">
          <Tabs.TabPane key="info" tab="基本信息">
            <div v-if="customer" class="df-form-grid">
              <div class="info-item"><span>客户编码</span>{{ customer.code }}</div>
              <div class="info-item"><span>客户名称</span>{{ customer.name }}</div>
              <div class="info-item"><span>简称</span>{{ customer.short_name || '-' }}</div>
              <div class="info-item"><span>联系人</span>{{ customer.contact || '-' }}</div>
              <div class="info-item"><span>电话</span>{{ customer.phone || '-' }}</div>
              <div class="info-item"><span>邮箱</span>{{ customer.email || '-' }}</div>
              <div class="info-item" style="grid-column: span 2"><span>地址</span>{{ customer.address || '-' }}</div>
              <div class="info-item"><span>税号</span>{{ customer.tax_no || '-' }}</div>
              <div class="info-item"><span>开户行</span>{{ customer.bank_name || '-' }}</div>
              <div class="info-item"><span>银行账号</span>{{ customer.bank_account || '-' }}</div>
              <div class="info-item" style="grid-column: span 3"><span>内部备注</span>{{ customer.remark || '-' }}</div>
            </div>
          </Tabs.TabPane>

          <Tabs.TabPane key="contacts" tab="联系人 / 员工">
            <div class="panel-toolbar">
              <span class="df-muted">维护该客户方的多名员工/联系人及其角色（销售、仓库、老板等）；开单时可选择对方联系人，模板可用 <span v-pre>{{partner.contact}}</span>、<span v-pre>{{partner.contact_role}}</span>。</span>
              <Button v-if="session.can('masterdata.customer.edit')" type="primary" @click="openCreateContact">＋ 新建联系人</Button>
            </div>
            <Table
              :columns="contactColumns"
              :data-source="contacts"
              :loading="contactsLoading"
              row-key="id"
              size="middle"
              :pagination="false"
              :scroll="{ x: 900 }"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.dataIndex === 'role'">
                  <Tag v-if="record.role" color="blue">{{ record.role }}</Tag>
                  <span v-else class="df-muted">-</span>
                </template>
                <template v-else-if="column.dataIndex === 'is_primary'">
                  <Tag v-if="record.is_primary" color="gold">主联系人</Tag>
                  <span v-else class="df-muted">-</span>
                </template>
                <template v-else-if="column.dataIndex === 'enabled'">
                  <Tag :color="record.enabled ? 'green' : 'default'">{{ record.enabled ? '启用' : '停用' }}</Tag>
                </template>
                <template v-else-if="column.dataIndex === 'email' || column.dataIndex === 'phone' || column.dataIndex === 'remark'">
                  {{ record[column.dataIndex as string] || '-' }}
                </template>
                <template v-else-if="column.dataIndex === 'actions'">
                  <template v-if="session.can('masterdata.customer.edit')">
                    <Button size="small" type="link" @click="openEditContact(record as CustomerEmployeeDTO)">编辑</Button>
                    <Popconfirm title="确定删除该联系人？" @confirm="removeContact(record as CustomerEmployeeDTO)">
                      <Button size="small" type="link" danger>删除</Button>
                    </Popconfirm>
                  </template>
                  <span v-else class="df-hint">只读</span>
                </template>
              </template>
            </Table>
            <div v-if="!contactsLoading && contacts.length === 0" class="df-empty">暂无联系人，点击「新建联系人」添加客户方的销售、仓库、老板等角色。</div>
          </Tabs.TabPane>

          <Tabs.TabPane key="clauses" tab="默认条款">
            <div class="panel-toolbar">
              <span class="df-muted">按单据类型为该客户配置专属条款；专属组存在时整体覆盖类型默认条款组。</span>
              <Select v-model:value="clauseTypeId" style="width: 220px" :options="docTypes.map((t) => ({ value: t.id, label: t.name }))" />
            </div>
            <ClauseBindingEditor v-if="clauseTypeId" :doc-type-id="clauseTypeId" :customer-id="customerId" :can-edit="session.can('clause.write')" title="客户专属条款" />
          </Tabs.TabPane>

          <Tabs.TabPane key="templates" tab="专属模板">
            <div class="panel-toolbar">
              <span class="df-muted">为该客户在指定单据类型下指定专用打印模板（优先级高于类型默认模板）。</span>
              <Select v-model:value="templateTypeId" style="width: 220px" :options="docTypes.map((t) => ({ value: t.id, label: t.name }))" />
            </div>
            <div class="tpl-binding">
              <div class="df-field" style="max-width: 420px">
                <label>专属打印模板</label>
                <Select
                  v-model:value="selectedTemplateId"
                  style="width: 100%"
                  placeholder="选择已发布的模板"
                  allow-clear
                  :options="activeTemplates.map((t) => ({ value: t.id, label: `${t.name}（v${t.current_version}${t.is_default ? ' · 类型默认' : ''}）` }))"
                />
              </div>
              <div class="df-toolbar">
                <Button v-if="session.can('template.write')" type="primary" :loading="savingTemplate" @click="saveTemplateBinding">保存专属模板</Button>
                <Button v-if="currentTemplateBinding" @click="clearTemplateBinding">当前专属：{{ currentTemplateBinding.template_name }}</Button>
              </div>
              <div v-if="activeTemplates.length === 0" class="df-hint">该单据类型暂无已发布的模板，请先到「模板管理」发布模板。</div>
            </div>
          </Tabs.TabPane>
        </Tabs>
      </div>
    </Spin>

    <Modal v-model:open="contactOpen" :title="editingContact ? '编辑联系人' : '新建联系人'" width="560px" :confirm-loading="contactSaving" ok-text="保存" cancel-text="取消" @ok="saveContact">
      <div v-if="contactError" class="form-error">{{ contactError }}</div>
      <div class="df-form-grid two">
        <div class="df-field">
          <label class="required">姓名</label>
          <Input v-model:value="contactForm.name" placeholder="联系人姓名" />
        </div>
        <div class="df-field">
          <label>角色</label>
          <Select v-model:value="contactForm.role" :options="contactRoleOptions" />
        </div>
        <div class="df-field">
          <label>联系电话</label>
          <Input v-model:value="contactForm.phone" />
        </div>
        <div class="df-field">
          <label>邮箱</label>
          <Input v-model:value="contactForm.email" />
        </div>
        <div class="df-field">
          <label>主联系人</label>
          <div><Switch v-model:checked="contactForm.is_primary" checked-children="是" un-checked-children="否" /></div>
        </div>
        <div class="df-field">
          <label>状态</label>
          <div><Switch v-model:checked="contactForm.enabled" checked-children="启用" un-checked-children="停用" /></div>
        </div>
        <div class="df-field" style="grid-column: span 2">
          <label>备注</label>
          <Input v-model:value="contactForm.remark" />
        </div>
      </div>
    </Modal>
  </div>
</template>

<style scoped>
.info-item {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 13.5px;
}
.info-item span {
  font-size: 12px;
  color: #98a2b3;
}
.panel-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
  flex-wrap: wrap;
}
.tpl-binding {
  display: flex;
  flex-direction: column;
  gap: 12px;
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
