<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';
import {
  Button,
  Checkbox,
  Input,
  InputNumber,
  Modal,
  Popconfirm,
  Select,
  Steps,
  Switch,
  Table,
  Tag,
  message,
} from 'ant-design-vue';
import type { ColumnsType } from 'ant-design-vue/es/table';
import { docTypesApi, templatesApi } from '@/api';
import type { CustomFieldDef, DocTypeDTO, InfoSchema, NumberRule, TemplateDTO, VariableInfo } from '@/api/types';
import { generateTemplateFromSchema } from '@/features/templates/templateDefaults';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';
import { templateStatusColor, templateStatusLabel } from '@/utils/format';

const router = useRouter();
const session = useSessionStore();

const loading = ref(false);
const rows = ref<DocTypeDTO[]>([]);

// ---- wizard state ----
const wizardOpen = ref(false);
const wizardStep = ref(0);
const editingType = ref<DocTypeDTO | null>(null);
const savedTypeId = ref('');
const wizardError = ref('');
const savingType = ref(false);
const generating = ref(false);

const form = reactive({
  code: '',
  name: '',
  enabled: true,
  sort_no: 100,
  rule: { prefix: '', date_format: 'yyyyMMdd', width: 4, reset: 'MONTH' } as NumberRule,
});

interface FieldRow extends CustomFieldDef {
  optionsText: string;
}

const customerFieldOptions = [
  { key: 'name', label: '客户名称' },
  { key: 'short_name', label: '客户简称' },
  { key: 'code', label: '客户编码' },
  { key: 'contact', label: '联系人' },
  { key: 'phone', label: '联系电话' },
  { key: 'email', label: '邮箱' },
  { key: 'address', label: '地址' },
  { key: 'tax_no', label: '税号' },
  { key: 'bank_name', label: '开户行' },
  { key: 'bank_account', label: '银行账号' },
];
const itemColumnOptions = [
  { key: 'line_no', label: '序号' },
  { key: 'product_code', label: '商品编码' },
  { key: 'product_name', label: '商品名称' },
  { key: 'spec', label: '规格' },
  { key: 'unit_name', label: '单位' },
  { key: 'quantity', label: '数量' },
  { key: 'unit_price', label: '单价' },
  { key: 'amount', label: '金额' },
  { key: 'remark', label: '备注' },
];
const requiredItemColumns = new Set(['product_name', 'quantity', 'unit_price']);

const schema = reactive<InfoSchema>({
  customer_fields: customerFieldOptions.map((o) => o.key),
  employee: true,
  customer_employee: true,
  items: true,
  item_columns: itemColumnOptions.map((o) => o.key),
  clauses: true,
  remark: true,
});

const fieldRows = ref<FieldRow[]>([]);

// step 3 (template design) state
const stepTemplates = ref<TemplateDTO[]>([]);
const stepVariables = ref<VariableInfo[]>([]);
const stepLoading = ref(false);

const resetLabels: Record<string, string> = { NEVER: '不重置', YEAR: '按年重置', MONTH: '按月重置' };
const dateFormatOptions = [
  { value: 'yyyyMM', label: 'yyyyMM（如 202701）' },
  { value: 'yyyyMMdd', label: 'yyyyMMdd（如 20270105）' },
  { value: 'yyyy', label: 'yyyy（如 2027）' },
  { value: '', label: '无日期' },
];
const fieldTypeOptions = [
  { value: 'text', label: '单行文本' },
  { value: 'textarea', label: '多行文本' },
  { value: 'number', label: '数字' },
  { value: 'date', label: '日期' },
  { value: 'select', label: '下拉选择' },
  { value: 'checkbox', label: '是/否勾选' },
];

const columns: ColumnsType = [
  { title: '编码', dataIndex: 'code', width: 150 },
  { title: '类型名称', dataIndex: 'name', width: 130 },
  { title: '来源', dataIndex: 'builtin', width: 76 },
  { title: '状态', dataIndex: 'enabled', width: 76 },
  { title: '单号规则', dataIndex: 'number_rule' },
  { title: '填写信息', dataIndex: 'schema', width: 230 },
  { title: '排序', dataIndex: 'sort_no', width: 64, align: 'center' },
  { title: '操作', dataIndex: 'actions', width: 250, fixed: 'right' },
];

const variableGroups = computed(() => {
  const groups = new Map<string, VariableInfo[]>();
  for (const v of stepVariables.value) {
    const list = groups.get(v.group) || [];
    list.push(v);
    groups.set(v.group, list);
  }
  return Array.from(groups.entries()).map(([group, items]) => ({ group, items }));
});

function ruleSummary(rule: NumberRule): string {
  const date = rule.date_format || '';
  return `${rule.prefix || '(无前缀)'}${date ? ` + ${date}` : ''} + ${rule.width} 位流水（${resetLabels[rule.reset] || rule.reset}）`;
}

function schemaSummary(s: InfoSchema): string {
  if (!s) return '-';
  const parts: string[] = [];
  if (s.customer_fields?.length) parts.push(`客户${s.customer_fields.length}项`);
  if (s.employee) parts.push('员工');
  if (s.customer_employee) parts.push('客户联系人');
  if (s.items) parts.push(`明细${s.item_columns?.length || 0}列`);
  if (s.clauses) parts.push('条款');
  if (s.remark) parts.push('备注');
  return parts.join(' · ') || '仅基本信息';
}

async function load(): Promise<void> {
  loading.value = true;
  try {
    rows.value = await docTypesApi.list();
  } catch (e) {
    message.error(describeError(e));
  } finally {
    loading.value = false;
  }
}

onMounted(load);

function applySchema(s: InfoSchema | undefined): void {
  const def: InfoSchema = {
    customer_fields: customerFieldOptions.map((o) => o.key),
    employee: true,
    customer_employee: true,
    items: true,
    item_columns: itemColumnOptions.map((o) => o.key),
    clauses: true,
    remark: true,
  };
  const src = s || def;
  schema.customer_fields = [...(src.customer_fields || [])];
  schema.employee = Boolean(src.employee);
  schema.customer_employee = Boolean(src.customer_employee);
  schema.items = src.items !== false;
  schema.item_columns = [...(src.item_columns || [])];
  schema.clauses = src.clauses !== false;
  schema.remark = src.remark !== false;
}

function openCreate(): void {
  editingType.value = null;
  savedTypeId.value = '';
  wizardStep.value = 0;
  wizardError.value = '';
  stepTemplates.value = [];
  stepVariables.value = [];
  Object.assign(form, { code: '', name: '', enabled: true, sort_no: 100, rule: { prefix: '', date_format: 'yyyyMMdd', width: 4, reset: 'MONTH' } });
  applySchema(undefined);
  fieldRows.value = [];
  wizardOpen.value = true;
}

function openEdit(t: DocTypeDTO): void {
  editingType.value = t;
  savedTypeId.value = t.id;
  wizardStep.value = 0;
  wizardError.value = '';
  stepTemplates.value = [];
  stepVariables.value = [];
  Object.assign(form, {
    code: t.code,
    name: t.name,
    enabled: t.enabled,
    sort_no: t.sort_no,
    rule: { ...t.number_rule },
  });
  applySchema(t.schema);
  fieldRows.value = (t.custom_fields || []).map((f) => ({ ...f, optionsText: (f.options || []).join(',') }));
  wizardOpen.value = true;
}

function addField(): void {
  fieldRows.value = [...fieldRows.value, { key: '', label: '', type: 'text', required: false, default: '', options: [], optionsText: '' }];
}

function removeField(index: number): void {
  fieldRows.value = fieldRows.value.filter((_, i) => i !== index);
}

function nextFromStep0(): void {
  wizardError.value = '';
  if (!form.name.trim()) {
    wizardError.value = '请填写类型名称';
    return;
  }
  if (!editingType.value && !form.code.trim()) {
    wizardError.value = '请填写类型编码';
    return;
  }
  wizardStep.value = 1;
}

function validateSchemaStep(): string {
  if (schema.items) {
    for (const req of requiredItemColumns) {
      if (!schema.item_columns.includes(req)) {
        const label = itemColumnOptions.find((o) => o.key === req)?.label || req;
        return `启用商品明细时必须保留「${label}」列`;
      }
    }
  }
  const seen = new Set<string>();
  for (const f of fieldRows.value) {
    const key = f.key.trim();
    if (!key) return '自定义字段的字段键不能为空';
    if (seen.has(key)) return `自定义字段键重复：${key}`;
    seen.add(key);
    if (!f.label.trim()) return `自定义字段 ${key} 缺少显示名称`;
  }
  return '';
}

function buildPayload(): Record<string, unknown> {
  const normalizedSchema: InfoSchema = {
    customer_fields: customerFieldOptions.map((o) => o.key).filter((k) => schema.customer_fields.includes(k)),
    employee: schema.employee,
    customer_employee: schema.customer_employee,
    items: schema.items,
    item_columns: schema.items ? itemColumnOptions.map((o) => o.key).filter((k) => schema.item_columns.includes(k)) : [],
    clauses: schema.clauses,
    remark: schema.remark,
  };
  return {
    code: form.code.trim(),
    name: form.name.trim(),
    enabled: form.enabled,
    sort_no: form.sort_no ?? 100,
    number_rule: { ...form.rule },
    schema: normalizedSchema,
    custom_fields: fieldRows.value.map((f) => ({
      key: f.key.trim(),
      label: f.label.trim(),
      type: f.type,
      required: Boolean(f.required),
      default: f.default || '',
      options: f.type === 'select' ? f.optionsText.split(/[,，]/).map((s) => s.trim()).filter(Boolean) : undefined,
    })),
  };
}

async function saveCurrentType(): Promise<DocTypeDTO | null> {
  savingType.value = true;
  wizardError.value = '';
  try {
    const payload = buildPayload();
    let saved: DocTypeDTO;
    if (savedTypeId.value) {
      saved = await docTypesApi.update(savedTypeId.value, payload);
    } else {
      saved = await docTypesApi.create(payload);
    }
    savedTypeId.value = saved.id;
    editingType.value = saved;
    return saved;
  } catch (e) {
    wizardError.value = describeError(e);
    return null;
  } finally {
    savingType.value = false;
  }
}

async function nextFromStep1(): Promise<void> {
  wizardError.value = validateSchemaStep();
  if (wizardError.value) return;
  const saved = await saveCurrentType();
  if (!saved) return;
  wizardStep.value = 2;
  void loadStep2();
}

async function loadStep2(): Promise<void> {
  if (!savedTypeId.value) return;
  stepLoading.value = true;
  try {
    const [tpls, vars] = await Promise.all([templatesApi.list(savedTypeId.value), templatesApi.variables(savedTypeId.value)]);
    stepTemplates.value = tpls;
    stepVariables.value = vars.items;
  } catch (e) {
    wizardError.value = describeError(e);
  } finally {
    stepLoading.value = false;
  }
}

function backStep(): void {
  wizardError.value = '';
  if (wizardStep.value > 0) wizardStep.value -= 1;
}

async function generateDefaultTemplate(): Promise<void> {
  if (!savedTypeId.value) return;
  wizardError.value = '';
  generating.value = true;
  try {
    const payload = buildPayload();
    const info = payload.schema as InfoSchema;
    const model = generateTemplateFromSchema(info, form.name);
    const hasActiveDefault = stepTemplates.value.some((t) => t.is_default && t.status === 'ACTIVE');
    const baseCode = `${form.code.trim().toUpperCase()}_TPL`.slice(0, 58);
    let created: TemplateDTO | null = null;
    let lastErr: unknown = null;
    for (let i = 0; i < 20 && !created; i += 1) {
      const code = i === 0 ? baseCode : `${baseCode}_${i + 1}`;
      try {
        created = await templatesApi.create({
          code,
          name: `${form.name.trim()}默认模板`,
          doc_type_id: savedTypeId.value,
          model,
          change_note: '按所选信息生成',
          status: 'ACTIVE',
          is_default: !hasActiveDefault,
        });
      } catch (e) {
        lastErr = e;
        const msg = describeError(e);
        if (!msg.includes('已存在')) throw e;
      }
    }
    if (!created) throw lastErr;
    message.success(`已生成默认模板并进入模板设计`);
    wizardOpen.value = false;
    await router.push(`/templates/${created.id}/designer`);
  } catch (e) {
    wizardError.value = describeError(e);
  } finally {
    generating.value = false;
  }
}

function openDesigner(tpl: TemplateDTO): void {
  wizardOpen.value = false;
  void router.push(`/templates/${tpl.id}/designer`);
}

function finishWizard(): void {
  wizardOpen.value = false;
  void load();
}

async function previewNext(t: DocTypeDTO): Promise<void> {
  try {
    const res = await docTypesApi.nextNumberPreview(t.id);
    message.info(`下一个单号预览：${res.doc_no}`);
  } catch (e) {
    message.error(describeError(e));
  }
}

async function remove(t: DocTypeDTO): Promise<void> {
  try {
    await docTypesApi.remove(t.id);
    message.success('单据类型已删除');
    await load();
  } catch (e) {
    message.error(describeError(e));
  }
}

const itemColumnCheckboxOptions = computed(() =>
  itemColumnOptions.map((o) => ({ ...o, disabled: requiredItemColumns.has(o.key) })),
);
</script>

<template>
  <div class="page">
    <div class="page-heading">
      <div>
        <h2>单据类型</h2>
        <div class="subtitle">统一流程：① 创建单据类型 → ② 选择需要填写的信息（客户信息、员工、商品明细等）→ ③ 模板设计（变量自动来自所选信息）。</div>
      </div>
      <Button v-if="session.can('doc_type.manage')" type="primary" @click="openCreate">＋ 新建单据类型</Button>
    </div>

    <div class="df-card">
      <Table :columns="columns" :data-source="rows" :loading="loading" row-key="id" size="middle" :pagination="false" :scroll="{ x: 1180 }">
        <template #bodyCell="{ column, record }">
          <template v-if="column.dataIndex === 'builtin'">
            <Tag :color="record.builtin ? 'blue' : 'default'">{{ record.builtin ? '内置' : '自定义' }}</Tag>
          </template>
          <template v-else-if="column.dataIndex === 'enabled'">
            <Tag :color="record.enabled ? 'green' : 'default'">{{ record.enabled ? '启用' : '停用' }}</Tag>
          </template>
          <template v-else-if="column.dataIndex === 'number_rule'">
            <span class="rule-text">{{ ruleSummary(record.number_rule) }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'schema'">
            <span class="schema-text">{{ schemaSummary((record as DocTypeDTO).schema) }}</span>
          </template>
          <template v-else-if="column.dataIndex === 'actions'">
            <div class="row-actions">
              <Button v-if="session.can('doc_type.manage')" size="small" type="link" @click="openEdit(record as DocTypeDTO)">编辑 / 设计流程</Button>
              <Button size="small" type="link" @click="previewNext(record as DocTypeDTO)">单号预览</Button>
              <Button size="small" type="link" @click="router.push({ path: '/clause-bindings', query: { doc_type_id: record.id } })">默认条款</Button>
              <Button size="small" type="link" @click="router.push({ path: '/templates', query: { doc_type_id: record.id } })">模板</Button>
              <Popconfirm v-if="session.can('doc_type.manage') && !record.builtin" title="确定删除该单据类型？已有单据的类型只能停用。" @confirm="remove(record as DocTypeDTO)">
                <Button size="small" type="link" danger>删除</Button>
              </Popconfirm>
            </div>
          </template>
        </template>
      </Table>
    </div>

    <Modal v-model:open="wizardOpen" :title="editingType ? `单据类型配置：${editingType.name}` : '新建单据类型'" width="860px" :footer="null" :mask-closable="false">
      <Steps :current="wizardStep" size="small" style="margin-bottom: 18px">
        <Steps.Step title="基本信息" description="名称与单号规则" />
        <Steps.Step title="选择需要填写的信息" description="客户 / 员工 / 商品等" />
        <Steps.Step title="模板设计" description="使用所选信息的变量" />
      </Steps>

      <div v-if="wizardError" class="form-error">{{ wizardError }}</div>

      <!-- Step 1 -->
      <div v-if="wizardStep === 0">
        <div class="df-form-grid two">
          <div class="df-field">
            <label class="required">类型编码</label>
            <Input v-model:value="form.code" :disabled="Boolean(editingType)" placeholder="大写字母/数字/下划线，如 DELIVERY_NOTE" />
          </div>
          <div class="df-field">
            <label class="required">类型名称</label>
            <Input v-model:value="form.name" placeholder="如 送货单" />
          </div>
          <div class="df-field">
            <label>排序</label>
            <InputNumber v-model:value="form.sort_no" style="width: 100%" :min="0" :max="9999" />
          </div>
          <div class="df-field">
            <label>状态</label>
            <div><Switch v-model:checked="form.enabled" checked-children="启用" un-checked-children="停用" /></div>
          </div>
        </div>

        <div class="section-label">单号规则</div>
        <div class="df-form-grid four">
          <div class="df-field">
            <label>前缀</label>
            <Input v-model:value="form.rule.prefix" placeholder="如 HT" />
          </div>
          <div class="df-field">
            <label>日期格式</label>
            <Select v-model:value="form.rule.date_format" :options="dateFormatOptions" />
          </div>
          <div class="df-field">
            <label>流水位数</label>
            <InputNumber v-model:value="form.rule.width" style="width: 100%" :min="1" :max="10" />
          </div>
          <div class="df-field">
            <label>重置周期</label>
            <Select v-model:value="form.rule.reset" :options="Object.entries(resetLabels).map(([value, label]) => ({ value, label }))" />
          </div>
        </div>
        <div class="df-hint" style="margin-top: 6px">单号由「前缀 + 日期 + - + 流水号」组成，例如 HT202701-0001。</div>

        <div class="wizard-foot">
          <Button @click="wizardOpen = false">取消</Button>
          <Button type="primary" @click="nextFromStep0">下一步：选择需要填写的信息</Button>
        </div>
      </div>

      <!-- Step 2 -->
      <div v-else-if="wizardStep === 1">
        <div class="info-block">
          <div class="info-title">客户信息（客户方）</div>
          <div class="df-hint" style="margin-bottom: 8px">勾选单据上需要展示/打印的客户信息字段；模板设计器只会提供勾选字段对应的变量（如 <code v-pre>{{partner.name}}</code>）。</div>
          <Checkbox.Group v-model:value="schema.customer_fields" :options="customerFieldOptions.map((o) => ({ value: o.key, label: o.label }))" class="checkbox-grid" />
        </div>

        <div class="info-block">
          <div class="info-title">员工 / 联系人</div>
          <div class="check-row">
            <Checkbox v-model:checked="schema.employee">本公司经手员工（销售、仓库、老板等，模板变量 <code v-pre>{{employee.name}}</code> / <code v-pre>{{employee.role}}</code> / <code v-pre>{{employee.phone}}</code>）</Checkbox>
          </div>
          <div class="check-row">
            <Checkbox v-model:checked="schema.customer_employee">客户方联系人 / 员工选择（模板变量 <code v-pre>{{partner.contact}}</code> / <code v-pre>{{partner.contact_role}}</code> / <code v-pre>{{partner.phone}}</code>）</Checkbox>
          </div>
        </div>

        <div class="info-block">
          <div class="info-title">
            <Checkbox v-model:checked="schema.items">商品明细</Checkbox>
          </div>
          <div class="df-hint" style="margin-bottom: 8px">勾选单据明细表需要填写的列；模板中可用 <code v-pre>{{document.lines.字段}}</code> 及明细表区块。商品名称、数量、单价为必填列。</div>
          <Checkbox.Group v-model:value="schema.item_columns" :options="itemColumnCheckboxOptions.map((o) => ({ value: o.key, label: o.label, disabled: !schema.items || o.disabled }))" class="checkbox-grid" />
        </div>

        <div class="info-block">
          <div class="info-title">其他信息</div>
          <div class="check-row">
            <Checkbox v-model:checked="schema.clauses">条款（单据内可增删改，模板可用条款区块与 <code v-pre>{{document.clauses.字段}}</code>）</Checkbox>
          </div>
          <div class="check-row">
            <Checkbox v-model:checked="schema.remark">单据备注（模板变量 <code v-pre>{{document.remark}}</code>）</Checkbox>
          </div>
        </div>

        <div class="info-block">
          <div class="info-title" style="display: flex; align-items: center; justify-content: space-between">
            <span>自定义字段</span>
            <Button size="small" type="dashed" @click="addField">＋ 添加字段</Button>
          </div>
          <div class="df-hint" style="margin-bottom: 6px">模板中通过 <code v-pre>{{document.custom.字段键}}</code> 引用。</div>
          <div v-if="fieldRows.length === 0" class="df-hint">暂无自定义字段。</div>
          <div v-for="(f, index) in fieldRows" :key="index" class="field-row">
            <Input v-model:value="f.key" placeholder="字段键（小写英文）" style="width: 120px" />
            <Input v-model:value="f.label" placeholder="显示名称" style="width: 110px" />
            <Select v-model:value="f.type" :options="fieldTypeOptions" style="width: 106px" />
            <Input v-if="f.type === 'select'" v-model:value="f.optionsText" placeholder="选项，用逗号分隔" style="flex: 1; min-width: 100px" />
            <Input v-else v-model:value="f.default" placeholder="默认值（可选）" style="flex: 1; min-width: 100px" />
            <label class="req-toggle"><Switch v-model:checked="f.required" size="small" /> 必填</label>
            <Button size="small" danger @click="removeField(index)">删除</Button>
          </div>
        </div>

        <div class="wizard-foot">
          <Button @click="backStep">上一步</Button>
          <div>
            <Button style="margin-right: 8px" :loading="savingType" @click="saveCurrentType().then((s) => s && finishWizard())">仅保存</Button>
            <Button type="primary" :loading="savingType" @click="nextFromStep1">下一步：模板设计</Button>
          </div>
        </div>
      </div>

      <!-- Step 3 -->
      <div v-else>
        <div class="info-block">
          <div class="info-title">可用的模板变量（来自第二步勾选的信息）</div>
          <div v-if="stepLoading" class="df-hint">正在读取变量…</div>
          <div v-else-if="variableGroups.length === 0" class="df-hint">暂无变量。</div>
          <div v-for="g in variableGroups" :key="g.group" class="var-group">
            <span class="var-group-name">{{ g.group }}</span>
            <span v-for="v in g.items" :key="v.path" class="df-tag-soft gray var-chip" :title="v.label">{{ v.path }}</span>
          </div>
        </div>

        <div class="info-block">
          <div class="info-title">模板设计</div>
          <div class="df-hint" style="margin-bottom: 10px">
            可一键按所选信息生成默认模板（只引用上述变量，可直接进入可视化设计器继续调整），也可新建空白模板或编辑已有模板。
          </div>
          <div class="df-toolbar" style="margin-bottom: 12px">
            <Button v-if="session.can('template.write')" type="primary" :loading="generating" @click="generateDefaultTemplate">按所选信息生成默认模板并进入设计器</Button>
            <Button @click="wizardOpen = false; router.push({ path: '/templates', query: { doc_type_id: savedTypeId, create: '1' } })">在模板管理中新建空白模板</Button>
          </div>
          <div v-if="stepTemplates.length === 0" class="df-hint">该单据类型还没有模板。</div>
          <div v-for="t in stepTemplates" :key="t.id" class="tpl-row">
            <div>
              <div class="tpl-name">{{ t.name }}
                <Tag :color="templateStatusColor(t.status)" style="margin-left: 6px">{{ templateStatusLabel(t.status) }}</Tag>
                <Tag v-if="t.is_default" color="blue">默认</Tag>
              </div>
              <div class="df-hint">{{ t.code }} · v{{ t.current_version }} · {{ t.page_size }}</div>
            </div>
            <Button size="small" type="primary" ghost @click="openDesigner(t)">{{ session.can('template.write') ? '进入设计器' : '查看模板' }}</Button>
          </div>
        </div>

        <div class="wizard-foot">
          <Button @click="backStep">上一步</Button>
          <Button type="primary" @click="finishWizard">完成</Button>
        </div>
      </div>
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
.rule-text,
.schema-text {
  font-size: 13px;
}
.form-error {
  background: #fdecec;
  color: #c03535;
  padding: 8px 12px;
  border-radius: 8px;
  margin-bottom: 12px;
  font-size: 13px;
}
.section-label {
  font-size: 13px;
  font-weight: 700;
  margin: 16px 0 8px;
  padding-left: 8px;
  border-left: 3px solid var(--df-primary);
}
.info-block {
  border: 1px solid var(--df-border-soft);
  border-radius: 10px;
  padding: 12px 14px;
  margin-bottom: 12px;
  background: #fbfcfe;
}
.info-title {
  font-size: 13.5px;
  font-weight: 700;
  margin-bottom: 8px;
  color: #1c2430;
}
.checkbox-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 6px 10px;
}
.check-row {
  margin-bottom: 6px;
  font-size: 13px;
}
.check-row :deep(.ant-checkbox-wrapper),
.checkbox-grid :deep(.ant-checkbox-wrapper) {
  font-size: 13px;
  white-space: normal;
}
.field-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
  flex-wrap: wrap;
}
.req-toggle {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: #667085;
}
.wizard-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 16px;
  padding-top: 12px;
  border-top: 1px solid var(--df-border-soft);
}
.var-group {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
  margin-bottom: 6px;
}
.var-group-name {
  font-size: 12px;
  color: #667085;
  min-width: 110px;
  font-family: Consolas, monospace;
}
.var-chip {
  font-size: 11.5px;
  height: 20px;
  padding: 0 6px;
}
.tpl-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  border: 1px solid var(--df-border-soft);
  border-radius: 8px;
  padding: 8px 12px;
  margin-bottom: 8px;
  background: #ffffff;
}
.tpl-name {
  font-weight: 600;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
}
</style>
