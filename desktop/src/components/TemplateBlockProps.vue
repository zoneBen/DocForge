<script setup lang="ts">
import { computed } from 'vue';
import { Button, Input, InputNumber, Select, Switch } from 'ant-design-vue';
import type { TemplateBlock, TemplateColumn, VariableInfo } from '@/api/types';
import { blockLabel, createBlock } from '@/features/templates/templateDefaults';

const props = defineProps<{
  block: TemplateBlock;
  variables: VariableInfo[];
}>();

const emit = defineEmits<{
  (e: 'change'): void;
}>();

const pageFormatPlaceholder = '第 {{page.current}} / {{page.total}} 页';
const textVars = computed(() => props.variables.filter((v) => !v.dynamic && v.group !== 'document.lines' && v.group !== 'document.clauses'));

const alignOptions = [
  { value: '', label: '默认' },
  { value: 'left', label: '左对齐' },
  { value: 'center', label: '居中' },
  { value: 'right', label: '右对齐' },
  { value: 'justify', label: '两端对齐' },
];
const fitOptions = [
  { value: 'contain', label: '完整显示 contain' },
  { value: 'cover', label: '裁剪填充 cover' },
  { value: 'fill', label: '拉伸 fill' },
];
const bounceOptions = [
  { value: 'cn', label: '一、二、三…' },
  { value: 'num', label: '1、2、3…' },
];
const sourceOptions = [
  { value: 'company.logo', label: '公司 Logo' },
  { value: 'company.seal', label: '公司印章' },
  { value: 'company.signature', label: '公司签名' },
];
const tableSourceOptions = [
  { value: 'document.lines', label: '单据明细 document.lines' },
  { value: 'document.clauses', label: '单据条款 document.clauses' },
];
const fieldOptionsBySource: Record<string, { value: string; label: string }[]> = {
  'document.lines': [
    { value: 'line_no', label: '序号 line_no' },
    { value: 'product_code', label: '商品编码 product_code' },
    { value: 'product_name', label: '商品名称 product_name' },
    { value: 'spec', label: '规格 spec' },
    { value: 'unit_name', label: '单位 unit_name' },
    { value: 'quantity', label: '数量 quantity' },
    { value: 'unit_price', label: '单价 unit_price' },
    { value: 'amount', label: '金额 amount' },
    { value: 'remark', label: '备注 remark' },
  ],
  'document.clauses': [
    { value: 'seq_no', label: '序号 seq_no' },
    { value: 'title', label: '条款标题 title' },
    { value: 'content', label: '条款内容 content' },
  ],
};
const formatOptions = [
  { value: '', label: '无' },
  { value: 'money', label: '金额 money' },
  { value: 'amount_cn', label: '大写金额 amount_cn' },
  { value: 'date', label: '日期 date' },
  { value: 'datetime', label: '日期时间 datetime' },
  { value: 'upper', label: '大写 upper' },
];

function ensureStyle(): void {
  if (!props.block.style) props.block.style = {};
}

function appendVariable(ev: unknown): void {
  const path = ev ? String(ev) : '';
  if (!path) return;
  props.block.content = `${props.block.content || ''}{{${path}}}`;
  emit('change');
}

function fieldOptions(): { value: string; label: string }[] {
  return fieldOptionsBySource[props.block.source || 'document.lines'] || fieldOptionsBySource['document.lines'];
}

function addColumn(): void {
  if (!props.block.columns) props.block.columns = [];
  if (props.block.columns.length >= 20) return;
  props.block.columns = [...props.block.columns, { field: 'product_name', title: '列', width: '10%', align: '', format: '' }];
  emit('change');
}

function removeColumn(index: number): void {
  props.block.columns = (props.block.columns || []).filter((_, i) => i !== index);
  emit('change');
}

function moveColumn(index: number, delta: number): void {
  const cols = [...(props.block.columns || [])];
  const target = index + delta;
  if (target < 0 || target >= cols.length) return;
  [cols[index], cols[target]] = [cols[target], cols[index]];
  props.block.columns = cols;
  emit('change');
}

function onTableSourceChange(value: unknown): void {
  props.block.source = value ? String(value) : 'document.lines';
  const allowed = new Set(fieldOptions().map((f) => f.value));
  props.block.columns = (props.block.columns || []).map((c) => ({ ...c, field: allowed.has(c.field || '') ? c.field : 'product_name' }));
  emit('change');
}

function addRowColumn(): void {
  if (!props.block.columns) props.block.columns = [];
  if (props.block.columns.length >= 8) return;
  const col: TemplateColumn = { width: '50%', blocks: [createBlock('text')] };
  props.block.columns = [...props.block.columns, col];
  emit('change');
}

function removeRowColumn(index: number): void {
  if ((props.block.columns || []).length <= 1) return;
  props.block.columns = (props.block.columns || []).filter((_, i) => i !== index);
  emit('change');
}
</script>

<template>
  <div class="props">
    <div class="props-head">
      <span class="props-type">{{ blockLabel(props.block.type) }}</span>
      <span class="df-hint">{{ props.block.type }}</span>
    </div>

    <!-- text -->
    <template v-if="props.block.type === 'text'">
      <div class="df-field">
        <label>文本内容（支持变量与过滤器，如 <code v-pre>{{document.doc_no | upper}}</code>）</label>
        <Input.TextArea v-model:value="props.block.content" :auto-size="{ minRows: 4, maxRows: 12 }" @change="emit('change')" />
      </div>
      <div class="df-field">
        <label>插入变量</label>
        <Select placeholder="选择变量追加到文本末尾" show-search option-filter-prop="label" :options="textVars.map((v) => ({ value: v.path, label: `${v.path}（${v.label}）` }))" @change="appendVariable" />
      </div>
      <div class="grid2">
        <div class="df-field">
          <label>字号 (pt)</label>
          <InputNumber :value="props.block.style?.font_size" :min="5" :max="72" style="width: 100%" @change="(v: unknown) => { ensureStyle(); props.block.style!.font_size = v === null || v === undefined ? undefined : Number(v); emit('change'); }" />
        </div>
        <div class="df-field">
          <label>对齐</label>
          <Select :value="props.block.style?.align || ''" :options="alignOptions" @change="(v: unknown) => { ensureStyle(); props.block.style!.align = v ? String(v) : undefined; emit('change'); }" />
        </div>
        <div class="df-field">
          <label>颜色</label>
          <Input :value="props.block.style?.color" placeholder="#1f2328" @change="(e: Event) => { ensureStyle(); props.block.style!.color = (e.target as HTMLInputElement).value || undefined; emit('change'); }" />
        </div>
        <div class="df-field">
          <label>样式</label>
          <div class="switch-row">
            <label><Switch size="small" :checked="props.block.style?.bold" @change="(v: unknown) => { ensureStyle(); props.block.style!.bold = Boolean(v); emit('change'); }" /> 加粗</label>
            <label><Switch size="small" :checked="props.block.style?.italic" @change="(v: unknown) => { ensureStyle(); props.block.style!.italic = Boolean(v); emit('change'); }" /> 斜体</label>
          </div>
        </div>
      </div>
    </template>

    <!-- image -->
    <template v-else-if="props.block.type === 'image'">
      <div class="df-field">
        <label>图片源</label>
        <Select :value="props.block.source" :options="sourceOptions" show-search @change="(v: unknown) => { props.block.source = String(v || ''); emit('change'); }" />
      </div>
      <div class="df-field">
        <label>自定义图片源（asset:&lt;code&gt; 或 data:image URI）</label>
        <Input :value="props.block.source" @change="(e: Event) => { props.block.source = (e.target as HTMLInputElement).value; emit('change'); }" />
      </div>
      <div class="grid2">
        <div class="df-field">
          <label>宽 (mm)</label>
          <InputNumber :value="typeof props.block.width === 'number' ? props.block.width : 0" :min="0" :max="500" style="width: 100%" @change="(v: unknown) => { props.block.width = v === null ? 0 : Number(v); emit('change'); }" />
        </div>
        <div class="df-field">
          <label>高 (mm)</label>
          <InputNumber :value="props.block.height || 0" :min="0" :max="500" style="width: 100%" @change="(v: unknown) => { props.block.height = v === null ? 0 : Number(v); emit('change'); }" />
        </div>
      </div>
      <div class="df-field">
        <label>填充方式</label>
        <Select :value="props.block.fit || 'contain'" :options="fitOptions" @change="(v: unknown) => { props.block.fit = String(v || 'contain'); emit('change'); }" />
      </div>
    </template>

    <!-- row -->
    <template v-else-if="props.block.type === 'row'">
      <div class="grid2">
        <div class="df-field">
          <label>分栏间距 (mm)</label>
          <InputNumber :value="props.block.gap || 0" :min="0" :max="50" style="width: 100%" @change="(v: unknown) => { props.block.gap = v === null ? 0 : Number(v); emit('change'); }" />
        </div>
        <div class="df-field">
          <label>对齐</label>
          <Select :value="props.block.align || ''" :options="alignOptions" @change="(v: unknown) => { props.block.align = v ? String(v) : undefined; emit('change'); }" />
        </div>
      </div>
      <div class="df-field">
        <label>列配置（{{ (props.block.columns || []).length }} / 8）</label>
        <div v-for="(col, ci) in props.block.columns || []" :key="ci" class="col-row">
          <span class="col-index">{{ ci + 1 }}</span>
          <Input size="small" :value="col.width" placeholder="如 30%" @change="(e: Event) => { col.width = (e.target as HTMLInputElement).value; emit('change'); }" />
          <span class="df-hint">{{ (col.blocks || []).length }} 个区块</span>
          <Button size="small" danger :disabled="(props.block.columns || []).length <= 1" @click="removeRowColumn(ci)">删</Button>
        </div>
        <Button size="small" type="dashed" :disabled="(props.block.columns || []).length >= 8" @click="addRowColumn">＋ 添加列</Button>
      </div>
    </template>

    <!-- column -->
    <template v-else-if="props.block.type === 'column'">
      <div class="df-field">
        <label>列宽（CSS 长度，如 50%）</label>
        <Input :value="typeof props.block.width === 'string' ? props.block.width : ''" placeholder="50%" @change="(e: Event) => { props.block.width = (e.target as HTMLInputElement).value; emit('change'); }" />
      </div>
    </template>

    <template v-else-if="props.block.type === 'spacer'">
      <div class="df-field">
        <label>高度 (mm)</label>
        <InputNumber :value="props.block.height || 2" :min="0.5" :max="500" :step="1" style="width: 100%" @change="(v: unknown) => { props.block.height = v === null ? 2 : Number(v); emit('change'); }" />
      </div>
    </template>

    <template v-else-if="props.block.type === 'divider'">
      <div class="grid2">
        <div class="df-field">
          <label>粗细 (pt)</label>
          <InputNumber :value="props.block.thickness || 0.5" :min="0" :max="10" :step="0.25" style="width: 100%" @change="(v: unknown) => { props.block.thickness = v === null ? 0.5 : Number(v); emit('change'); }" />
        </div>
        <div class="df-field">
          <label>颜色</label>
          <Input :value="props.block.color || '#1f2328'" @change="(e: Event) => { props.block.color = (e.target as HTMLInputElement).value; emit('change'); }" />
        </div>
      </div>
    </template>

    <!-- table -->
    <template v-else-if="props.block.type === 'table'">
      <div class="df-field">
        <label>数据源</label>
        <Select :value="props.block.source || 'document.lines'" :options="tableSourceOptions" @change="onTableSourceChange" />
      </div>
      <div class="grid2">
        <div class="df-field">
          <label>行高 (mm，0=自动)</label>
          <InputNumber :value="props.block.row_height || 0" :min="0" :max="100" style="width: 100%" @change="(v: unknown) => { props.block.row_height = v === null ? 0 : Number(v); emit('change'); }" />
        </div>
        <div class="df-field">
          <label>表头</label>
          <div><label><Switch size="small" :checked="Boolean(props.block.header_repeat)" @change="(v: unknown) => { props.block.header_repeat = Boolean(v); emit('change'); }" /> 跨页重复表头</label></div>
        </div>
      </div>
      <div class="df-field">
        <label>列定义（{{ (props.block.columns || []).length }} 列）</label>
        <div v-for="(col, ci) in props.block.columns || []" :key="ci" class="table-col-card">
          <div class="col-row">
            <span class="col-index">{{ ci + 1 }}</span>
            <Select size="small" :value="col.field" :options="fieldOptions()" show-search style="flex: 1" @change="(v: unknown) => { col.field = String(v || 'product_name'); emit('change'); }" />
            <Button size="small" :disabled="ci === 0" @click="moveColumn(ci, -1)">↑</Button>
            <Button size="small" :disabled="ci === (props.block.columns || []).length - 1" @click="moveColumn(ci, 1)">↓</Button>
            <Button size="small" danger @click="removeColumn(ci)">✕</Button>
          </div>
          <div class="col-row">
            <Input size="small" :value="col.title" placeholder="表头" style="flex: 1" @change="(e: Event) => { col.title = (e.target as HTMLInputElement).value; emit('change'); }" />
            <Input size="small" :value="col.width" placeholder="宽度 12%" style="width: 86px" @change="(e: Event) => { col.width = (e.target as HTMLInputElement).value; emit('change'); }" />
            <Select size="small" :value="col.align || ''" :options="alignOptions" style="width: 84px" @change="(v: unknown) => { col.align = v ? String(v) : undefined; emit('change'); }" />
            <Select size="small" :value="col.format || ''" :options="formatOptions" style="width: 116px" @change="(v: unknown) => { col.format = v ? String(v) : undefined; emit('change'); }" />
          </div>
        </div>
        <Button size="small" type="dashed" :disabled="(props.block.columns || []).length >= 20" @click="addColumn">＋ 添加列</Button>
      </div>
    </template>

    <!-- clauses -->
    <template v-else-if="props.block.type === 'clauses'">
      <div class="df-field">
        <label>区块标题</label>
        <Input :value="props.block.title" placeholder="条款" @change="(e: Event) => { props.block.title = (e.target as HTMLInputElement).value; emit('change'); }" />
      </div>
      <div class="grid2">
        <div class="df-field">
          <label>编号样式</label>
          <Select :value="props.block.bullet || 'cn'" :options="bounceOptions" @change="(v: unknown) => { props.block.bullet = String(v || 'cn'); emit('change'); }" />
        </div>
        <div class="df-field">
          <label>编号</label>
          <div><label><Switch size="small" :checked="props.block.numbered !== false" @change="(v: unknown) => { props.block.numbered = Boolean(v); emit('change'); }" /> 自动编号</label></div>
        </div>
        <div class="df-field">
          <label>字号 (pt)</label>
          <InputNumber :value="props.block.font_size || 9.5" :min="5" :max="72" style="width: 100%" @change="(v: unknown) => { props.block.font_size = v === null ? 9.5 : Number(v); emit('change'); }" />
        </div>
        <div class="df-field">
          <label>行高</label>
          <InputNumber :value="props.block.line_height || 1.5" :min="1" :max="3" :step="0.1" style="width: 100%" @change="(v: unknown) => { props.block.line_height = v === null ? 1.5 : Number(v); emit('change'); }" />
        </div>
      </div>
    </template>

    <!-- signature -->
    <template v-else-if="props.block.type === 'signature'">
      <div class="df-field">
        <label>高度 (mm)</label>
        <InputNumber :value="props.block.height || 30" :min="0" :max="500" style="width: 100%" @change="(v: unknown) => { props.block.height = v === null ? 30 : Number(v); emit('change'); }" />
      </div>
      <div class="df-field">
        <label>左侧文字</label>
        <Input :value="props.block.left?.label" @change="(e: Event) => { if (!props.block.left) props.block.left = {}; props.block.left.label = (e.target as HTMLInputElement).value; emit('change'); }" />
      </div>
      <div class="df-field">
        <label>右侧文字</label>
        <Input :value="props.block.right?.label" @change="(e: Event) => { if (!props.block.right) props.block.right = {}; props.block.right.label = (e.target as HTMLInputElement).value; emit('change'); }" />
      </div>
    </template>

    <!-- conditional -->
    <template v-else-if="props.block.type === 'conditional'">
      <div class="df-field">
        <label>条件表达式（path / !path / path == "值" / path &gt; 10）</label>
        <Input :value="props.block.condition" placeholder='如 document.remark 或 document.status == "CONFIRMED"' @change="(e: Event) => { props.block.condition = (e.target as HTMLInputElement).value; emit('change'); }" />
      </div>
      <div class="df-hint">点击画布中的 Then / Else 分支即可在其中添加区块；点击本区块后从左侧添加会追加到 Then 分支。</div>
    </template>

    <!-- loop -->
    <template v-else-if="props.block.type === 'loop'">
      <div class="df-field">
        <label>循环数据源</label>
        <Select :value="props.block.source || 'document.lines'" :options="tableSourceOptions" @change="(v: unknown) => { props.block.source = String(v || 'document.lines'); emit('change'); }" />
      </div>
      <div class="df-field">
        <label>循环变量名</label>
        <Input :value="props.block.item_name || 'item'" @change="(e: Event) => { props.block.item_name = (e.target as HTMLInputElement).value; emit('change'); }" />
      </div>
      <div class="df-hint">在循环区块内部可用 <code v-pre>{{item.字段}}</code> 引用当前行，例如 <code v-pre>{{item.product_name}}</code>。</div>
    </template>

    <template v-else-if="props.block.type === 'watermark'">
      <div class="df-field">
        <label>水印文字</label>
        <Input :value="props.block.text || props.block.content" @change="(e: Event) => { props.block.text = (e.target as HTMLInputElement).value; emit('change'); }" />
      </div>
      <div class="grid2">
        <div class="df-field">
          <label>透明度 (0-1)</label>
          <InputNumber :value="props.block.opacity ?? 0.08" :min="0" :max="1" :step="0.02" style="width: 100%" @change="(v: unknown) => { props.block.opacity = v === null ? 0.08 : Number(v); emit('change'); }" />
        </div>
        <div class="df-field">
          <label>角度</label>
          <InputNumber :value="props.block.angle ?? -30" :min="-360" :max="360" style="width: 100%" @change="(v: unknown) => { props.block.angle = v === null ? -30 : Number(v); emit('change'); }" />
        </div>
      </div>
    </template>

    <template v-else-if="props.block.type === 'page_number'">
      <div class="df-field">
        <label>页码格式（可用 <span v-pre>{{page.current}}</span> / <span v-pre>{{page.total}}</span>）</label>
        <Input :value="props.block.format"  :placeholder="pageFormatPlaceholder" @change="(e: Event) => { props.block.format = (e.target as HTMLInputElement).value; emit('change'); }" />
      </div>
    </template>

    <template v-else-if="props.block.type === 'barcode'">
      <div class="df-field">
        <label>条码内容（可含变量）</label>
        <Input :value="props.block.content" @change="(e: Event) => { props.block.content = (e.target as HTMLInputElement).value; emit('change'); }" />
      </div>
      <div class="grid2">
        <div class="df-field">
          <label>条码类型</label>
          <Select :value="props.block.barcode_type || 'CODE128'" :options="[{ value: 'CODE128', label: 'CODE128' }, { value: 'CODE39', label: 'CODE39' }, { value: 'EAN13', label: 'EAN13' }]" @change="(v: unknown) => { props.block.barcode_type = String(v || 'CODE128'); emit('change'); }" />
        </div>
        <div class="df-field">
          <label>显示文字</label>
          <div><Switch size="small" :checked="Boolean(props.block.show_text)" @change="(v: unknown) => { props.block.show_text = Boolean(v); emit('change'); }" /></div>
        </div>
        <div class="df-field">
          <label>宽 (mm)</label>
          <InputNumber :value="typeof props.block.width === 'number' ? props.block.width : 50" :min="5" :max="200" style="width: 100%" @change="(v: unknown) => { props.block.width = v === null ? 50 : Number(v); emit('change'); }" />
        </div>
        <div class="df-field">
          <label>高 (mm)</label>
          <InputNumber :value="props.block.height || 15" :min="5" :max="200" style="width: 100%" @change="(v: unknown) => { props.block.height = v === null ? 15 : Number(v); emit('change'); }" />
        </div>
      </div>
    </template>

    <template v-else-if="props.block.type === 'qrcode'">
      <div class="df-field">
        <label>二维码内容（可含变量）</label>
        <Input :value="props.block.content" @change="(e: Event) => { props.block.content = (e.target as HTMLInputElement).value; emit('change'); }" />
      </div>
      <div class="grid2">
        <div class="df-field">
          <label>边长 (mm)</label>
          <InputNumber :value="typeof props.block.width === 'number' ? props.block.width : 25" :min="5" :max="200" style="width: 100%" @change="(v: unknown) => { props.block.width = v === null ? 25 : Number(v); emit('change'); }" />
        </div>
      </div>
    </template>

    <template v-else>
      <div class="df-hint">该区块无需额外属性。可点击左侧区块库向其中添加内容，或使用上方按钮调整顺序 / 删除。</div>
    </template>
  </div>
</template>

<style scoped>
.props {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.props-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  border-bottom: 1px solid var(--df-border-soft);
  padding-bottom: 8px;
}
.props-type {
  font-size: 14px;
  font-weight: 700;
}
.grid2 {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
}
.switch-row {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
  font-size: 12px;
}
.switch-row label,
.df-field label label {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-weight: 400;
  color: #4b5563;
}
.col-row {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 6px;
}
.col-index {
  width: 18px;
  height: 18px;
  border-radius: 5px;
  background: var(--df-primary-soft);
  color: var(--df-primary);
  font-size: 11px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
}
.table-col-card {
  border: 1px solid var(--df-border-soft);
  border-radius: 8px;
  padding: 6px 8px 2px;
  margin-bottom: 6px;
  background: #fbfcfe;
}
</style>
