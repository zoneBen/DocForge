<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Alert, Button, Input, InputNumber, Modal, Select, Spin, Switch, Tag, message } from 'ant-design-vue';
import { templatesApi } from '@/api';
import type { TemplateBlock, TemplateDTO, TemplateLayer, TemplateModel, VariableInfo } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';
import { templateStatusColor, templateStatusLabel } from '@/utils/format';
import PdfPreview from '@/components/PdfPreview.vue';
import TemplateCanvasBlock from '@/components/TemplateCanvasBlock.vue';
import TemplateBlockProps from '@/components/TemplateBlockProps.vue';
import {
  PAGE_SIZES,
  type EditableBlock,
  appendTarget,
  assignIds,
  blankModel,
  blockLabel,
  createBlock,
  duplicateNode,
  findNode,
  moveNode,
  newBlockId,
  paperDimsMM,
  removeNode,
  serializeModel,
} from './templateDefaults';

const route = useRoute();
const router = useRouter();
const session = useSessionStore();

const templateId = String(route.params.id);
const loading = ref(true);
const error = ref('');
const template = ref<TemplateDTO | null>(null);
const model = ref<TemplateModel>(blankModel());
const variables = ref<VariableInfo[]>([]);

const mode = ref<'visual' | 'json'>('visual');
const jsonText = ref('');
const jsonError = ref('');

const zoom = ref(100);
const selectedId = ref<string | null>(null);
const selectedLayerIndex = ref<number | null>(null);

const saving = ref(false);
const changeNoteOpen = ref(false);
const changeNote = ref('');
const savedSnapshot = ref('');

const previewOpen = ref(false);
const previewLoading = ref(false);
const previewBytes = ref<Uint8Array | null>(null);
const previewName = ref('');

const undoStack = ref<string[]>([]);
const redoStack = ref<string[]>([]);

let pendingBefore: string | null = null;
let historyTimer: number | null = null;

const canWrite = computed(() => session.can('template.write'));
const blocks = computed(() => model.value.blocks as EditableBlock[]);
const layers = computed<TemplateLayer[]>(() => model.value.layers || []);
const selectedBlock = computed<TemplateBlock | null>(() => (selectedId.value ? findNode(model.value, selectedId.value)?.block || null : null));
const dirty = computed(() => JSON.stringify(serializeModel(model.value)) !== savedSnapshot.value);
const zoomScale = computed(() => zoom.value / 100);

const paper = computed(() => paperDimsMM(model.value));
const mmPx = 96 / 25.4;
const paperWidthPx = computed(() => paper.value.w * mmPx);
const paperHeightPx = computed(() => paper.value.h * mmPx);
const paperStyle = computed(() => {
  const m = model.value.page.margin;
  const baseFont = model.value.theme.font_size || 10.5;
  return {
    width: `${paperWidthPx.value}px`,
    minHeight: `${paperHeightPx.value}px`,
    padding: `${m.top * mmPx}px ${m.right * mmPx}px ${m.bottom * mmPx}px ${m.left * mmPx}px`,
    fontFamily: model.value.theme.font_family,
    fontSize: `${baseFont * (96 / 72)}px`,
    lineHeight: String(model.value.theme.line_height || 1.5),
    color: model.value.theme.color,
  };
});

const palette: { group: string; items: { type: string; label: string }[] }[] = [
  { group: '内容', items: [{ type: 'text', label: '文本' }, { type: 'image', label: '图片' }, { type: 'divider', label: '分割线' }, { type: 'spacer', label: '间距' }, { type: 'page_break', label: '分页' }, { type: 'watermark', label: '水印' }, { type: 'page_number', label: '页码' }] },
  { group: '数据', items: [{ type: 'table', label: '明细表' }, { type: 'clauses', label: '条款' }, { type: 'barcode', label: '条形码' }, { type: 'qrcode', label: '二维码' }] },
  { group: '布局与签章', items: [{ type: 'row', label: '分栏行' }, { type: 'column', label: '分栏' }, { type: 'signature', label: '签章' }] },
  { group: '逻辑与容器', items: [{ type: 'conditional', label: '条件区块' }, { type: 'loop', label: '循环区块' }, { type: 'header', label: '页眉容器' }, { type: 'footer', label: '页脚容器' }] },
];

function mergeDefaults(loaded: TemplateModel): TemplateModel {
  const base = blankModel();
  const merged: TemplateModel = {
    ...base,
    ...loaded,
    page: { ...base.page, ...(loaded.page || {}), margin: { ...base.page.margin, ...(loaded.page?.margin || {}) } },
    theme: { ...base.theme, ...(loaded.theme || {}) },
    blocks: Array.isArray(loaded.blocks) ? loaded.blocks : [],
    layers: Array.isArray(loaded.layers) ? loaded.layers : [],
  };
  for (const type of ['header', 'body', 'footer']) {
    if (!merged.blocks.some((b) => b.type === type)) merged.blocks.push({ type, blocks: [] });
  }
  return merged;
}

async function load(): Promise<void> {
  loading.value = true;
  error.value = '';
  try {
    const t = await templatesApi.get(templateId);
    template.value = t;
    model.value = mergeDefaults(JSON.parse(JSON.stringify(t.model)) as TemplateModel);
    assignIds(model.value.blocks);
    savedSnapshot.value = JSON.stringify(serializeModel(model.value));
    const vars = await templatesApi.variables(t.doc_type_id);
    variables.value = vars.items;
  } catch (e) {
    error.value = describeError(e);
  } finally {
    loading.value = false;
  }
}

onMounted(() => {
  void load();
  window.addEventListener('keydown', onKeydown);
  window.addEventListener('beforeunload', onBeforeUnload);
});

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown);
  window.removeEventListener('beforeunload', onBeforeUnload);
  if (historyTimer) window.clearTimeout(historyTimer);
});

function onBeforeUnload(e: BeforeUnloadEvent): void {
  if (dirty.value) {
    e.preventDefault();
    e.returnValue = '';
  }
}

function snapshot(): string {
  return JSON.stringify(model.value);
}

function pushUndo(before: string): void {
  if (before === snapshot()) return;
  undoStack.value = [...undoStack.value, before].slice(-60);
  redoStack.value = [];
}

function flushPendingHistory(): void {
  if (historyTimer) {
    window.clearTimeout(historyTimer);
    historyTimer = null;
  }
  if (pendingBefore !== null) {
    pushUndo(pendingBefore);
    pendingBefore = null;
  }
}

/** Record a burst of edits (typing, sliders) as one undo step after 600ms idle. */
function markChange(): void {
  if (pendingBefore === null) pendingBefore = snapshot();
  if (historyTimer) window.clearTimeout(historyTimer);
  historyTimer = window.setTimeout(() => {
    flushPendingHistory();
  }, 600);
}

function structural(fn: () => void): void {
  flushPendingHistory();
  const before = snapshot();
  fn();
  pushUndo(before);
}

function applySnapshot(s: string): void {
  model.value = JSON.parse(s) as TemplateModel;
  assignIds(model.value.blocks);
  if (selectedId.value && !findNode(model.value, selectedId.value)) selectedId.value = null;
  if (selectedLayerIndex.value !== null && selectedLayerIndex.value >= layers.value.length) selectedLayerIndex.value = null;
}

function undo(): void {
  flushPendingHistory();
  if (undoStack.value.length === 0) return;
  const prev = undoStack.value[undoStack.value.length - 1];
  const current = snapshot();
  undoStack.value = undoStack.value.slice(0, -1);
  redoStack.value = [...redoStack.value, current].slice(-60);
  applySnapshot(prev);
}

function redo(): void {
  flushPendingHistory();
  if (redoStack.value.length === 0) return;
  const next = redoStack.value[redoStack.value.length - 1];
  const current = snapshot();
  redoStack.value = redoStack.value.slice(0, -1);
  undoStack.value = [...undoStack.value, current].slice(-60);
  applySnapshot(next);
}

// ---- selection & canvas ----

function selectBlock(id: string): void {
  selectedId.value = id === selectedId.value ? null : id;
  selectedLayerIndex.value = null;
}

function clearSelection(): void {
  selectedId.value = null;
  selectedLayerIndex.value = null;
}

function layerBoxStyle(l: TemplateLayer): Record<string, string> {
  const s = zoomScale.value;
  const w = (l.width || (l.type === 'qrcode' ? 25 : l.type === 'barcode' ? 50 : 42)) * mmPx * s;
  const h = l.type === 'image' || l.type === 'barcode' ? (l.height || (l.type === 'barcode' ? 15 : w / mmPx)) * mmPx * s : w;
  return {
    left: `${l.x * mmPx * s}px`,
    top: `${l.y * mmPx * s}px`,
    width: `${w}px`,
    height: `${h}px`,
    transform: `rotate(${l.rotation || 0}deg)`,
    opacity: String(l.opacity ?? 1),
  };
}

function selectLayer(index: number): void {
  selectedLayerIndex.value = index;
  selectedId.value = null;
}

// ---- block operations ----

function addBlock(type: string): void {
  if (!canWrite.value) return;
  structural(() => {
    const blk = createBlock(type);
    const target = appendTarget(model.value, type === 'header' || type === 'footer' ? null : selectedId.value);
    if (target) target.push(blk);
    if (type === 'header' || type === 'footer') {
      selectedId.value = null;
    } else {
      selectedId.value = blk._id;
      selectedLayerIndex.value = null;
    }
  });
}

function moveSelected(delta: number): void {
  if (!canWrite.value || !selectedId.value) return;
  structural(() => {
    if (selectedId.value) moveNode(model.value, selectedId.value, delta);
  });
}

function deleteSelected(): void {
  if (!canWrite.value || !selectedId.value) return;
  structural(() => {
    if (selectedId.value) removeNode(model.value, selectedId.value);
    selectedId.value = null;
  });
}

function duplicateSelected(): void {
  if (!canWrite.value || !selectedId.value) return;
  structural(() => {
    if (selectedId.value) {
      const created = duplicateNode(model.value, selectedId.value);
      if (created) selectedId.value = created._id;
    }
  });
}

function selectedCanMove(delta: number): boolean {
  if (!selectedId.value) return false;
  const node = findNode(model.value, selectedId.value);
  if (!node) return false;
  const target = node.index + delta;
  return target >= 0 && target < node.list.length;
}

// ---- layers ----

function addLayer(type: string): void {
  if (!canWrite.value) return;
  structural(() => {
    if (!model.value.layers) model.value.layers = [];
    const page = model.value.page.size;
    const isForm = page.startsWith('241X') || page.startsWith('381X');
    if (isForm && (type === 'seal' || type === 'qrcode')) {
      message.warning('针式模板通常不使用印章或二维码图层');
      return;
    }
    let layer: TemplateLayer;
    switch (type) {
      case 'seal':
        layer = { id: `seal-${newBlockId()}`, type: 'seal', page: 'LAST', x: 145, y: 228, width: 42, opacity: 0.9, rotation: 0 };
        break;
      case 'image':
        layer = { id: `img-${newBlockId()}`, type: 'image', page: 'LAST', x: 20, y: 20, width: 30, height: 30, source: 'company.logo', opacity: 1, rotation: 0 };
        break;
      case 'barcode':
        layer = { id: `bc-${newBlockId()}`, type: 'barcode', page: 'LAST', x: 20, y: 20, width: 50, height: 15, content: '{{document.doc_no}}', barcode_type: 'CODE128', show_text: true, opacity: 1, rotation: 0 };
        break;
      default:
        layer = { id: `qr-${newBlockId()}`, type: 'qrcode', page: 'LAST', x: 160, y: 20, width: 25, height: 25, content: '{{document.doc_no}}', opacity: 1, rotation: 0 };
    }
    model.value.layers = [...model.value.layers, layer];
    selectedLayerIndex.value = model.value.layers.length - 1;
    selectedId.value = null;
  });
}

function removeLayer(index: number): void {
  if (!canWrite.value) return;
  structural(() => {
    model.value.layers = (model.value.layers || []).filter((_, i) => i !== index);
    selectedLayerIndex.value = null;
  });
}

const layerPageOptions = [
  { value: 'LAST', label: 'LAST 末页' },
  { value: 'FIRST', label: 'FIRST 首页' },
  { value: 'ALL', label: 'ALL 所有页' },
];

// ---- page/theme edits ----

function onPageChange(): void {
  if (model.value.page.size.startsWith('241X') || model.value.page.size.startsWith('381X')) {
    model.value.page.orientation = 'PORTRAIT';
  }
  markChange();
}

// ---- JSON mode ----

function toJsonMode(): void {
  flushPendingHistory();
  jsonError.value = '';
  jsonText.value = JSON.stringify(serializeModel(model.value), null, 2);
  mode.value = 'json';
}

function applyJsonText(): boolean {
  try {
    const parsed = JSON.parse(jsonText.value) as TemplateModel;
    if (!parsed || typeof parsed !== 'object' || !Array.isArray(parsed.blocks)) {
      jsonError.value = 'JSON 结构无效：缺少 blocks 数组';
      return false;
    }
    structural(() => {
      model.value = mergeDefaults(parsed);
      assignIds(model.value.blocks);
      selectedId.value = null;
      selectedLayerIndex.value = null;
    });
    jsonError.value = '';
    return true;
  } catch (e) {
    jsonError.value = `JSON 语法错误：${(e as Error).message}`;
    return false;
  }
}

function toVisualMode(): void {
  if (applyJsonText()) {
    mode.value = 'visual';
  }
}

// ---- save / preview / close ----

function openSave(): void {
  if (!canWrite.value) return;
  flushPendingHistory();
  if (mode.value === 'json' && !applyJsonText()) return;
  changeNote.value = '';
  changeNoteOpen.value = true;
}

async function doSave(): Promise<void> {
  if (!canWrite.value) return;
  saving.value = true;
  try {
    const payload = serializeModel(model.value);
    const updated = await templatesApi.update(templateId, { model: payload, change_note: changeNote.value.trim() });
    template.value = updated;
    model.value = mergeDefaults(JSON.parse(JSON.stringify(updated.model)) as TemplateModel);
    assignIds(model.value.blocks);
    savedSnapshot.value = JSON.stringify(serializeModel(model.value));
    undoStack.value = [];
    redoStack.value = [];
    changeNoteOpen.value = false;
    message.success(`已保存为版本 v${updated.current_version}`);
  } catch (e) {
    message.error(describeError(e));
  } finally {
    saving.value = false;
  }
}

async function activateTemplate(): Promise<void> {
  if (!canWrite.value || !template.value) return;
  if (dirty.value) {
    message.warning('请先保存模板再发布');
    return;
  }
  try {
    template.value = await templatesApi.activate(templateId);
    message.success('模板已发布（ACTIVE）');
  } catch (e) {
    message.error(describeError(e));
  }
}

async function previewSaved(): Promise<void> {
  if (dirty.value) {
    message.info('当前有未保存修改，请先保存；预览与打印均使用已保存版本');
    return;
  }
  if (mode.value === 'json' && !applyJsonText()) return;
  previewLoading.value = true;
  try {
    const res = await templatesApi.preview(templateId, { sample: 'SAMPLE' });
    const bin = atob(res.base64);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i += 1) bytes[i] = bin.charCodeAt(i);
    previewBytes.value = bytes;
    previewName.value = `${template.value?.name || '模板'}（样例数据）`;
    previewOpen.value = true;
  } catch (e) {
    message.error(describeError(e));
  } finally {
    previewLoading.value = false;
  }
}

function closeDesigner(): void {
  const go = (): void => {
    void router.push('/templates');
  };
  if (!dirty.value) {
    go();
    return;
  }
  Modal.confirm({
    title: '放弃未保存的修改？',
    content: '当前模板有未保存的修改，关闭后将丢失。',
    okText: '放弃并关闭',
    okType: 'danger',
    cancelText: '继续编辑',
    onOk: go,
  });
}

function onKeydown(e: KeyboardEvent): void {
  const target = e.target as HTMLElement | null;
  const inField = Boolean(target && (['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName) || target.isContentEditable));
  const mod = e.ctrlKey || e.metaKey;
  if (mod && e.key.toLowerCase() === 's') {
    e.preventDefault();
    openSave();
    return;
  }
  if (inField) return;
  if (mod && e.key.toLowerCase() === 'z') {
    e.preventDefault();
    if (e.shiftKey) redo();
    else undo();
    return;
  }
  if (mod && e.key.toLowerCase() === 'y') {
    e.preventDefault();
    redo();
    return;
  }
  if (e.key === 'Delete' || e.key === 'Backspace') {
    if (selectedId.value) {
      e.preventDefault();
      deleteSelected();
    }
    return;
  }
  if (e.altKey && e.key === 'ArrowUp') {
    e.preventDefault();
    moveSelected(-1);
    return;
  }
  if (e.altKey && e.key === 'ArrowDown') {
    e.preventDefault();
    moveSelected(1);
    return;
  }
  if (e.key === 'Escape') {
    clearSelection();
  }
}

function onLayerFieldChange(): void {
  markChange();
}

const pageSizeOptions = Object.entries(PAGE_SIZES).map(([value, v]) => ({ value, label: v.label }));
const docNoPlaceholder = '{{document.doc_no}}';
</script>

<template>
  <div class="designer">
    <Spin :spinning="loading">
      <div v-if="error" class="designer-error"><Alert type="error" show-icon :message="error" /></div>
      <template v-else-if="template">
        <!-- Top bar -->
        <header class="dz-topbar">
          <div class="dz-top-left">
            <Button size="small" @click="closeDesigner">← 返回</Button>
            <div class="dz-title">
              <div class="dz-name">{{ template.name }}</div>
              <div class="dz-meta">
                {{ template.doc_type_name }} · {{ template.code }}
                <Tag :color="templateStatusColor(template.status)" style="margin-left: 6px">{{ templateStatusLabel(template.status) }}</Tag>
                <Tag v-if="template.is_default" color="blue">默认模板</Tag>
                <span class="dz-version">v{{ template.current_version }}</span>
                <span v-if="dirty" class="dz-dirty">● 未保存</span>
              </div>
            </div>
          </div>
          <div class="dz-top-right">
            <div class="dz-zoom">
              <Button size="small" :disabled="zoom <= 50" @click="zoom = Math.max(50, zoom - 25)">－</Button>
              <span>{{ zoom }}%</span>
              <Button size="small" :disabled="zoom >= 150" @click="zoom = Math.min(150, zoom + 25)">＋</Button>
            </div>
            <Button size="small" :disabled="undoStack.length === 0" title="撤销 (Ctrl+Z)" @click="undo">撤销</Button>
            <Button size="small" :disabled="redoStack.length === 0" title="重做 (Ctrl+Y)" @click="redo">重做</Button>
            <Button size="small" @click="mode === 'visual' ? toJsonMode() : toVisualMode()">{{ mode === 'visual' ? '高级 JSON' : '返回可视化' }}</Button>
            <Button size="small" :loading="previewLoading" @click="previewSaved">预览 PDF</Button>
            <Button size="small" :disabled="!canWrite" :loading="saving" @click="openSave">保存</Button>
            <Button v-if="canWrite && template.status !== 'ACTIVE'" size="small" type="primary" @click="activateTemplate">发布</Button>
          </div>
        </header>

        <div class="dz-body">
          <!-- Left panel -->
          <aside class="dz-left">
            <div class="dz-section">
              <div class="dz-section-title">区块库</div>
              <div v-for="g in palette" :key="g.group" class="dz-palette-group">
                <div class="dz-palette-label">{{ g.group }}</div>
                <div class="dz-palette-grid">
                  <button v-for="it in g.items" :key="it.type" type="button" class="dz-palette-btn" :disabled="!canWrite" @click="addBlock(it.type)">
                    ＋ {{ it.label }}
                  </button>
                </div>
              </div>
              <div class="dz-hint">选中容器（页眉/正文/页脚/分栏/条件/循环）后添加将追加到其中；选中普通区块则追加到其后。</div>
            </div>

            <div class="dz-section">
              <div class="dz-section-title">
                图层（{{ layers.length }}）
                <Button v-if="canWrite" size="small" type="link" @click="addLayer('seal')">＋印章</Button>
                <Button v-if="canWrite" size="small" type="link" @click="addLayer('qrcode')">＋二维码</Button>
                <Button v-if="canWrite" size="small" type="link" @click="addLayer('barcode')">＋条码</Button>
                <Button v-if="canWrite" size="small" type="link" @click="addLayer('image')">＋图片</Button>
              </div>
              <div v-if="layers.length === 0" class="dz-hint">暂无图层。图层以绝对毫米坐标叠加在 PDF 页面上（印章、二维码、条码、图片）。</div>
              <div v-for="(l, i) in layers" :key="l.id || i" class="layer-card" :class="{ active: selectedLayerIndex === i }" @click="selectLayer(i)">
                <div class="layer-head">
                  <span class="df-tag-soft">{{ l.type }}</span>
                  <Select :value="l.page || 'LAST'" size="small" :options="layerPageOptions" style="width: 106px" :disabled="!canWrite" @change="(v: unknown) => { l.page = String(v || 'LAST'); onLayerFieldChange(); }" />
                  <Button v-if="canWrite" size="small" danger @click.stop="removeLayer(i)">删除</Button>
                </div>
                <div class="layer-grid">
                  <label>X(mm)<InputNumber :value="l.x" size="small" :min="0" :max="500" :disabled="!canWrite" @change="(v: unknown) => { l.x = Number(v || 0); onLayerFieldChange(); }" /></label>
                  <label>Y(mm)<InputNumber :value="l.y" size="small" :min="0" :max="500" :disabled="!canWrite" @change="(v: unknown) => { l.y = Number(v || 0); onLayerFieldChange(); }" /></label>
                  <label>宽(mm)<InputNumber :value="l.width || 0" size="small" :min="0" :max="200" :disabled="!canWrite" @change="(v: unknown) => { l.width = Number(v || 0); onLayerFieldChange(); }" /></label>
                  <label>高(mm)<InputNumber :value="l.height || 0" size="small" :min="0" :max="200" :disabled="!canWrite" @change="(v: unknown) => { l.height = Number(v || 0); onLayerFieldChange(); }" /></label>
                  <label>透明度<InputNumber :value="l.opacity ?? 1" size="small" :min="0" :max="1" :step="0.05" :disabled="!canWrite" @change="(v: unknown) => { l.opacity = Number(v ?? 1); onLayerFieldChange(); }" /></label>
                  <label>旋转(°)<InputNumber :value="l.rotation || 0" size="small" :min="-180" :max="180" :disabled="!canWrite" @change="(v: unknown) => { l.rotation = Number(v || 0); onLayerFieldChange(); }" /></label>
                </div>
                <div v-if="l.type === 'image'" class="layer-field">
                  <span>图片源</span>
                  <Input :value="l.source" size="small" placeholder="company.logo / asset:<code>" :disabled="!canWrite" @change="(e: Event) => { l.source = (e.target as HTMLInputElement).value; onLayerFieldChange(); }" />
                </div>
                <div v-if="l.type === 'barcode' || l.type === 'qrcode'" class="layer-field">
                  <span>内容</span>
                  <Input :value="l.content" size="small" :placeholder="docNoPlaceholder" :disabled="!canWrite" @change="(e: Event) => { l.content = (e.target as HTMLInputElement).value; onLayerFieldChange(); }" />
                </div>
                <div v-if="l.type === 'barcode'" class="layer-field">
                  <span>类型</span>
                  <Select :value="l.barcode_type || 'CODE128'" size="small" style="width: 110px" :disabled="!canWrite" :options="[{ value: 'CODE128', label: 'CODE128' }, { value: 'CODE39', label: 'CODE39' }, { value: 'EAN13', label: 'EAN13' }]" @change="(v: unknown) => { l.barcode_type = String(v || 'CODE128'); onLayerFieldChange(); }" />
                  <label class="layer-check"><Switch size="small" :checked="Boolean(l.show_text)" :disabled="!canWrite" @change="(v: unknown) => { l.show_text = Boolean(v); onLayerFieldChange(); }" /> 显示文字</label>
                </div>
              </div>
            </div>
          </aside>

          <!-- Center canvas / JSON -->
          <main class="dz-center" @click="clearSelection">
            <div v-if="mode === 'visual'" class="canvas-scroll">
              <div class="paper-holder" :style="{ width: `${paperWidthPx * zoomScale}px`, minHeight: `${paperHeightPx * zoomScale}px` }">
                <div class="paper" :style="{ ...paperStyle, transform: `scale(${zoomScale})` }" @click.stop="clearSelection">
                  <TemplateCanvasBlock
                    v-for="b in blocks"
                    :key="b._id"
                    :block="b"
                    :selected-id="selectedId"
                    @select="selectBlock"
                  />
                </div>
                <div class="page-guide" :style="{ top: `${paperHeightPx * zoomScale}px` }">第一页边界</div>
                <div
                  v-for="(l, i) in layers"
                  :key="`layer-${i}`"
                  class="layer-box"
                  :class="{ active: selectedLayerIndex === i, bg: l.type === 'seal' }"
                  :style="layerBoxStyle(l)"
                  @click.stop="selectLayer(i)"
                >
                  <span>{{ l.type }}</span>
                </div>
              </div>
            </div>

            <div v-else class="json-mode">
              <div class="json-head">
                <span class="df-muted">高级 JSON 模式：直接编辑 TemplateModel（schema_version=1），切回可视化或保存时会做完整服务端校验。</span>
                <Button size="small" type="primary" @click="toVisualMode">应用到画布</Button>
              </div>
              <div v-if="jsonError" class="json-error">{{ jsonError }}</div>
              <textarea v-model="jsonText" class="json-editor" spellcheck="false" />
            </div>
          </main>

          <!-- Right panel -->
          <aside class="dz-right">
            <template v-if="selectedBlock && mode === 'visual'">
              <div class="dz-section-title">区块属性</div>
              <div class="block-toolbar">
                <Button size="small" :disabled="!canWrite || !selectedCanMove(-1)" title="Alt+↑" @click="moveSelected(-1)">上移</Button>
                <Button size="small" :disabled="!canWrite || !selectedCanMove(1)" title="Alt+↓" @click="moveSelected(1)">下移</Button>
                <Button size="small" :disabled="!canWrite" @click="duplicateSelected">复制</Button>
                <Button size="small" danger :disabled="!canWrite" title="Delete" @click="deleteSelected">删除</Button>
              </div>
              <TemplateBlockProps :block="selectedBlock" :variables="variables" @change="markChange" />
            </template>
            <template v-else-if="mode === 'visual'">
              <div class="dz-section-title">页面与主题设置</div>
              <div class="dz-field-row">
                <span>纸张</span>
                <Select :value="model.page.size" size="small" :options="pageSizeOptions" style="flex: 1" :disabled="!canWrite" @change="(v: unknown) => { model.page.size = String(v || 'A4'); onPageChange(); }" />
              </div>
              <div class="dz-field-row">
                <span>方向</span>
                <Select :value="model.page.orientation || 'PORTRAIT'" size="small" style="flex: 1" :disabled="!canWrite" :options="[{ value: 'PORTRAIT', label: '纵向' }, { value: 'LANDSCAPE', label: '横向' }]" @change="(v: unknown) => { model.page.orientation = String(v || 'PORTRAIT'); onPageChange(); }" />
              </div>
              <div class="dz-field-row">
                <span>打印机类型</span>
                <Select :value="model.page.printer_type || 'STANDARD'" size="small" style="flex: 1" :disabled="!canWrite" :options="[{ value: 'STANDARD', label: '普通（激光/喷墨）' }, { value: 'DOT_MATRIX', label: '针式（纯黑、加粗、无灰底）' }]" @change="(v: unknown) => { model.page.printer_type = String(v || 'STANDARD'); onPageChange(); }" />
              </div>
              <div class="dz-field-row">
                <span>纸张规格名</span>
                <Input :value="model.page.paper_name" size="small" placeholder="如 241*140（Windows 驱动纸张名）" :disabled="!canWrite" @change="(e: Event) => { model.page.paper_name = (e.target as HTMLInputElement).value; markChange(); }" />
              </div>
              <div class="dz-sub-title">页边距（mm）</div>
              <div class="dz-grid4">
                <label>上<InputNumber :value="model.page.margin.top" size="small" :min="0" :max="100" :disabled="!canWrite" @change="(v: unknown) => { model.page.margin.top = Number(v || 0); markChange(); }" /></label>
                <label>右<InputNumber :value="model.page.margin.right" size="small" :min="0" :max="100" :disabled="!canWrite" @change="(v: unknown) => { model.page.margin.right = Number(v || 0); markChange(); }" /></label>
                <label>下<InputNumber :value="model.page.margin.bottom" size="small" :min="0" :max="100" :disabled="!canWrite" @change="(v: unknown) => { model.page.margin.bottom = Number(v || 0); markChange(); }" /></label>
                <label>左<InputNumber :value="model.page.margin.left" size="small" :min="0" :max="100" :disabled="!canWrite" @change="(v: unknown) => { model.page.margin.left = Number(v || 0); markChange(); }" /></label>
              </div>
              <div class="dz-sub-title">打印校正</div>
              <div class="dz-grid4">
                <label>缩放<InputNumber :value="model.page.print_scale ?? 1" size="small" :min="0.5" :max="2" :step="0.05" :disabled="!canWrite" @change="(v: unknown) => { model.page.print_scale = Number(v ?? 1); markChange(); }" /></label>
                <label>横向偏移<InputNumber :value="model.page.print_offset_x ?? 0" size="small" :min="-200" :max="200" :disabled="!canWrite" @change="(v: unknown) => { model.page.print_offset_x = Number(v ?? 0); markChange(); }" /></label>
                <label>纵向偏移<InputNumber :value="model.page.print_offset_y ?? 0" size="small" :min="-200" :max="200" :disabled="!canWrite" @change="(v: unknown) => { model.page.print_offset_y = Number(v ?? 0); markChange(); }" /></label>
                <label>首/尾预留<InputNumber :value="model.page.footer_height ?? 0" size="small" :min="0" :max="100" :disabled="!canWrite" @change="(v: unknown) => { model.page.footer_height = Number(v ?? 0); markChange(); }" /></label>
              </div>
              <div class="dz-sub-title">主题</div>
              <div class="dz-field-row">
                <span>字体</span>
                <Input :value="model.theme.font_family" size="small" :disabled="!canWrite" @change="(e: Event) => { model.theme.font_family = (e.target as HTMLInputElement).value; markChange(); }" />
              </div>
              <div class="dz-grid4">
                <label>字号(pt)<InputNumber :value="model.theme.font_size" size="small" :min="5" :max="72" :step="0.5" :disabled="!canWrite" @change="(v: unknown) => { model.theme.font_size = Number(v || 10.5); markChange(); }" /></label>
                <label>行高<InputNumber :value="model.theme.line_height" size="small" :min="1" :max="3" :step="0.1" :disabled="!canWrite" @change="(v: unknown) => { model.theme.line_height = Number(v || 1.5); markChange(); }" /></label>
                <label>文字色<Input :value="model.theme.color" size="small" :disabled="!canWrite" @change="(e: Event) => { model.theme.color = (e.target as HTMLInputElement).value; markChange(); }" /></label>
                <label>强调色<Input :value="model.theme.accent_color" size="small" :disabled="!canWrite" @change="(e: Event) => { model.theme.accent_color = (e.target as HTMLInputElement).value; markChange(); }" /></label>
              </div>
              <div class="dz-hint" style="margin-top: 12px">点击画布中的区块可编辑其属性；点击图层列表或画布上的图层可调整印章/二维码位置。存盘后请用「预览 PDF」查看最终效果（存储后校验并生成最终 PDF）。</div>
            </template>
            <template v-else>
              <div class="dz-section-title">JSON 模式</div>
              <div class="dz-hint">左侧切换回可视化模式后可在右侧编辑页面与主题属性。也可以在 JSON 中直接编辑 page / theme / blocks / layers。</div>
            </template>
          </aside>
        </div>

        <footer class="dz-statusbar">
          <span>选中路径：{{ selectedBlock ? blockLabel(selectedBlock.type) : selectedLayerIndex !== null ? `图层 ${selectedLayerIndex + 1}` : '未选择' }}</span>
          <span>区块数：{{ blocks.length }} 顶层 · 容器内：{{ selectedBlock ? (selectedBlock.blocks?.length || 0) : '-' }}</span>
          <span>图层数：{{ layers.length }}</span>
          <span v-if="dirty" class="dz-dirty">未保存</span>
          <span class="dz-hints">Ctrl+S 保存 · Ctrl+Z 撤销 · Ctrl+Y 重做 · Delete 删除选中 · Alt+↑/↓ 移动 · Esc 取消选择</span>
        </footer>
      </template>
    </Spin>

    <Modal v-model:open="changeNoteOpen" title="保存模板新版本" width="460px" :confirm-loading="saving" ok-text="保存为新版本" cancel-text="取消" @ok="doSave">
      <div class="df-hint" style="margin-bottom: 10px">每次保存都会生成新版本（当前 v{{ template?.current_version }} → v{{ (template?.current_version || 1) + 1 }}），可随时回滚。</div>
      <div class="df-field">
        <label>变更说明（可选）</label>
        <Input v-model:value="changeNote" placeholder="例如：调整条款区字号与签章位" @press-enter="doSave" />
      </div>
    </Modal>

    <Modal v-model:open="previewOpen" :title="`已保存版本预览：${previewName}`" width="860px" :footer="null">
      <PdfPreview :bytes="previewBytes" :min-height="480" />
    </Modal>
  </div>
</template>

<style scoped>
.designer {
  height: 100vh;
  display: flex;
  flex-direction: column;
  background: var(--df-bg);
  overflow: hidden;
}
.designer > .ant-spin-nested-loading,
.designer > .ant-spin-nested-loading > .ant-spin-container {
  height: 100%;
}
.designer-error {
  padding: 40px;
}
.dz-topbar {
  height: 56px;
  background: #ffffff;
  border-bottom: 1px solid var(--df-border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 16px;
  gap: 12px;
  flex: 0 0 auto;
}
.dz-top-left {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.dz-name {
  font-size: 15px;
  font-weight: 800;
  color: #1c2430;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 360px;
}
.dz-meta {
  font-size: 11.5px;
  color: #98a2b3;
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.dz-version {
  font-family: Consolas, monospace;
  color: #1660d6;
}
.dz-dirty {
  color: #d98b1f;
  font-weight: 600;
}
.dz-top-right {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.dz-zoom {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: #667085;
  margin-right: 4px;
}
.dz-body {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 264px minmax(0, 1fr) 330px;
}
.dz-left,
.dz-right {
  background: #ffffff;
  overflow-y: auto;
  padding: 12px;
  border-right: 1px solid var(--df-border);
}
.dz-right {
  border-right: none;
  border-left: 1px solid var(--df-border);
}
.dz-section {
  margin-bottom: 16px;
}
.dz-section-title {
  font-size: 13px;
  font-weight: 800;
  color: #1c2430;
  margin-bottom: 8px;
  display: flex;
  align-items: center;
  gap: 2px;
  flex-wrap: wrap;
}
.dz-sub-title {
  font-size: 12px;
  font-weight: 700;
  color: #4b5563;
  margin: 12px 0 6px;
}
.dz-palette-group {
  margin-bottom: 8px;
}
.dz-palette-label {
  font-size: 11px;
  color: #98a2b3;
  margin-bottom: 4px;
}
.dz-palette-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
}
.dz-palette-btn {
  border: 1px solid #dbe6f5;
  background: #f5f9ff;
  color: #1d4ed8;
  border-radius: 7px;
  padding: 6px 4px;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
}
.dz-palette-btn:hover:not(:disabled) {
  background: #e6f1ff;
  border-color: #9cc4ff;
}
.dz-palette-btn:disabled {
  opacity: 0.5;
  cursor: default;
}
.dz-hint {
  font-size: 11.5px;
  color: #98a2b3;
  line-height: 1.6;
  margin-top: 6px;
}
.dz-center {
  min-width: 0;
  overflow: auto;
  background: #e9edf3;
}
.canvas-scroll {
  padding: 20px;
  display: flex;
  justify-content: center;
  min-height: 100%;
}
.paper-holder {
  position: relative;
  flex: 0 0 auto;
}
.paper {
  position: absolute;
  left: 0;
  top: 0;
  background: #ffffff;
  box-shadow: 0 6px 24px rgba(15, 23, 42, 0.16);
  transform-origin: top left;
  box-sizing: border-box;
  cursor: default;
}
.page-guide {
  position: absolute;
  left: -10px;
  right: -10px;
  border-top: 1px dashed #9aa8bd;
  font-size: 10px;
  color: #7b8799;
  text-align: right;
  padding-top: 2px;
  pointer-events: none;
}
.layer-box {
  position: absolute;
  border: 1.5px dashed #7c3aed;
  background: rgba(124, 58, 237, 0.10);
  color: #5b21b6;
  font-size: 10px;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  box-sizing: border-box;
  transform-origin: center center;
  z-index: 5;
}
.layer-box.bg {
  border-color: #dc2626;
  background: rgba(220, 38, 38, 0.10);
  color: #991b1b;
  border-radius: 50%;
}
.layer-box.active {
  box-shadow: 0 0 0 3px rgba(124, 58, 237, 0.3);
}
.json-mode {
  padding: 14px;
  height: 100%;
  display: flex;
  flex-direction: column;
  gap: 8px;
  box-sizing: border-box;
}
.json-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}
.json-error {
  background: #fdecec;
  color: #c03535;
  padding: 8px 12px;
  border-radius: 8px;
  font-size: 12.5px;
}
.json-editor {
  flex: 1;
  min-height: 500px;
  width: 100%;
  font-family: Consolas, 'Courier New', monospace;
  font-size: 12.5px;
  line-height: 1.55;
  border: 1px solid var(--df-border);
  border-radius: 8px;
  padding: 10px 12px;
  resize: vertical;
  background: #ffffff;
  outline: none;
  box-sizing: border-box;
}
.block-toolbar {
  display: flex;
  gap: 6px;
  margin-bottom: 10px;
  flex-wrap: wrap;
}
.dz-field-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
  font-size: 12.5px;
  color: #4b5563;
}
.dz-field-row > span {
  width: 72px;
  flex: 0 0 auto;
}
.dz-grid4 {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
}
.dz-grid4 label {
  display: flex;
  flex-direction: column;
  gap: 3px;
  font-size: 11.5px;
  color: #667085;
}
.layer-card {
  border: 1px solid var(--df-border-soft);
  border-radius: 8px;
  padding: 8px;
  margin-bottom: 8px;
  background: #fbfcfe;
  cursor: pointer;
}
.layer-card.active {
  border-color: #7c3aed;
  box-shadow: 0 0 0 2px rgba(124, 58, 237, 0.15);
}
.layer-head {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 6px;
}
.layer-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
}
.layer-grid label {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 11px;
  color: #667085;
}
.layer-field {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 6px;
  font-size: 11.5px;
  color: #667085;
}
.layer-check {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 11.5px;
}
.dz-statusbar {
  height: 30px;
  flex: 0 0 auto;
  background: #ffffff;
  border-top: 1px solid var(--df-border);
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 0 16px;
  font-size: 11.5px;
  color: #667085;
}
.dz-hints {
  margin-left: auto;
  color: #98a2b3;
}
</style>
