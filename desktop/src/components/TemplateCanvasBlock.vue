<script setup lang="ts">
import { computed } from 'vue';
import type { CSSProperties } from 'vue';
import type { TemplateBlock } from '@/api/types';

defineOptions({ name: 'TemplateCanvasBlock' });

const props = defineProps<{
  block: TemplateBlock;
  selectedId: string | null;
  depth?: number;
}>();

const emit = defineEmits<{ (e: 'select', id: string): void }>();

const blockId = computed(() => (props.block as TemplateBlock & { _id?: string })._id || '');
const defaultPageFormat = '第 {{page.current}} / {{page.total}} 页';

const isSelected = computed(() => blockId.value !== '' && props.selectedId === blockId.value);

function onClick(event: MouseEvent): void {
  event.stopPropagation();
  if (blockId.value) emit('select', blockId.value);
}

const textStyle = computed<CSSProperties>(() => {
  const st = props.block.style;
  if (!st) return {};
  return {
    fontSize: st.font_size ? `${st.font_size}pt` : undefined,
    fontWeight: st.bold ? 700 : undefined,
    fontStyle: st.italic ? 'italic' : undefined,
    textAlign: (st.align as CSSProperties['textAlign']) || undefined,
    color: st.color || undefined,
  };
});

const vars = computed(() => {
  const list: { label: string; width: string }[] = [];
  const cols = props.block.columns || [];
  for (const c of cols) {
    const raw = (c.blocks || [])[0];
    list.push({ label: raw?.content || '', width: c.width || 'auto' });
  }
  return list;
});
</script>

<template>
  <div class="cv-block" :class="{ selected: isSelected, [`cv-${props.block.type}`]: true }" @click="onClick">
    <template v-if="props.block.type === 'header' || props.block.type === 'body' || props.block.type === 'footer'">
      <div class="cv-container-label">{{ props.block.type === 'header' ? '页眉区' : props.block.type === 'body' ? '正文区' : '页脚区' }}</div>
      <div v-if="(props.block.blocks || []).length === 0" class="cv-empty">拖入或点击左侧区块添加内容</div>
      <TemplateCanvasBlock
        v-for="child in props.block.blocks || []"
        :key="(child as TemplateBlock & { _id?: string })._id"
        :block="child"
        :selected-id="props.selectedId"
        :depth="(props.depth || 0) + 1"
        @select="(id: string) => emit('select', id)"
      />
    </template>

    <template v-else-if="props.block.type === 'text'">
      <div class="cv-text" :style="textStyle">{{ props.block.content || '（空文本）' }}</div>
    </template>

    <template v-else-if="props.block.type === 'image'">
      <div class="cv-image" :style="{ width: `${typeof props.block.width === 'number' ? props.block.width : 30}mm`, height: `${props.block.height || 30}mm` }">
        <span>图片：{{ props.block.source || '未设置' }}</span>
      </div>
    </template>

    <template v-else-if="props.block.type === 'row'">
      <div class="cv-row" :style="{ gap: `${props.block.gap || 3}mm`, justifyContent: props.block.align === 'center' ? 'center' : props.block.align === 'right' ? 'flex-end' : props.block.align === 'justify' ? 'space-between' : 'flex-start' }">
        <div v-for="(col, ci) in props.block.columns || []" :key="ci" class="cv-col" :style="{ width: col.width || 'auto', flex: col.width ? `0 0 ${col.width}` : '1 1 0' }">
          <TemplateCanvasBlock
            v-for="child in col.blocks || []"
            :key="(child as TemplateBlock & { _id?: string })._id"
            :block="child"
            :selected-id="props.selectedId"
            :depth="(props.depth || 0) + 1"
            @select="(id: string) => emit('select', id)"
          />
        </div>
      </div>
    </template>

    <template v-else-if="props.block.type === 'column'">
      <div class="cv-col" :style="{ width: typeof props.block.width === 'string' ? props.block.width : '50%' }">
        <TemplateCanvasBlock
          v-for="child in props.block.blocks || []"
          :key="(child as TemplateBlock & { _id?: string })._id"
          :block="child"
          :selected-id="props.selectedId"
          :depth="(props.depth || 0) + 1"
          @select="(id: string) => emit('select', id)"
        />
      </div>
    </template>

    <template v-else-if="props.block.type === 'spacer'">
      <div class="cv-spacer" :style="{ height: `${Math.max(props.block.height || 2, 1)}mm` }"><span>间距 {{ props.block.height || 2 }}mm</span></div>
    </template>

    <template v-else-if="props.block.type === 'divider'">
      <div class="cv-divider" :style="{ borderTopWidth: `${props.block.thickness || 0.5}pt`, borderTopColor: props.block.color || '#1f2328' }" />
    </template>

    <template v-else-if="props.block.type === 'table'">
      <table class="cv-table">
        <thead>
          <tr>
            <th v-for="(col, i) in props.block.columns || []" :key="i" :style="{ width: col.width, textAlign: (col.align as 'left' | 'center' | 'right' | undefined) || 'left' }">{{ col.title || col.field }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in 2" :key="r">
            <td v-for="(col, i) in props.block.columns || []" :key="i" :style="{ textAlign: (col.align as 'left' | 'center' | 'right' | undefined) || 'left' }">示例{{ r }}</td>
          </tr>
        </tbody>
      </table>
    </template>

    <template v-else-if="props.block.type === 'clauses'">
      <div class="cv-clauses">
        <div class="cv-clauses-title">{{ props.block.title || '条款' }}</div>
        <div class="cv-clause-line">一、{{ props.block.bullet === 'num' ? '1.' : '' }}示例条款内容（实际预览读取单据条款快照）</div>
        <div class="cv-clause-line">{{ props.block.bullet === 'num' ? '2.' : '二、' }}示例条款内容二</div>
      </div>
    </template>

    <template v-else-if="props.block.type === 'signature'">
      <div class="cv-signature" :style="{ minHeight: `${props.block.height || 30}mm` }">
        <div class="cv-sign-side">{{ props.block.left?.label || '甲方（盖章）：' }}</div>
        <div class="cv-sign-side">{{ props.block.right?.label || '乙方（盖章）：' }}</div>
      </div>
    </template>

    <template v-else-if="props.block.type === 'conditional'">
      <div class="cv-cond-label">条件：{{ props.block.condition || '未设置' }}</div>
      <div class="cv-cond-branch">
        <span class="cv-branch-tag">Then</span>
        <TemplateCanvasBlock
          v-for="child in props.block.then || []"
          :key="(child as TemplateBlock & { _id?: string })._id"
          :block="child"
          :selected-id="props.selectedId"
          :depth="(props.depth || 0) + 1"
          @select="(id: string) => emit('select', id)"
        />
      </div>
      <div v-if="(props.block.else || []).length > 0" class="cv-cond-branch">
        <span class="cv-branch-tag">Else</span>
        <TemplateCanvasBlock
          v-for="child in props.block.else || []"
          :key="(child as TemplateBlock & { _id?: string })._id"
          :block="child"
          :selected-id="props.selectedId"
          :depth="(props.depth || 0) + 1"
          @select="(id: string) => emit('select', id)"
        />
      </div>
    </template>

    <template v-else-if="props.block.type === 'loop'">
      <div class="cv-cond-label">循环：{{ props.block.source }} → {{ props.block.item_name || 'item' }}</div>
      <div class="cv-cond-branch">
        <TemplateCanvasBlock
          v-for="child in props.block.blocks || []"
          :key="(child as TemplateBlock & { _id?: string })._id"
          :block="child"
          :selected-id="props.selectedId"
          :depth="(props.depth || 0) + 1"
          @select="(id: string) => emit('select', id)"
        />
      </div>
    </template>

    <template v-else-if="props.block.type === 'watermark'">
      <div class="cv-watermark">{{ props.block.text || props.block.content || '水印' }}</div>
    </template>

    <template v-else-if="props.block.type === 'page_number'">
      <div class="cv-placeholder">{{ props.block.format || defaultPageFormat }}（页脚，由打印渲染）</div>
    </template>

    <template v-else-if="props.block.type === 'page_break'">
      <div class="cv-pagebreak">— 分页 —</div>
    </template>

    <template v-else-if="props.block.type === 'barcode'">
      <div class="cv-placeholder">条形码：{{ props.block.content }}（{{ props.block.barcode_type || 'CODE128' }}）</div>
    </template>

    <template v-else-if="props.block.type === 'qrcode'">
      <div class="cv-placeholder">二维码：{{ props.block.content }}</div>
    </template>

    <template v-else>
      <div class="cv-placeholder">{{ props.block.type }}<span v-for="(v, i) in vars" :key="i" style="display:none">{{ v.label }}</span></div>
    </template>
  </div>
</template>

<style scoped>
.cv-block {
  position: relative;
  border: 1px solid transparent;
  border-radius: 3px;
  padding: 1px;
  cursor: pointer;
  min-height: 8px;
}
.cv-block:hover {
  border-color: #9cc4ff;
  background: rgba(22, 119, 255, 0.03);
}
.cv-block.selected {
  border-color: #1677ff;
  box-shadow: 0 0 0 2px rgba(22, 119, 255, 0.18);
  background: rgba(22, 119, 255, 0.04);
}
.cv-container-label {
  font-size: 9px;
  color: #98a2b3;
  letter-spacing: 0.5px;
  margin-bottom: 2px;
  user-select: none;
}
.cv-empty {
  border: 1px dashed #cbd5e1;
  color: #98a2b3;
  font-size: 10px;
  text-align: center;
  padding: 8px;
  border-radius: 3px;
}
.cv-text {
  white-space: pre-wrap;
  word-break: break-word;
  padding: 1px 2px;
}
.cv-image {
  background: repeating-conic-gradient(#eef1f5 0% 25%, #ffffff 0% 50%) 50% / 10px 10px;
  border: 1px dashed #cbd5e1;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 9px;
  color: #667085;
  text-align: center;
}
.cv-row {
  display: flex;
  align-items: flex-start;
}
.cv-col {
  min-width: 0;
}
.cv-spacer {
  display: flex;
  align-items: center;
  justify-content: center;
  background: repeating-linear-gradient(45deg, #f8fafc, #f8fafc 4px, #eef2f7 4px, #eef2f7 8px);
  border: 1px dashed #e2e8f0;
  font-size: 8px;
  color: #98a2b3;
  min-height: 1mm;
}
.cv-divider {
  border-top-style: solid;
  margin: 2px 0;
}
.cv-table {
  width: 100%;
  border-collapse: collapse;
  table-layout: fixed;
  font-size: 0.82em;
}
.cv-table th,
.cv-table td {
  border: 1px solid #94a3b8;
  padding: 2px 4px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.cv-table th {
  background: #eef2f7;
  font-weight: 600;
}
.cv-clauses-title {
  font-weight: 700;
  margin-bottom: 2px;
}
.cv-clause-line {
  font-size: 0.9em;
  color: #475467;
}
.cv-signature {
  display: flex;
  justify-content: space-between;
  gap: 6mm;
  align-items: flex-end;
  padding: 2mm 0;
}
.cv-sign-side {
  width: 48%;
  border-bottom: 1px dotted #cbd5e1;
  font-size: 0.95em;
}
.cv-cond-label {
  font-size: 9px;
  color: #7c4a03;
  background: #fff7e8;
  border-radius: 3px;
  padding: 1px 4px;
  display: inline-block;
  margin-bottom: 2px;
}
.cv-cond-branch {
  border-left: 2px solid #f0c36d;
  padding-left: 4px;
  margin: 2px 0;
}
.cv-branch-tag {
  font-size: 8px;
  color: #b25e09;
  text-transform: uppercase;
  margin-right: 4px;
}
.cv-watermark {
  font-size: 1.8em;
  font-weight: 700;
  color: rgba(0, 0, 0, 0.15);
  text-align: center;
  padding: 6px;
}
.cv-placeholder {
  font-size: 10px;
  color: #667085;
  background: #f4f7fb;
  border: 1px dashed #cbd5e1;
  border-radius: 3px;
  padding: 4px 6px;
}
.cv-pagebreak {
  text-align: center;
  font-size: 9px;
  color: #98a2b3;
  border-top: 1px dashed #94a3b8;
  padding: 2px 0;
}
</style>
