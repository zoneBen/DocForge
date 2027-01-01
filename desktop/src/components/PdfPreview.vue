<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue';
import * as pdfjsLib from 'pdfjs-dist';
import workerUrl from 'pdfjs-dist/build/pdf.worker.min.mjs?url';
import type { PDFDocumentLoadingTask, PDFDocumentProxy, RenderTask } from 'pdfjs-dist';

pdfjsLib.GlobalWorkerOptions.workerSrc = workerUrl;

const props = defineProps<{ bytes: Uint8Array | null; emptyText?: string; minHeight?: number }>();

const host = ref<HTMLDivElement | null>(null);
const pageNum = ref(1);
const totalPages = ref(0);
const rendering = ref(false);
const error = ref('');

let doc: PDFDocumentProxy | null = null;
let loadingTask: PDFDocumentLoadingTask | null = null;
let renderTask: RenderTask | null = null;
let generation = 0;

async function cleanup(): Promise<void> {
  if (renderTask) {
    try {
      renderTask.cancel();
    } catch {
      // ignore
    }
    renderTask = null;
  }
  if (doc) {
    try {
      await doc.destroy();
    } catch {
      // ignore
    }
    doc = null;
  }
  if (loadingTask) {
    try {
      await loadingTask.destroy();
    } catch {
      // ignore
    }
    loadingTask = null;
  }
}

async function renderPage(): Promise<void> {
  if (!doc || !host.value) return;
  const myGen = generation;
  rendering.value = true;
  try {
    const page = await doc.getPage(pageNum.value);
    if (myGen !== generation) return;
    const base = page.getViewport({ scale: 1 });
    const hostWidth = Math.max(host.value.clientWidth - 2, 280);
    const scale = Math.min(Math.max(hostWidth / base.width, 0.4), 2.2);
    const viewport = page.getViewport({ scale });
    const ratio = Math.min(window.devicePixelRatio || 1, 2);
    const canvas = document.createElement('canvas');
    canvas.className = 'pdf-page';
    canvas.width = Math.floor(viewport.width * ratio);
    canvas.height = Math.floor(viewport.height * ratio);
    canvas.style.width = `${Math.floor(viewport.width)}px`;
    canvas.style.height = `${Math.floor(viewport.height)}px`;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;
    host.value.innerHTML = '';
    host.value.appendChild(canvas);
    renderTask = page.render({
      canvasContext: ctx,
      viewport,
      transform: ratio === 1 ? undefined : [ratio, 0, 0, ratio, 0, 0],
    });
    await renderTask.promise;
    renderTask = null;
    page.cleanup();
  } catch (e) {
    if ((e as { name?: string })?.name !== 'RenderingCancelledException') {
      error.value = 'PDF 渲染失败';
    }
  } finally {
    if (myGen === generation) rendering.value = false;
  }
}

async function load(bytes: Uint8Array | null): Promise<void> {
  generation += 1;
  await cleanup();
  error.value = '';
  totalPages.value = 0;
  pageNum.value = 1;
  if (!bytes || bytes.length === 0) return;
  rendering.value = true;
  try {
    loadingTask = pdfjsLib.getDocument({ data: bytes.slice() });
    doc = await loadingTask.promise;
    totalPages.value = doc.numPages;
    await renderPage();
  } catch {
    error.value = '无法解析 PDF 预览';
    rendering.value = false;
  }
}

watch(
  () => props.bytes,
  (v) => {
    void load(v);
  },
  { immediate: true },
);

function prevPage(): void {
  if (pageNum.value > 1) {
    pageNum.value -= 1;
    void renderPage();
  }
}

function nextPage(): void {
  if (pageNum.value < totalPages.value) {
    pageNum.value += 1;
    void renderPage();
  }
}

onBeforeUnmount(() => {
  generation += 1;
  void cleanup();
});

defineExpose({ prevPage, nextPage, pageNum, totalPages, reload: () => void renderPage() });
</script>

<template>
  <div class="pdf-preview">
    <div v-if="!props.bytes" class="pdf-empty" :style="{ minHeight: `${props.minHeight ?? 200}px` }">
      {{ props.emptyText || '暂无预览' }}
    </div>
    <template v-else>
      <div ref="host" class="pdf-host" :style="{ minHeight: `${props.minHeight ?? 200}px` }" />
      <div v-if="error" class="pdf-error">{{ error }}</div>
      <div class="pdf-pager">
        <button type="button" :disabled="pageNum <= 1" @click="prevPage">‹</button>
        <span>{{ pageNum }} / {{ totalPages || '…' }}</span>
        <button type="button" :disabled="pageNum >= totalPages" @click="nextPage">›</button>
        <span v-if="rendering" class="pdf-loading">渲染中…</span>
      </div>
    </template>
  </div>
</template>

<style scoped>
.pdf-preview {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.pdf-host {
  display: flex;
  justify-content: center;
  background: #eef1f5;
  border-radius: 8px;
  padding: 10px;
  overflow: auto;
  max-height: 72vh;
}
.pdf-host :deep(canvas.pdf-page) {
  box-shadow: 0 4px 16px rgba(15, 23, 42, 0.18);
  background: #ffffff;
  border-radius: 2px;
}
.pdf-empty {
  display: flex;
  align-items: center;
  justify-content: center;
  color: #98a2b3;
  font-size: 13px;
  background: #f6f8fb;
  border: 1px dashed #d8dee8;
  border-radius: 8px;
}
.pdf-error {
  color: #e5484d;
  font-size: 12px;
}
.pdf-pager {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  font-size: 13px;
  color: #4b5563;
}
.pdf-pager button {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  border: 1px solid #dfe4ec;
  background: #ffffff;
  cursor: pointer;
  font-size: 16px;
  line-height: 1;
}
.pdf-pager button:disabled {
  opacity: 0.4;
  cursor: default;
}
.pdf-loading {
  color: #98a2b3;
  font-size: 12px;
}
</style>
