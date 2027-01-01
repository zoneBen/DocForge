<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import {
  Alert,
  Button,
  Input,
  Modal,
  Select,
  Spin,
  Tag,
  message,
} from 'ant-design-vue';
import {
  clausesApi,
  customersApi,
  docTypesApi,
  documentsApi,
  priceMemoryApi,
  productsApi,
  templatesApi,
} from '@/api';
import type { ClauseDTO, CustomerDTO, DocTypeDTO, DocumentDTO, ProductDTO, TemplateDTO } from '@/api/types';
import { ApiError } from '@/api/client';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';
import { formatMoney, formatQty, statusColor, statusLabel } from '@/utils/format';
import { renderDocumentPdf } from '@/utils/pdf';
import { amountCN } from '@/utils/rmb';
import PdfPreview from '@/components/PdfPreview.vue';

type LineSource = 'AUTO' | 'MANUAL' | 'EMPTY';

interface EditLine {
  key: number;
  productId: string;
  productCode: string;
  productName: string;
  spec: string;
  unitName: string;
  quantity: string;
  unitPrice: string;
  remark: string;
  source: LineSource;
}

interface EditClause {
  key: number;
  clauseId: string;
  title: string;
  content: string;
}

const route = useRoute();
const router = useRouter();
const session = useSessionStore();

const docId = String(route.params.id);
const loading = ref(true);
const saving = ref(false);
const confirming = ref(false);
const loadError = ref('');
const actionError = ref('');
const doc = ref<DocumentDTO | null>(null);
const docType = ref<DocTypeDTO | null>(null);
const templates = ref<TemplateDTO[]>([]);
const customers = ref<CustomerDTO[]>([]);
const products = ref<ProductDTO[]>([]);
const libraryClauses = ref<ClauseDTO[]>([]);

const lines = ref<EditLine[]>([]);
const clauses = ref<EditClause[]>([]);
const header = reactive({
  title: '',
  doc_date: '',
  customer_id: '',
  template_id: '',
  remark: '',
  custom_fields: {} as Record<string, string>,
});
const clausesTouched = ref(false);
const templateTouched = ref(false);
const customerNotice = ref('');

const pickerOpen = ref(false);
const pickedIds = ref<string[]>([]);

const previewBytes = ref<Uint8Array | null>(null);
const previewLoading = ref(false);
const previewStale = ref(false);
const previewInfo = ref('');

const clauseContentPlaceholder = '条款正文（支持换行与 {{doc.no}} / {{doc.date}} 等占位符）';
let lineKeySeq = 1;
let clauseKeySeq = 1;

const customer = computed(() => customers.value.find((c) => c.id === header.customer_id) || null);
const customFields = computed(() => docType.value?.custom_fields || []);

const totalQty = computed(() =>
  lines.value.reduce((sum, l) => {
    const q = Number(l.quantity);
    return sum + (Number.isFinite(q) ? q : 0);
  }, 0),
);
const totalAmount = computed(() =>
  lines.value.reduce((sum, l) => {
    const q = Number(l.quantity);
    const p = Number(l.unitPrice);
    if (!Number.isFinite(q) || !Number.isFinite(p)) return sum;
    return sum + Math.round(q * p * 100) / 100;
  }, 0),
);
const totalAmountCn = computed(() => amountCN(totalAmount.value));

const editable = computed(() => doc.value?.status === 'DRAFT');
const canEdit = computed(() => session.can('document.edit') && editable.value);

function toEditLine(l: {
  product_id?: string;
  product_code: string;
  product_name: string;
  spec: string;
  unit_name: string;
  quantity: string;
  unit_price: string;
  remark: string;
}): EditLine {
  const hasPrice = l.unit_price !== undefined && l.unit_price !== '' && Number(l.unit_price) !== 0;
  const hasRemark = Boolean(l.remark);
  let source: LineSource = 'EMPTY';
  if (l.product_id && (hasPrice || hasRemark)) source = 'AUTO';
  else if (hasPrice || hasRemark) source = 'MANUAL';
  return {
    key: lineKeySeq++,
    productId: l.product_id || '',
    productCode: l.product_code || '',
    productName: l.product_name || '',
    spec: l.spec || '',
    unitName: l.unit_name || '',
    quantity: l.quantity ?? '',
    unitPrice: l.unit_price ?? '',
    remark: l.remark || '',
    source,
  };
}

function blankLine(): EditLine {
  return { key: lineKeySeq++, productId: '', productCode: '', productName: '', spec: '', unitName: '', quantity: '', unitPrice: '', remark: '', source: 'EMPTY' };
}

function ensureTrailingBlank(): void {
  if (lines.value.length === 0) {
    lines.value = [blankLine()];
  }
}

function toEditClause(c: { clause_id?: string; title: string; content: string }): EditClause {
  return { key: clauseKeySeq++, clauseId: c.clause_id || '', title: c.title || '', content: c.content || '' };
}

async function loadAll(): Promise<void> {
  loading.value = true;
  loadError.value = '';
  try {
    const d = await documentsApi.get(docId);
    doc.value = d;
    if (d.status !== 'DRAFT') {
      await router.replace(`/documents/${d.id}`);
      return;
    }
    const [dt, tpls, custs, prods, lib] = await Promise.all([
      docTypesApi.get(d.doc_type_id),
      templatesApi.list(d.doc_type_id, 'ACTIVE'),
      customersApi.list({ page: 1, page_size: 50, enabled: 'true' }),
      productsApi.list({ page: 1, page_size: 100, enabled: 'true' }),
      clausesApi.list({ page_size: 200, enabled: 'true' }),
    ]);
    docType.value = dt;
    templates.value = tpls;
    customers.value = custs.items;
    products.value = prods.items;
    libraryClauses.value = lib.items;
    header.title = d.title;
    header.doc_date = d.doc_date;
    header.customer_id = d.customer_id;
    header.template_id = d.template_id;
    header.remark = d.remark;
    header.custom_fields = { ...(d.custom_fields || {}) };
    lines.value = (d.lines || []).map(toEditLine);
    ensureTrailingBlank();
    clauses.value = (d.clauses || []).map(toEditClause);
  } catch (e) {
    loadError.value = describeError(e);
  } finally {
    loading.value = false;
  }
}

onMounted(() => {
  void loadAll();
});

function displayCustomer(c: CustomerDTO): string {
  return `${c.code} ${c.name}${c.enabled ? '' : '（停用）'}`;
}

const lineProductOptions = computed(() => {
  const base = products.value.map((p) => ({ value: p.id, label: `${p.code} ${p.name}${p.spec ? ` / ${p.spec}` : ''}` }));
  const known = new Set(base.map((o) => o.value));
  const extras: { value: string; label: string }[] = [];
  for (const l of lines.value) {
    if (l.productId && !known.has(l.productId)) {
      known.add(l.productId);
      extras.push({ value: l.productId, label: `${l.productCode || ''} ${l.productName || '(已停用商品)'}`.trim() });
    }
  }
  return [...base, ...extras];
});

function refreshPreviewStale(): void {
  if (previewBytes.value) previewStale.value = true;
}

// ---- product / memory logic ----

async function resolveMemoryInto(line: EditLine): Promise<void> {
  if (!header.customer_id || !line.productId) return;
  try {
    const res = await priceMemoryApi.resolve(header.customer_id, line.productId);
    if (res.found) {
      line.unitPrice = res.price ?? '';
      line.remark = res.remark ?? '';
      line.source = 'AUTO';
    } else {
      line.unitPrice = '';
      line.remark = '';
      line.source = 'EMPTY';
    }
  } catch {
    message.warning('价格记忆暂不可用，请手工填写单价与备注');
  }
}

async function onProductChange(line: EditLine, value: unknown): Promise<void> {
  const id = value === undefined || value === null ? '' : String(value);
  if (!id) {
    const qty = line.quantity;
    Object.assign(line, { productId: '', productCode: '', productName: '', spec: '', unitName: '', unitPrice: '', remark: '', source: 'EMPTY', quantity: qty });
    refreshPreviewStale();
    return;
  }
  let p = products.value.find((x) => x.id === id);
  if (!p) {
    try {
      p = await productsApi.get(id);
    } catch {
      p = undefined;
    }
  }
  if (!p) {
    message.error('商品不存在');
    return;
  }
  line.productId = p.id;
  line.productCode = p.code;
  line.productName = p.name;
  line.spec = p.spec;
  line.unitName = p.unit;
  if (!line.quantity || Number(line.quantity) <= 0) line.quantity = '1';
  line.unitPrice = '';
  line.remark = '';
  line.source = 'EMPTY';
  if (header.customer_id) {
    await resolveMemoryInto(line);
  }
  refreshPreviewStale();
  const idx = lines.value.findIndex((l) => l.key === line.key);
  if (idx === lines.value.length - 1) {
    lines.value = [...lines.value, blankLine()];
  }
}

function onManualPrice(line: EditLine): void {
  line.source = 'MANUAL';
  refreshPreviewStale();
}

function onManualRemark(line: EditLine): void {
  line.source = 'MANUAL';
  refreshPreviewStale();
}

function addLine(): void {
  lines.value = [...lines.value, blankLine()];
}

function removeLine(index: number): void {
  lines.value = lines.value.filter((_, i) => i !== index);
  ensureTrailingBlank();
  refreshPreviewStale();
}

function moveLine(index: number, delta: number): void {
  const target = index + delta;
  if (target < 0 || target >= lines.value.length) return;
  const next = [...lines.value];
  const tmp = next[index];
  next[index] = next[target];
  next[target] = tmp;
  lines.value = next;
  refreshPreviewStale();
}

function duplicateLine(index: number): void {
  const src = lines.value[index];
  if (!src) return;
  const copy: EditLine = { ...src, key: lineKeySeq++ };
  const next = [...lines.value];
  next.splice(index + 1, 0, copy);
  lines.value = next;
  refreshPreviewStale();
}

function lineAmount(l: EditLine): string {
  const q = Number(l.quantity);
  const p = Number(l.unitPrice);
  if (!Number.isFinite(q) || !Number.isFinite(p)) return '0.00';
  return formatMoney(Math.round(q * p * 100) / 100);
}

function sourceLabel(src: LineSource): string {
  switch (src) {
    case 'AUTO':
      return '记忆价';
    case 'MANUAL':
      return '手工';
    default:
      return '';
  }
}

// ---- customer change ----

async function applyCustomerDefaults(): Promise<void> {
  if (!docType.value || !header.customer_id) return;
  const d = await docTypesApi.customerDefaults(docType.value.id, header.customer_id);
  header.template_id = d.template_id;
  clauses.value = d.clauses.map(toEditClause);
  templateTouched.value = false;
  clausesTouched.value = false;
  customerNotice.value = '';
}

async function onCustomerChange(value: unknown): Promise<void> {
  const newId = value === undefined || value === null ? '' : String(value);
  if (!newId) return;
  header.customer_id = newId;
  // Ensure the selected customer is present in options.
  if (!customers.value.some((c) => c.id === newId)) {
    try {
      const c = await customersApi.get(newId);
      customers.value = [...customers.value, c];
    } catch {
      // ignore
    }
  }
  if (!clausesTouched.value && !templateTouched.value) {
    try {
      await applyCustomerDefaults();
    } catch (e) {
      message.warning(describeError(e));
    }
  } else {
    customerNotice.value = '条款/模板已手动调整，未随客户切换';
  }
  // Batch resolve memory for all product lines.
  const productIds = Array.from(new Set(lines.value.filter((l) => l.productId).map((l) => l.productId)));
  if (productIds.length > 0) {
    try {
      const { items } = await priceMemoryApi.resolveBatch(newId, productIds);
      const map = new Map(items.map((i) => [i.product_id, i]));
      lines.value = lines.value.map((l) => {
        if (!l.productId) return l;
        const m = map.get(l.productId);
        if (m?.found) {
          return { ...l, unitPrice: m.price ?? '', remark: m.remark ?? '', source: 'AUTO' as LineSource };
        }
        if (l.source === 'AUTO') {
          return { ...l, unitPrice: '', remark: '', source: 'EMPTY' as LineSource };
        }
        return l;
      });
    } catch {
      message.warning('价格记忆暂不可用，请手工填写单价与备注');
    }
  }
  refreshPreviewStale();
}

async function reapplyCustomerDefaults(): Promise<void> {
  try {
    await applyCustomerDefaults();
    message.success('已重新套用客户默认条款与模板');
  } catch (e) {
    message.error(describeError(e));
  }
}

function onTemplateChange(value: unknown): void {
  header.template_id = value === undefined || value === null ? '' : String(value);
  templateTouched.value = true;
  refreshPreviewStale();
}

// ---- clauses ----

function openClausePicker(): void {
  pickedIds.value = [];
  pickerOpen.value = true;
}

function addPickedClauses(): void {
  for (const id of pickedIds.value) {
    const c = libraryClauses.value.find((x) => x.id === id);
    if (!c) continue;
    clauses.value = [...clauses.value, { key: clauseKeySeq++, clauseId: c.id, title: c.title, content: c.content }];
  }
  if (pickedIds.value.length > 0) clausesTouched.value = true;
  pickerOpen.value = false;
  refreshPreviewStale();
}

function addBlankClause(): void {
  clauses.value = [...clauses.value, { key: clauseKeySeq++, clauseId: '', title: '', content: '' }];
  clausesTouched.value = true;
  refreshPreviewStale();
}

function removeClause(index: number): void {
  clauses.value = clauses.value.filter((_, i) => i !== index);
  clausesTouched.value = true;
  refreshPreviewStale();
}

function moveClause(index: number, delta: number): void {
  const target = index + delta;
  if (target < 0 || target >= clauses.value.length) return;
  const next = [...clauses.value];
  const tmp = next[index];
  next[index] = next[target];
  next[target] = tmp;
  clauses.value = next;
  clausesTouched.value = true;
  refreshPreviewStale();
}

function onClauseEdited(): void {
  clausesTouched.value = true;
  refreshPreviewStale();
}

function saveAsDefaultClauses(): void {
  if (!header.customer_id || !docType.value) {
    message.warning('请先选择客户');
    return;
  }
  Modal.confirm({
    title: '保存为默认条款',
    content: '将把当前条款列表写回该客户在此单据类型下的专属条款绑定，并覆盖原有绑定。是否继续？',
    okText: '确认保存',
    cancelText: '取消',
    onOk: async () => {
      try {
        const ids: string[] = [];
        for (const c of clauses.value) {
          if (!c.content.trim() && !c.title.trim()) continue;
          if (c.clauseId) {
            await clausesApi.update(c.clauseId, { title: c.title, content: c.content });
            ids.push(c.clauseId);
          } else {
            const created = await clausesApi.create({ category: '常用', title: c.title || '条款', content: c.content });
            ids.push(created.id);
            c.clauseId = created.id;
          }
        }
        await clausesApi.setBinding(docType.value!.id, header.customer_id, ids);
        clausesTouched.value = false;
        message.success('已保存为该客户的默认条款');
      } catch (e) {
        message.error(describeError(e));
      }
    },
  });
}

// ---- save / confirm / preview ----

function buildPayload() {
  return {
    title: header.title.trim() || (docType.value?.name ?? ''),
    doc_date: header.doc_date,
    customer_id: header.customer_id,
    template_id: header.template_id,
    remark: header.remark,
    custom_fields: { ...header.custom_fields },
    lines: lines.value
      .filter((l) => l.productId || l.productName.trim() || l.productCode.trim() || Number(l.quantity) !== 0 || Number(l.unitPrice) !== 0 || l.remark.trim())
      .map((l) => ({
        product_id: l.productId || undefined,
        product_code: l.productCode,
        product_name: l.productName,
        spec: l.spec,
        unit_name: l.unitName,
        quantity: l.quantity || '0',
        unit_price: l.unitPrice || '0',
        remark: l.remark,
      })),
    clauses: clauses.value.map((c) => ({ clause_id: c.clauseId || undefined, title: c.title, content: c.content })),
    row_version: doc.value?.row_version ?? 0,
  };
}

async function saveDraft(silent = false): Promise<DocumentDTO | null> {
  if (!doc.value) return null;
  saving.value = true;
  actionError.value = '';
  try {
    const sourceByKey = new Map(lines.value.map((l) => [l.key, l.source]));
    const payload = buildPayload();
    const updated = await documentsApi.update(docId, payload);
    doc.value = updated;
    header.title = updated.title;
    header.doc_date = updated.doc_date;
    header.remark = updated.remark;
    const nextLines = (updated.lines || []).map((l, i) => {
      const edit = toEditLine(l);
      const prevKey = lines.value[i]?.key;
      const src = prevKey !== undefined ? sourceByKey.get(prevKey) : undefined;
      if (src) edit.source = src;
      return edit;
    });
    lines.value = nextLines;
    ensureTrailingBlank();
    clauses.value = (updated.clauses || []).map(toEditClause);
    if (!silent) message.success('草稿已保存');
    return updated;
  } catch (e) {
    actionError.value = describeError(e);
    if (e instanceof ApiError && e.code === 'VERSION_CONFLICT') {
      message.error('单据已被其他人修改，请刷新页面后重试');
    } else if (!silent) {
      message.error(actionError.value);
    }
    return null;
  } finally {
    saving.value = false;
  }
}

async function refreshPreview(): Promise<void> {
  previewLoading.value = true;
  try {
    const saved = await saveDraft(true);
    if (!saved) {
      previewLoading.value = false;
      return;
    }
    const pdf = await renderDocumentPdf(docId, header.template_id || undefined);
    previewBytes.value = new Uint8Array(0);
    const bin = atob(pdf.base64);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i += 1) bytes[i] = bin.charCodeAt(i);
    previewBytes.value = bytes;
    previewInfo.value = `${pdf.pageCount} 页 · ${pdf.fileName}`;
    previewStale.value = false;
  } catch (e) {
    message.error(describeError(e));
  } finally {
    previewLoading.value = false;
  }
}

function confirmDocument(): void {
  if (!doc.value) return;
  const invalid = lines.value.filter((l) => l.productName.trim() && (!Number(l.quantity) || Number(l.quantity) <= 0));
  if (invalid.length > 0) {
    message.warning('明细行的数量必须大于 0');
    return;
  }
  Modal.confirm({
    title: '确认单据',
    content: '确认后单据内容将锁定，不可修改或删除，只能作废；系统会自动归档 PDF。是否确认？',
    okText: '确认单据',
    cancelText: '再检查一下',
    onOk: async () => {
      confirming.value = true;
      try {
        const saved = await saveDraft(true);
        if (!saved) return;
        await documentsApi.confirm(docId);
        message.success('单据已确认');
        await router.replace(`/documents/${docId}`);
      } catch (e) {
        actionError.value = describeError(e);
        message.error(actionError.value);
      } finally {
        confirming.value = false;
      }
    },
  });
}

function onKeydownLine(event: KeyboardEvent, index: number): void {
  if (event.key === 'Enter') {
    event.preventDefault();
    if (index === lines.value.length - 1) {
      addLine();
    }
  }
}

function displayQty(v: string): string {
  return formatQty(v);
}

function statusOfDoc(): string {
  return statusLabel(doc.value?.status || 'DRAFT');
}
</script>

<template>
  <div class="editor-page">
    <Spin :spinning="loading">
      <div v-if="loadError" class="df-card">
        <Alert type="error" show-icon :message="loadError" />
      </div>
      <template v-else-if="doc">
        <div class="editor-head">
          <div class="editor-title">
            <h2>{{ docType?.name }}编辑</h2>
            <Tag :color="statusColor(doc.status)">{{ statusOfDoc() }}</Tag>
            <span class="doc-no">{{ doc.doc_no }}</span>
          </div>
          <div class="editor-actions">
            <Button @click="router.push('/documents')">返回列表</Button>
            <Button v-if="canEdit" :loading="saving" @click="saveDraft(false)">保存草稿</Button>
            <Button v-if="session.can('document.confirm') && editable" type="primary" :loading="confirming" @click="confirmDocument">确认单据</Button>
          </div>
        </div>

        <Alert v-if="actionError" type="error" show-icon :message="actionError" style="margin-bottom: 12px" closable @close="actionError = ''" />

        <div class="editor-grid">
          <div class="editor-main">
            <!-- Header card -->
            <div class="df-card">
              <div class="df-form-grid four">
                <div class="df-field">
                  <label>单据类型</label>
                  <Input :value="docType?.name || doc.doc_type_name" disabled />
                </div>
                <div class="df-field">
                  <label>单据编号</label>
                  <Input :value="doc.doc_no" disabled />
                </div>
                <div class="df-field">
                  <label>单据日期</label>
                  <Input v-model:value="header.doc_date" type="date" :disabled="!canEdit" @change="refreshPreviewStale" />
                </div>
                <div class="df-field">
                  <label>制单人</label>
                  <Input :value="doc.created_by_name || session.displayName" disabled />
                </div>
                <div class="df-field">
                  <label class="required">客户</label>
                  <Select
                    :value="header.customer_id || undefined"
                    placeholder="搜索并选择客户"
                    show-search
                    option-filter-prop="label"
                    style="width: 100%"
                    :disabled="!canEdit"
                    :options="customers.map((c) => ({ value: c.id, label: displayCustomer(c) }))"
                    @change="onCustomerChange"
                  />
                </div>
                <div class="df-field">
                  <label>联系人</label>
                  <Input :value="customer?.contact || doc.customer_contact" disabled />
                </div>
                <div class="df-field">
                  <label>联系电话</label>
                  <Input :value="customer?.phone || doc.customer_phone" disabled />
                </div>
                <div class="df-field">
                  <label>打印模板</label>
                  <Select
                    :value="header.template_id || undefined"
                    placeholder="自动匹配默认模板"
                    style="width: 100%"
                    :disabled="!canEdit"
                    :options="templates.map((t) => ({ value: t.id, label: `${t.name}（v${t.current_version}）` }))"
                    @change="onTemplateChange"
                  />
                </div>
                <div class="df-field" style="grid-column: span 2">
                  <label>单据标题</label>
                  <Input v-model:value="header.title" :disabled="!canEdit" placeholder="默认取单据类型名称，可修改" @change="refreshPreviewStale" />
                </div>
                <div class="df-field" style="grid-column: span 2">
                  <label>客户地址</label>
                  <Input :value="customer?.address || doc.customer_address" disabled />
                </div>
                <template v-for="def in customFields" :key="def.key">
                  <div class="df-field">
                    <label :class="{ required: def.required }">{{ def.label }}</label>
                    <Input v-if="def.type === 'textarea'" v-model:value="header.custom_fields[def.key]" :disabled="!canEdit" @change="refreshPreviewStale" />
                    <Input v-else-if="def.type === 'number'" v-model:value="header.custom_fields[def.key]" :disabled="!canEdit" @change="refreshPreviewStale" />
                    <Input v-else-if="def.type === 'date'" v-model:value="header.custom_fields[def.key]" type="date" :disabled="!canEdit" @change="refreshPreviewStale" />
                    <Select
                      v-else-if="def.type === 'select'"
                      v-model:value="header.custom_fields[def.key]"
                      :disabled="!canEdit"
                      allow-clear
                      style="width: 100%"
                      :options="(def.options || []).map((o) => ({ value: o, label: o }))"
                      @change="refreshPreviewStale"
                    />
                    <Select
                      v-else-if="def.type === 'checkbox'"
                      v-model:value="header.custom_fields[def.key]"
                      :disabled="!canEdit"
                      style="width: 100%"
                      :options="[{ value: 'true', label: '是' }, { value: 'false', label: '否' }]"
                      @change="refreshPreviewStale"
                    />
                    <Input v-else v-model:value="header.custom_fields[def.key]" :disabled="!canEdit" @change="refreshPreviewStale" />
                  </div>
                </template>
                <div class="df-field" style="grid-column: span 4">
                  <label>单据备注</label>
                  <Input v-model:value="header.remark" :disabled="!canEdit" placeholder="可填写交货说明、特别约定等" @change="refreshPreviewStale" />
                </div>
              </div>

              <Alert v-if="customerNotice" type="warning" show-icon style="margin-top: 12px">
                <template #message>
                  {{ customerNotice }}
                  <Button size="small" type="link" @click="reapplyCustomerDefaults">重新套用客户默认</Button>
                </template>
              </Alert>
            </div>

            <!-- Lines card -->
            <div class="df-card">
              <div class="lines-head">
                <h3 class="df-card-title" style="margin: 0">商品明细</h3>
                <Button v-if="canEdit" size="small" type="dashed" @click="addLine">＋ 添加行</Button>
              </div>
              <div class="lines-table-wrap">
                <table class="lines-table">
                  <thead>
                    <tr>
                      <th style="width: 40px">序号</th>
                      <th style="width: 150px">商品</th>
                      <th style="min-width: 130px">商品名称</th>
                      <th style="width: 96px">规格</th>
                      <th style="width: 54px">单位</th>
                      <th style="width: 72px">数量</th>
                      <th style="width: 92px">单价</th>
                      <th style="width: 94px" class="right">金额</th>
                      <th style="min-width: 110px">备注</th>
                      <th style="width: 64px">来源</th>
                      <th v-if="canEdit" style="width: 104px">操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="(line, index) in lines" :key="line.key">
                      <td class="center">{{ index + 1 }}</td>
                      <td>
                        <Select
                          :value="line.productId || undefined"
                          placeholder="搜索选品"
                          show-search
                          size="small"
                          style="width: 100%"
                          :disabled="!canEdit"
                          :options="lineProductOptions"
                          option-filter-prop="label"
                          @change="(v: unknown) => onProductChange(line, v)"
                        />
                      </td>
                      <td><Input v-model:value="line.productName" size="small" :disabled="!canEdit" placeholder="商品名称" @change="refreshPreviewStale" /></td>
                      <td><Input v-model:value="line.spec" size="small" :disabled="!canEdit" @change="refreshPreviewStale" /></td>
                      <td><Input v-model:value="line.unitName" size="small" :disabled="!canEdit" @change="refreshPreviewStale" /></td>
                      <td>
                        <Input
                          v-model:value="line.quantity"
                          size="small"
                          :disabled="!canEdit"
                          placeholder="0"
                          @change="refreshPreviewStale"
                          @keydown="(e: KeyboardEvent) => onKeydownLine(e, index)"
                        />
                      </td>
                      <td>
                        <Input v-model:value="line.unitPrice" size="small" :disabled="!canEdit" placeholder="0.0000" @input="onManualPrice(line)" />
                      </td>
                      <td class="right df-money">{{ lineAmount(line) }}</td>
                      <td><Input v-model:value="line.remark" size="small" :disabled="!canEdit" placeholder="行备注" @input="onManualRemark(line)" /></td>
                      <td class="center">
                        <span v-if="sourceLabel(line.source)" class="df-tag-soft" :class="{ gray: line.source !== 'AUTO' }">{{ sourceLabel(line.source) }}</span>
                        <span v-else class="df-muted">-</span>
                      </td>
                      <td v-if="canEdit">
                        <div class="line-ops">
                          <button type="button" title="上移" :disabled="index === 0" @click="moveLine(index, -1)">↑</button>
                          <button type="button" title="下移" :disabled="index === lines.length - 1" @click="moveLine(index, 1)">↓</button>
                          <button type="button" title="复制行" @click="duplicateLine(index)">⧉</button>
                          <button type="button" title="删除行" class="danger" @click="removeLine(index)">✕</button>
                        </div>
                      </td>
                    </tr>
                  </tbody>
                  <tfoot>
                    <tr>
                      <td colspan="5" class="total-label">合计数量：{{ displayQty(String(totalQty)) }}</td>
                      <td colspan="3" class="total-amount">合计金额：￥{{ formatMoney(totalAmount) }}</td>
                      <td colspan="3" class="total-cn">大写：{{ totalAmountCn }}</td>
                    </tr>
                  </tfoot>
                </table>
              </div>
            </div>

            <!-- Clauses card -->
            <div class="df-card">
              <div class="lines-head">
                <h3 class="df-card-title" style="margin: 0">条款</h3>
                <div class="df-toolbar">
                  <Button v-if="canEdit" size="small" type="dashed" @click="openClausePicker">从条款库添加</Button>
                  <Button v-if="canEdit" size="small" type="dashed" @click="addBlankClause">＋ 临时条款</Button>
                  <Button v-if="canEdit && session.can('clause.write')" size="small" @click="saveAsDefaultClauses">保存为默认条款</Button>
                </div>
              </div>
              <div v-if="clauses.length === 0" class="df-empty" style="padding: 20px 0">暂无条款。可从条款库添加，或点击「临时条款」手工录入。</div>
              <div v-for="(c, index) in clauses" :key="c.key" class="clause-card">
                <div class="clause-side">
                  <span class="clause-no">{{ index + 1 }}</span>
                </div>
                <div class="clause-body">
                  <Input v-model:value="c.title" :disabled="!canEdit" placeholder="条款标题（可空）" class="clause-title-input" @input="onClauseEdited" />
                  <Input.TextArea v-model:value="c.content" :disabled="!canEdit" :auto-size="{ minRows: 2, maxRows: 6 }" :placeholder="clauseContentPlaceholder" @input="onClauseEdited" />
                </div>
                <div v-if="canEdit" class="clause-ops">
                  <button type="button" title="上移" :disabled="index === 0" @click="moveClause(index, -1)">↑</button>
                  <button type="button" title="下移" :disabled="index === clauses.length - 1" @click="moveClause(index, 1)">↓</button>
                  <button type="button" title="删除条款" class="danger" @click="removeClause(index)">✕</button>
                </div>
              </div>
            </div>
          </div>

          <!-- Preview panel -->
          <aside class="editor-side">
            <div class="df-card preview-card">
              <div class="preview-head">
                <h3 class="df-card-title" style="margin: 0">打印预览</h3>
                <Button size="small" type="primary" ghost :loading="previewLoading" @click="refreshPreview">刷新预览</Button>
              </div>
              <div class="df-hint" style="margin-bottom: 8px">
                预览由服务端使用当前所选模板生成；点击「刷新预览」会先保存草稿。
                <span v-if="previewStale" style="color: #d98b1f">当前内容已修改，预览可能过期。</span>
              </div>
              <PdfPreview :bytes="previewBytes" :empty-text="'点击「刷新预览」生成 PDF 预览'" :min-height="360" />
              <div v-if="previewInfo" class="df-hint" style="margin-top: 6px">{{ previewInfo }}</div>
            </div>
          </aside>
        </div>
      </template>
      <div v-else-if="!loading" class="df-empty">单据不存在</div>
    </Spin>

    <Modal v-model:open="pickerOpen" title="从条款库添加" width="620px" @ok="addPickedClauses">
      <Select
        v-model:value="pickedIds"
        mode="multiple"
        style="width: 100%"
        show-search
        option-filter-prop="label"
        placeholder="搜索并选择条款"
        :options="libraryClauses.map((c) => ({ value: c.id, label: `${c.category || '通用'} · ${c.title || c.code}` }))"
      />
    </Modal>

    <div v-if="doc && canEdit" class="bottom-bar">
      <div class="df-muted">合计金额 <span class="df-money" style="color:#1c2430">￥{{ formatMoney(totalAmount) }}</span>（{{ totalAmountCn }}）</div>
      <div class="df-toolbar">
        <Button @click="addBlankClause">＋ 添加条款</Button>
        <Button :loading="saving" @click="saveDraft(false)">保存草稿</Button>
        <Button v-if="session.can('document.confirm')" type="primary" :loading="confirming" @click="confirmDocument">确认单据</Button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.editor-page {
  padding-bottom: 70px;
}
.editor-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 14px;
}
.editor-title {
  display: flex;
  align-items: center;
  gap: 10px;
}
.editor-title h2 {
  margin: 0;
  font-size: 19px;
  font-weight: 800;
}
.doc-no {
  color: #667085;
  font-size: 13px;
  font-family: Consolas, 'Courier New', monospace;
}
.editor-actions {
  display: flex;
  gap: 8px;
}
.editor-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 340px;
  gap: 14px;
  align-items: start;
}
.editor-main {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}
.editor-side {
  position: sticky;
  top: calc(var(--df-topbar-height) + 12px);
}
.lines-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 10px;
}
.lines-table-wrap {
  overflow-x: auto;
  border: 1px solid var(--df-border-soft);
  border-radius: 8px;
}
.lines-table {
  width: 100%;
  border-collapse: collapse;
  min-width: 940px;
}
.lines-table th {
  background: #f7f9fc;
  color: #4b5563;
  font-weight: 600;
  font-size: 12.5px;
  text-align: left;
  padding: 8px 8px;
  border-bottom: 1px solid var(--df-border-soft);
  white-space: nowrap;
}
.lines-table td {
  padding: 6px 6px;
  border-bottom: 1px solid #f2f4f7;
  vertical-align: middle;
}
.lines-table td.center {
  text-align: center;
}
.lines-table td.right,
.lines-table th.right {
  text-align: right;
}
.lines-table tfoot td {
  background: #f9fbfe;
  border-top: 1px solid #e6eefb;
  border-bottom: none;
  font-weight: 700;
  padding: 10px 10px;
  font-size: 13px;
}
.total-label {
  text-align: left;
}
.total-amount {
  text-align: right;
  color: #1660d6;
}
.total-cn {
  text-align: right;
  color: #b25e09;
}
.line-ops,
.clause-ops {
  display: flex;
  gap: 4px;
  justify-content: center;
}
.line-ops button,
.clause-ops button {
  width: 24px;
  height: 24px;
  border-radius: 5px;
  border: 1px solid #e2e8f0;
  background: #ffffff;
  cursor: pointer;
  font-size: 12px;
  color: #475467;
  line-height: 1;
}
.line-ops button:hover:not(:disabled),
.clause-ops button:hover:not(:disabled) {
  border-color: #9cc4ff;
  color: #1660d6;
}
.line-ops button:disabled,
.clause-ops button:disabled {
  opacity: 0.35;
  cursor: default;
}
.line-ops button.danger:hover,
.clause-ops button.danger:hover {
  border-color: #f3b3b3;
  color: #e5484d;
}
.clause-card {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  border: 1px solid var(--df-border-soft);
  border-radius: 10px;
  padding: 10px 12px;
  margin-bottom: 10px;
  background: #fbfcfe;
}
.clause-no {
  width: 24px;
  height: 24px;
  border-radius: 6px;
  background: var(--df-primary-soft);
  color: var(--df-primary);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-weight: 700;
  font-size: 12px;
  flex: 0 0 auto;
}
.clause-body {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.clause-title-input {
  font-weight: 600;
}
.preview-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.preview-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.bottom-bar {
  position: fixed;
  left: var(--df-sidebar-width);
  right: 0;
  bottom: 0;
  background: rgba(255, 255, 255, 0.96);
  backdrop-filter: blur(8px);
  border-top: 1px solid var(--df-border);
  padding: 10px 22px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  z-index: 15;
}
@media (max-width: 1280px) {
  .editor-grid {
    grid-template-columns: 1fr;
  }
  .editor-side {
    position: static;
  }
}
</style>
