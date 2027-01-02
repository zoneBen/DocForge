<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Button, Input, Modal, Popconfirm, Select, Table, Tag, message } from 'ant-design-vue';
import type { ColumnsType } from 'ant-design-vue/es/table';
import { customersApi, docTypesApi, templatesApi } from '@/api';
import type { CustomerDTO, DocTypeDTO, TemplateBindingDTO, TemplateDTO, TemplateVersionDTO } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';
import { formatDateTime, pageSizeLabel, templateStatusColor, templateStatusLabel } from '@/utils/format';

const route = useRoute();
const router = useRouter();
const session = useSessionStore();

const loading = ref(false);
const rows = ref<TemplateDTO[]>([]);
const docTypes = ref<DocTypeDTO[]>([]);
const customers = ref<CustomerDTO[]>([]);
const docTypeFilter = ref('');
const statusFilter = ref('');

const createOpen = ref(false);
const creating = ref(false);
const createError = ref('');
const createForm = reactive({ code: '', name: '', doc_type_id: '', copy_from: '' });

const versionsOpen = ref(false);
const versionsLoading = ref(false);
const versions = ref<TemplateVersionDTO[]>([]);
const versionTemplate = ref<TemplateDTO | null>(null);
const restoring = ref(false);

const bindings = ref<TemplateBindingDTO[]>([]);
const defaultBindingTpl = ref('');
const customerBindingId = ref('');
const customerBindingTpl = ref('');
const bindingSaving = ref(false);

const activeTemplatesOfType = computed(() => rows.value.filter((t) => t.doc_type_id === docTypeFilter.value && t.status === 'ACTIVE'));
const defaultBinding = computed(() => bindings.value.find((b) => b.doc_type_id === docTypeFilter.value && !b.customer_id));
const customerBindings = computed(() => bindings.value.filter((b) => b.doc_type_id === docTypeFilter.value && b.customer_id));

const columns: ColumnsType = [
  { title: '模板名称', dataIndex: 'name', ellipsis: true },
  { title: '编码', dataIndex: 'code', width: 210, ellipsis: true },
  { title: '单据类型', dataIndex: 'doc_type_name', width: 100 },
  { title: '纸张', dataIndex: 'page_size', width: 140 },
  { title: '版本', dataIndex: 'current_version', width: 70, align: 'center' },
  { title: '状态', dataIndex: 'status', width: 90 },
  { title: '默认', dataIndex: 'is_default', width: 70, align: 'center' },
  { title: '更新时间', dataIndex: 'updated_at', width: 150 },
  { title: '操作', dataIndex: 'actions', width: 280, fixed: 'right' },
];

async function load(): Promise<void> {
  loading.value = true;
  try {
    rows.value = await templatesApi.list(docTypeFilter.value || undefined, statusFilter.value || undefined);
    if (docTypeFilter.value) {
      bindings.value = await templatesApi.bindings(docTypeFilter.value);
      defaultBindingTpl.value = bindings.value.find((b) => b.doc_type_id === docTypeFilter.value && !b.customer_id)?.template_id || '';
    } else {
      bindings.value = [];
      defaultBindingTpl.value = '';
    }
  } catch (e) {
    message.error(describeError(e));
  } finally {
    loading.value = false;
  }
}

async function loadRefs(): Promise<void> {
  try {
    const [types, custs] = await Promise.all([docTypesApi.list(), customersApi.list({ page: 1, page_size: 200 })]);
    docTypes.value = types;
    customers.value = custs.items;
    if (!docTypeFilter.value && typeof route.query.doc_type_id === 'string' && types.some((t) => t.id === route.query.doc_type_id)) {
      docTypeFilter.value = route.query.doc_type_id;
    }
  } catch {
    // ignore
  }
}

onMounted(async () => {
  await loadRefs();
  await load();
  if (route.query.create === '1' && session.can('template.write')) {
    openCreate();
  }
});

watch([docTypeFilter, statusFilter], () => {
  void load();
});

function openCreate(): void {
  createError.value = '';
  Object.assign(createForm, { code: '', name: '', doc_type_id: docTypeFilter.value || docTypes.value[0]?.id || '', copy_from: '' });
  createOpen.value = true;
}

async function createTemplate(): Promise<void> {
  createError.value = '';
  if (!createForm.code.trim() || !createForm.name.trim() || !createForm.doc_type_id) {
    createError.value = '请填写模板编码、名称并选择单据类型';
    return;
  }
  creating.value = true;
  try {
    let model: unknown;
    if (createForm.copy_from) {
      const source = await templatesApi.get(createForm.copy_from);
      model = source.model;
    } else {
      const { blankModel } = await import('./templateDefaults');
      model = blankModel();
    }
    const created = await templatesApi.create({
      code: createForm.code.trim(),
      name: createForm.name.trim(),
      doc_type_id: createForm.doc_type_id,
      model,
      change_note: '新建模板',
      status: 'DRAFT',
    });
    message.success(`模板已创建：${created.name}`);
    createOpen.value = false;
    await router.push(`/templates/${created.id}/designer`);
  } catch (e) {
    createError.value = describeError(e);
  } finally {
    creating.value = false;
  }
}

async function activate(t: TemplateDTO): Promise<void> {
  try {
    await templatesApi.activate(t.id);
    message.success('模板已发布（ACTIVE）');
    await load();
  } catch (e) {
    message.error(describeError(e));
  }
}

async function setDefault(t: TemplateDTO): Promise<void> {
  try {
    await templatesApi.update(t.id, { is_default: true });
    message.success('已设为该单据类型的默认模板');
    await load();
  } catch (e) {
    message.error(describeError(e));
  }
}

async function remove(t: TemplateDTO): Promise<void> {
  try {
    await templatesApi.remove(t.id);
    message.success('模板已删除');
    await load();
  } catch (e) {
    message.error(describeError(e));
  }
}

async function openVersions(t: TemplateDTO): Promise<void> {
  versionTemplate.value = t;
  versionsOpen.value = true;
  versionsLoading.value = true;
  try {
    versions.value = await templatesApi.versions(t.id);
  } catch (e) {
    message.error(describeError(e));
  } finally {
    versionsLoading.value = false;
  }
}

async function restore(v: TemplateVersionDTO): Promise<void> {
  if (!versionTemplate.value) return;
  restoring.value = true;
  try {
    await templatesApi.restore(versionTemplate.value.id, v.version_no);
    message.success(`已回滚到版本 v${v.version_no}（生成新版本）`);
    versionsOpen.value = false;
    await load();
  } catch (e) {
    message.error(describeError(e));
  } finally {
    restoring.value = false;
  }
}

async function saveDefaultBinding(): Promise<void> {
  if (!docTypeFilter.value || !defaultBindingTpl.value) {
    message.warning('请选择单据类型与模板');
    return;
  }
  bindingSaving.value = true;
  try {
    bindings.value = await templatesApi.setBinding(docTypeFilter.value, undefined, defaultBindingTpl.value);
    message.success('默认模板绑定已保存');
    await load();
  } catch (e) {
    message.error(describeError(e));
  } finally {
    bindingSaving.value = false;
  }
}

async function saveCustomerBinding(): Promise<void> {
  if (!docTypeFilter.value || !customerBindingId.value || !customerBindingTpl.value) {
    message.warning('请选择客户与模板');
    return;
  }
  bindingSaving.value = true;
  try {
    bindings.value = await templatesApi.setBinding(docTypeFilter.value, customerBindingId.value, customerBindingTpl.value);
    message.success('客户专属模板已保存');
    customerBindingId.value = '';
    customerBindingTpl.value = '';
    await load();
  } catch (e) {
    message.error(describeError(e));
  } finally {
    bindingSaving.value = false;
  }
}
</script>

<template>
  <div class="page">
    <div class="page-heading">
      <div>
        <h2>模板管理</h2>
        <div class="subtitle">维护打印模板、版本与绑定；模板绑定优先级：客户专属模板 &gt; 类型默认模板 &gt; 最近更新的已发布模板。</div>
      </div>
      <Button v-if="session.can('template.write')" type="primary" @click="openCreate">＋ 新建模板</Button>
    </div>

    <div class="df-card">
      <div class="df-toolbar" style="margin-bottom: 12px">
        <span class="df-muted">单据类型</span>
        <Select v-model:value="docTypeFilter" style="width: 180px" allow-clear placeholder="全部单据类型" :options="docTypes.map((t) => ({ value: t.id, label: t.name }))" />
        <Select v-model:value="statusFilter" style="width: 130px" placeholder="全部状态" allow-clear :options="[{ value: 'ACTIVE', label: '已发布' }, { value: 'DRAFT', label: '草稿' }, { value: 'INACTIVE', label: '已停用' }]" />
      </div>
      <Table :columns="columns" :data-source="rows" :loading="loading" row-key="id" size="middle" :pagination="false" :scroll="{ x: 1280 }">
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'page_size'">
            {{ pageSizeLabel(record.page_size || '') }} · {{ record.orientation === 'LANDSCAPE' ? '横向' : '纵向' }}
          </template>
          <template v-else-if="column.dataIndex === 'status'">
            <Tag :color="templateStatusColor(record.status)">{{ templateStatusLabel(record.status) }}</Tag>
          </template>
          <template v-else-if="column.dataIndex === 'is_default'">
            <Tag v-if="record.is_default" color="blue">默认</Tag>
            <span v-else class="df-muted">-</span>
          </template>
          <template v-else-if="column.dataIndex === 'updated_at'">
            {{ formatDateTime(record.updated_at) }}
          </template>
          <template v-else-if="column.dataIndex === 'actions'">
            <div class="row-actions">
              <Button size="small" type="link" @click="router.push(`/templates/${record.id}/designer`)">
                {{ session.can('template.write') ? '设计' : '查看' }}
              </Button>
              <Button size="small" type="link" @click="openVersions(record as TemplateDTO)">版本</Button>
              <Button v-if="session.can('template.write') && record.status !== 'ACTIVE'" size="small" type="link" @click="activate(record as TemplateDTO)">发布</Button>
              <Button v-if="session.can('template.write') && record.status === 'ACTIVE' && !record.is_default" size="small" type="link" @click="setDefault(record as TemplateDTO)">设为默认</Button>
              <Popconfirm v-if="session.can('template.write')" title="确定删除该模板？历史版本将一并不可用。" @confirm="remove(record as TemplateDTO)">
                <Button size="small" type="link" danger>删除</Button>
              </Popconfirm>
            </div>
          </template>
        </template>
      </Table>
      <div v-if="!loading && rows.length === 0" class="df-empty">暂无模板，点击「新建模板」开始设计第一份打印模板。</div>
    </div>

    <div v-if="docTypeFilter" class="df-card">
      <h3 class="df-card-title">模板绑定（{{ docTypes.find((t) => t.id === docTypeFilter)?.name }}）</h3>
      <div class="bind-grid">
        <div class="bind-box">
          <div class="bind-title">类型默认模板</div>
          <div class="df-hint">未配置专属模板的客户将使用此模板；当前：{{ defaultBinding?.template_name || '未绑定（按默认标记/最近更新回退）' }}</div>
          <div class="df-toolbar" style="margin-top: 8px">
            <Select v-model:value="defaultBindingTpl" style="flex: 1; min-width: 200px" placeholder="选择已发布模板" :options="activeTemplatesOfType.map((t) => ({ value: t.id, label: `${t.name}（v${t.current_version}）` }))" />
            <Button v-if="session.can('template.write')" type="primary" :loading="bindingSaving" @click="saveDefaultBinding">保存默认绑定</Button>
          </div>
        </div>
        <div class="bind-box">
          <div class="bind-title">客户专属模板</div>
          <div class="df-hint">为特定客户指定专用模板（优先级高于类型默认模板）。</div>
          <div class="df-toolbar" style="margin-top: 8px">
            <Select
              v-model:value="customerBindingId"
              style="width: 190px"
              placeholder="选择客户"
              show-search
              option-filter-prop="label"
              :options="customers.map((c) => ({ value: c.id, label: `${c.code} ${c.name}` }))"
            />
            <Select v-model:value="customerBindingTpl" style="flex: 1; min-width: 170px" placeholder="选择已发布模板" :options="activeTemplatesOfType.map((t) => ({ value: t.id, label: t.name }))" />
            <Button v-if="session.can('template.write')" type="primary" :loading="bindingSaving" @click="saveCustomerBinding">保存专属绑定</Button>
          </div>
          <div v-if="customerBindings.length > 0" class="bind-list">
            <div v-for="b in customerBindings" :key="b.id" class="bind-row">
              <span class="df-tag-soft">{{ b.customer_name }}</span>
              <span>→ {{ b.template_name }}</span>
              <span class="df-hint">{{ b.template_status === 'ACTIVE' ? '已发布' : '未发布（不会生效）' }}</span>
            </div>
          </div>
        </div>
      </div>
    </div>

    <Modal v-model:open="createOpen" title="新建模板" width="520px" :confirm-loading="creating" ok-text="创建并设计" cancel-text="取消" @ok="createTemplate">
      <div v-if="createError" class="form-error">{{ createError }}</div>
      <div class="df-field" style="margin-bottom: 12px">
        <label class="required">模板编码</label>
        <Input v-model:value="createForm.code" placeholder="2-64 位字母、数字、下划线或短横线，如 CONTRACT_CUSTOM" />
      </div>
      <div class="df-field" style="margin-bottom: 12px">
        <label class="required">模板名称</label>
        <Input v-model:value="createForm.name" placeholder="如 销售合同（大客户版）" />
      </div>
      <div class="df-field" style="margin-bottom: 12px">
        <label class="required">所属单据类型</label>
        <Select v-model:value="createForm.doc_type_id" :options="docTypes.map((t) => ({ value: t.id, label: t.name }))" />
      </div>
      <div class="df-field">
        <label>起始内容</label>
        <Select
          v-model:value="createForm.copy_from"
          :options="[{ value: '', label: '空白 A4 模板' }, ...rows.map((t) => ({ value: t.id, label: `复制自：${t.name}（${t.doc_type_name} v${t.current_version}）` }))]"
        />
      </div>
    </Modal>

    <Modal v-model:open="versionsOpen" :title="`版本历史：${versionTemplate?.name || ''}`" width="640px" :footer="null">
      <div class="df-hint" style="margin-bottom: 8px">当前版本 v{{ versionTemplate?.current_version }}；回滚会把旧版本模型复制为新版本。</div>
      <div v-for="v in versions" :key="v.version_no" class="version-row">
        <div>
          <div class="version-no">v{{ v.version_no }} <Tag v-if="v.version_no === versionTemplate?.current_version" color="blue">当前</Tag></div>
          <div class="df-hint">{{ v.change_note || '（无变更说明）' }} · {{ v.created_by_name || '-' }} · {{ formatDateTime(v.created_at) }}</div>
        </div>
        <Button v-if="session.can('template.write') && v.version_no !== versionTemplate?.current_version" size="small" :loading="restoring" @click="restore(v)">回滚到此版本</Button>
      </div>
      <div v-if="!versionsLoading && versions.length === 0" class="df-empty">暂无版本记录</div>
    </Modal>
  </div>
</template>

<style scoped>
.row-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0;
}
.bind-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 14px;
}
.bind-box {
  border: 1px solid var(--df-border-soft);
  border-radius: 10px;
  padding: 12px 14px;
  background: #fbfcfe;
}
.bind-title {
  font-weight: 700;
  margin-bottom: 4px;
}
.bind-list {
  margin-top: 10px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.bind-row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}
.version-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 10px 4px;
  border-bottom: 1px solid var(--df-border-soft);
}
.version-no {
  font-weight: 700;
  display: flex;
  align-items: center;
  gap: 6px;
}
.form-error {
  background: #fdecec;
  color: #c03535;
  padding: 8px 12px;
  border-radius: 8px;
  margin-bottom: 12px;
  font-size: 13px;
}
@media (max-width: 1100px) {
  .bind-grid {
    grid-template-columns: 1fr;
  }
}
</style>
