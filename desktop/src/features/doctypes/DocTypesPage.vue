<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';
import { Button, Input, InputNumber, Modal, Popconfirm, Select, Switch, Table, Tag, message } from 'ant-design-vue';
import type { ColumnsType } from 'ant-design-vue/es/table';
import { docTypesApi } from '@/api';
import type { CustomFieldDef, DocTypeDTO, NumberRule } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';

const router = useRouter();
const session = useSessionStore();

const loading = ref(false);
const rows = ref<DocTypeDTO[]>([]);

const modalOpen = ref(false);
const editing = ref<DocTypeDTO | null>(null);
const saving = ref(false);
const formError = ref('');
const previewNo = ref('');
const previewing = ref(false);

interface FieldRow extends CustomFieldDef {
  optionsText: string;
}

const form = reactive({
  code: '',
  name: '',
  enabled: true,
  sort_no: 100,
  rule: { prefix: '', date_format: 'yyyyMMdd', width: 4, reset: 'MONTH' } as NumberRule,
  fields: [] as FieldRow[],
});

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
  { title: '类型名称', dataIndex: 'name', width: 140 },
  { title: '来源', dataIndex: 'builtin', width: 80 },
  { title: '状态', dataIndex: 'enabled', width: 80 },
  { title: '单号规则', dataIndex: 'number_rule' },
  { title: '自定义字段', dataIndex: 'custom_fields', width: 140 },
  { title: '排序', dataIndex: 'sort_no', width: 70, align: 'center' },
  { title: '操作', dataIndex: 'actions', width: 240, fixed: 'right' },
];

function ruleSummary(rule: NumberRule): string {
  const date = rule.date_format || '';
  return `${rule.prefix || '(无前缀)'}${date ? ` + ${date}` : ''} + ${rule.width} 位流水（${resetLabels[rule.reset] || rule.reset}）`;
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

function openCreate(): void {
  editing.value = null;
  formError.value = '';
  previewNo.value = '';
  Object.assign(form, { code: '', name: '', enabled: true, sort_no: 100, rule: { prefix: '', date_format: 'yyyyMMdd', width: 4, reset: 'MONTH' }, fields: [] });
  modalOpen.value = true;
}

function openEdit(t: DocTypeDTO): void {
  editing.value = t;
  formError.value = '';
  previewNo.value = '';
  Object.assign(form, {
    code: t.code,
    name: t.name,
    enabled: t.enabled,
    sort_no: t.sort_no,
    rule: { ...t.number_rule },
    fields: (t.custom_fields || []).map((f) => ({ ...f, optionsText: (f.options || []).join(',') })),
  });
  modalOpen.value = true;
}

function addField(): void {
  form.fields = [...form.fields, { key: '', label: '', type: 'text', required: false, default: '', options: [], optionsText: '' }];
}

function removeField(index: number): void {
  form.fields = form.fields.filter((_, i) => i !== index);
}

function buildPayload(): Record<string, unknown> {
  return {
    code: form.code.trim(),
    name: form.name.trim(),
    enabled: form.enabled,
    sort_no: form.sort_no ?? 100,
    number_rule: { ...form.rule },
    custom_fields: form.fields.map((f) => ({
      key: f.key.trim(),
      label: f.label.trim(),
      type: f.type,
      required: Boolean(f.required),
      default: f.default || '',
      options: f.type === 'select' ? f.optionsText.split(/[,，]/).map((s) => s.trim()).filter(Boolean) : undefined,
    })),
  };
}

async function save(): Promise<void> {
  formError.value = '';
  if (!form.name.trim()) {
    formError.value = '请填写类型名称';
    return;
  }
  if (!editing.value && !form.code.trim()) {
    formError.value = '请填写类型编码';
    return;
  }
  saving.value = true;
  try {
    const payload = buildPayload();
    if (editing.value) {
      await docTypesApi.update(editing.value.id, payload);
      message.success('单据类型已更新');
    } else {
      await docTypesApi.create(payload);
      message.success('单据类型已创建');
    }
    modalOpen.value = false;
    await load();
  } catch (e) {
    formError.value = describeError(e);
  } finally {
    saving.value = false;
  }
}

async function previewNext(t: DocTypeDTO): Promise<void> {
  previewing.value = true;
  try {
    const res = await docTypesApi.nextNumberPreview(t.id);
    message.info(`下一个单号预览：${res.doc_no}`);
  } catch (e) {
    message.error(describeError(e));
  } finally {
    previewing.value = false;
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
</script>

<template>
  <div class="page">
    <div class="page-heading">
      <div>
        <h2>单据类型</h2>
        <div class="subtitle">配置单号规则与自定义字段；内置类型可改名、停用但不可删除。</div>
      </div>
      <Button v-if="session.can('doc_type.manage')" type="primary" @click="openCreate">＋ 新建单据类型</Button>
    </div>

    <div class="df-card">
      <Table :columns="columns" :data-source="rows" :loading="loading" row-key="id" size="middle" :pagination="false" :scroll="{ x: 1080 }">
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
          <template v-else-if="column.dataIndex === 'custom_fields'">
            {{ record.custom_fields?.length || 0 }} 个
          </template>
          <template v-else-if="column.dataIndex === 'actions'">
            <div class="row-actions">
              <Button v-if="session.can('doc_type.manage')" size="small" type="link" @click="openEdit(record as DocTypeDTO)">编辑</Button>
              <Button size="small" type="link" :loading="previewing" @click="previewNext(record as DocTypeDTO)">单号预览</Button>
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

    <Modal v-model:open="modalOpen" :title="editing ? `编辑单据类型：${editing.name}` : '新建单据类型'" width="760px" :confirm-loading="saving" ok-text="保存" cancel-text="取消" @ok="save">
      <div v-if="formError" class="form-error">{{ formError }}</div>
      <div class="df-form-grid two">
        <div class="df-field">
          <label class="required">类型编码</label>
          <Input v-model:value="form.code" :disabled="Boolean(editing)" placeholder="大写字母/数字/下划线，如 DELIVERY_NOTE" />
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

      <div class="section-label" style="display: flex; align-items: center; justify-content: space-between">
        <span>自定义字段（模板中通过 <code v-pre>{{document.custom.字段键}}</code> 引用）</span>
        <Button size="small" type="dashed" @click="addField">＋ 添加字段</Button>
      </div>
      <div v-if="form.fields.length === 0" class="df-hint">暂无自定义字段。</div>
      <div v-for="(f, index) in form.fields" :key="index" class="field-row">
        <Input v-model:value="f.key" placeholder="字段键（小写英文）" style="width: 130px" />
        <Input v-model:value="f.label" placeholder="显示名称" style="width: 120px" />
        <Select v-model:value="f.type" :options="fieldTypeOptions" style="width: 116px" />
        <Input v-if="f.type === 'select'" v-model:value="f.optionsText" placeholder="选项，用逗号分隔" style="flex: 1; min-width: 120px" />
        <Input v-else v-model:value="f.default" placeholder="默认值（可选）" style="flex: 1; min-width: 120px" />
        <label class="req-toggle"><Switch v-model:checked="f.required" size="small" /> 必填</label>
        <Button size="small" danger @click="removeField(index)">删除</Button>
      </div>
      <div v-if="previewNo" class="df-hint">下一个单号：{{ previewNo }}</div>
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
.rule-text {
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
</style>
