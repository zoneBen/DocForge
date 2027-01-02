<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { Alert, Button, Modal, Select, Spin, message } from 'ant-design-vue';
import type { PaperForm, PrinterInfo } from '@/api/transport';
import { transport } from '@/api/transport';
import { describeError } from '@/utils/errors';
import PdfPreview from './PdfPreview.vue';

const props = defineProps<{
  open: boolean;
  pdfBase64: string;
  fileName: string;
  title?: string;
  /** 模板默认纸张规格名（如 241*140），存在时自动预选 */
  defaultPaper?: string;
  info?: string;
}>();

const emit = defineEmits<{ (e: 'update:open', value: boolean): void }>();

const visible = computed({
  get: () => props.open,
  set: (v: boolean) => emit('update:open', v),
});

const isDesktop = transport.isTauri;
const printers = ref<PrinterInfo[]>([]);
const papers = ref<PaperForm[]>([]);
const printersLoading = ref(false);
const papersLoading = ref(false);
const printing = ref(false);
const printer = ref('');
const paper = ref('');
const printerError = ref('');
const paperError = ref('');
const actionError = ref('');

const pdfBytes = computed<Uint8Array | null>(() => {
  if (!props.pdfBase64) return null;
  try {
    const bin = atob(props.pdfBase64);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i += 1) bytes[i] = bin.charCodeAt(i);
    return bytes;
  } catch {
    return null;
  }
});

const printerOptions = computed(() => [
  { value: '', label: '系统默认打印机' },
  ...printers.value.map((p) => ({ value: p.name, label: p.isDefault ? `${p.name}（默认）` : p.name })),
]);

const paperOptions = computed(() => [
  { value: '', label: '自动（跟随 PDF 页面尺寸）' },
  ...papers.value.map((f) => ({ value: f.name, label: `${f.name}（${f.widthMm}×${f.heightMm} mm）` })),
]);

async function loadPrinters(): Promise<void> {
  if (!isDesktop) return;
  printersLoading.value = true;
  printerError.value = '';
  try {
    printers.value = await transport.listPrinters();
  } catch (e) {
    printers.value = [];
    printerError.value = describeError(e);
  } finally {
    printersLoading.value = false;
  }
}

async function loadPapers(preserveSelection = false): Promise<void> {
  if (!isDesktop) return;
  papersLoading.value = true;
  paperError.value = '';
  try {
    papers.value = await transport.listPapers(printer.value || undefined);
    if (preserveSelection && paper.value && !papers.value.some((p) => p.name.toLowerCase() === paper.value.toLowerCase())) {
      paper.value = '';
    }
  } catch (e) {
    papers.value = [];
    paperError.value = describeError(e);
  } finally {
    papersLoading.value = false;
  }
}

function applyDefaultPaper(): void {
  const want = (props.defaultPaper || '').trim();
  if (want) {
    const hit = papers.value.find((p) => p.name.trim().toLowerCase() === want.toLowerCase());
    paper.value = hit ? hit.name : '';
  } else {
    paper.value = '';
  }
}

async function initialize(): Promise<void> {
  actionError.value = '';
  if (!isDesktop) return;
  if (printers.value.length === 0) {
    await loadPrinters();
  }
  // Prefer the system default printer if it exists.
  const def = printers.value.find((p) => p.isDefault);
  if (def && !printer.value) printer.value = def.name;
  await loadPapers(false);
  applyDefaultPaper();
}

watch(
  () => props.open,
  (open) => {
    if (open) void initialize();
  },
  { immediate: true },
);

async function onPrinterChange(): Promise<void> {
  await loadPapers(true);
}

async function refreshPapers(): Promise<void> {
  await loadPapers(true);
  if (!paper.value && props.defaultPaper) applyDefaultPaper();
}

async function doPrint(): Promise<void> {
  if (!props.pdfBase64) return;
  actionError.value = '';
  printing.value = true;
  try {
    await transport.printPdf(props.pdfBase64, props.fileName, printer.value || undefined, paper.value || undefined);
    const target = printer.value || '系统默认打印机';
    const paperLabel = paper.value ? `，纸张「${paper.value}」` : '，纸张自动';
    message.success(`已发送到打印机「${target}」${paperLabel}`);
  } catch (e) {
    actionError.value = describeError(e);
    message.error(actionError.value);
  } finally {
    printing.value = false;
  }
}

async function savePdf(): Promise<void> {
  if (!props.pdfBase64) return;
  actionError.value = '';
  try {
    const path = await transport.savePdf(props.pdfBase64, props.fileName);
    if (path) message.success(`已保存：${path}`);
  } catch (e) {
    actionError.value = describeError(e);
    message.error(actionError.value);
  }
}

async function openPdf(): Promise<void> {
  if (!props.pdfBase64) return;
  actionError.value = '';
  try {
    await transport.openPdf(props.pdfBase64, props.fileName);
  } catch (e) {
    actionError.value = describeError(e);
    message.error(actionError.value);
  }
}
</script>

<template>
  <Modal v-model:open="visible" :title="props.title || '打印预览'" width="980px" :footer="null" :destroy-on-close="false">
    <div class="ppm">
      <div class="ppm-toolbar">
        <div class="ppm-selects">
          <div class="ppm-field">
            <span>打印机</span>
            <Select
              v-model:value="printer"
              style="width: 210px"
              :loading="printersLoading"
              :disabled="!isDesktop"
              :options="printerOptions"
              :placeholder="isDesktop ? '系统默认打印机' : '仅桌面客户端可用'"
              @change="onPrinterChange"
            />
          </div>
          <div class="ppm-field">
            <span>纸张</span>
            <Select
              v-model:value="paper"
              style="width: 240px"
              show-search
              option-filter-prop="label"
              :loading="papersLoading"
              :disabled="!isDesktop"
              :options="paperOptions"
              placeholder="自动（跟随 PDF 页面尺寸）"
            />
          </div>
          <Button v-if="isDesktop" size="small" :loading="papersLoading" @click="refreshPapers">刷新纸张</Button>
        </div>
        <div class="ppm-actions">
          <Button v-if="isDesktop" type="primary" :loading="printing" :disabled="!pdfBase64" @click="doPrint">打印</Button>
          <Button :disabled="!pdfBase64" @click="savePdf">另存为 PDF</Button>
          <Button :disabled="!pdfBase64" @click="openPdf">打开</Button>
        </div>
      </div>

      <Alert v-if="!isDesktop" type="info" show-icon style="margin-bottom: 8px" message="直接打印（选择打印机/纸张）仅在 DocForge 桌面客户端中可用；浏览器调试模式请使用「另存为 PDF」后手动打印。" />
      <Alert v-if="printerError" type="warning" show-icon style="margin-bottom: 8px" :message="`读取打印机列表失败：${printerError}`" />
      <Alert v-if="paperError" type="warning" show-icon style="margin-bottom: 8px" :message="`读取纸张列表失败：${paperError}`" />
      <Alert v-if="actionError" type="error" show-icon style="margin-bottom: 8px" :message="actionError" />
      <div v-if="props.info || props.fileName" class="df-hint ppm-info">{{ props.info || props.fileName }}</div>

      <Spin :spinning="printing">
        <PdfPreview :bytes="pdfBytes" :min-height="520" empty-text="暂无 PDF，请先刷新预览" />
      </Spin>
    </div>
  </Modal>
</template>

<style scoped>
.ppm {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.ppm-toolbar {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.ppm-selects {
  display: flex;
  align-items: flex-end;
  gap: 10px;
  flex-wrap: wrap;
}
.ppm-field {
  display: flex;
  flex-direction: column;
  gap: 3px;
  font-size: 12px;
  color: #667085;
}
.ppm-actions {
  display: flex;
  gap: 8px;
}
.ppm-info {
  margin-bottom: 2px;
}
</style>
