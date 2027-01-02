<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Alert, Button, Input, Modal, Spin, Tag, message } from 'ant-design-vue';
import { docTypesApi, documentsApi, templatesApi } from '@/api';
import type { DocTypeDTO, DocumentDTO, TemplateDTO } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';
import { formatDateTime, formatMoney, formatQty, statusColor, statusLabel } from '@/utils/format';
import PrintPreviewModal from '@/components/PrintPreviewModal.vue';

const route = useRoute();
const router = useRouter();
const session = useSessionStore();

const docId = String(route.params.id);
const loading = ref(true);
const loadError = ref('');
const doc = ref<DocumentDTO | null>(null);
const docType = ref<DocTypeDTO | null>(null);
const templates = ref<TemplateDTO[]>([]);

const pdfBase64 = ref('');
const pdfFileName = ref('document.pdf');
const pdfLoading = ref(false);
const previewOpen = ref(false);
const previewInfo = ref('');

const voidOpen = ref(false);
const voidReason = ref('');
const voiding = ref(false);
const archiving = ref(false);

const lines = computed(() => doc.value?.lines || []);
const clauses = computed(() => doc.value?.clauses || []);
const customFields = computed(() => {
  const defs = docType.value?.custom_fields || [];
  const vals = doc.value?.custom_fields || {};
  return defs.map((d) => ({ label: d.label, value: vals[d.key] || '' }));
});
const previewDefaultPaper = computed(() => {
  if (!doc.value) return '';
  const tpl = templates.value.find((t) => t.id === doc.value?.template_id);
  return tpl?.model?.page?.paper_name || '';
});

async function load(): Promise<void> {
  loading.value = true;
  loadError.value = '';
  try {
    const d = await documentsApi.get(docId);
    doc.value = d;
    const [dt, tpls] = await Promise.all([
      docTypesApi.get(d.doc_type_id),
      templatesApi.list(d.doc_type_id).catch(() => [] as TemplateDTO[]),
    ]);
    docType.value = dt;
    templates.value = tpls;
  } catch (e) {
    loadError.value = describeError(e);
  } finally {
    loading.value = false;
  }
}

onMounted(() => {
  void load();
});

async function fetchPdf(): Promise<boolean> {
  if (!doc.value) return false;
  pdfLoading.value = true;
  try {
    if (doc.value.status === 'DRAFT') {
      const res = await documentsApi.render(docId, doc.value.template_id || undefined, 1);
      pdfBase64.value = res.pdf_base64;
      pdfFileName.value = res.file_name;
      previewInfo.value = `${doc.value.doc_no} · ${res.page_count} 页 · 模板 v${res.template_version}`;
    } else {
      const res = await documentsApi.pdf(docId);
      pdfBase64.value = res.base64;
      pdfFileName.value = `${doc.value.doc_no}.pdf`;
      previewInfo.value = `${doc.value.doc_no} · 归档 PDF`;
    }
    return true;
  } catch (e) {
    message.error(describeError(e));
    return false;
  } finally {
    pdfLoading.value = false;
  }
}

async function openPreview(): Promise<void> {
  if (!pdfBase64.value) {
    const ok = await fetchPdf();
    if (!ok) return;
  }
  previewOpen.value = true;
}

async function duplicate(): Promise<void> {
  try {
    const created = await documentsApi.duplicate(docId);
    message.success(`已复制为新草稿：${created.doc_no}`);
    await router.push(`/documents/${created.id}/edit`);
  } catch (e) {
    message.error(describeError(e));
  }
}

async function submitVoid(): Promise<void> {
  if (!voidReason.value.trim()) {
    message.warning('请填写作废原因');
    return;
  }
  voiding.value = true;
  try {
    await documentsApi.void(docId, voidReason.value.trim());
    message.success('单据已作废');
    voidOpen.value = false;
    await load();
  } catch (e) {
    message.error(describeError(e));
  } finally {
    voiding.value = false;
  }
}

async function archive(): Promise<void> {
  archiving.value = true;
  try {
    await documentsApi.archive(docId);
    message.success('已重新归档 PDF');
    pdfBase64.value = '';
    await fetchPdf();
  } catch (e) {
    message.error(describeError(e));
  } finally {
    archiving.value = false;
  }
}

function dash(v: string | undefined): string {
  return v && v.trim() ? v : '-';
}

function employeeDisplay(d: DocumentDTO): string {
  if (!d.employee_name) return '-';
  const role = d.employee_role ? `（${d.employee_role}）` : '';
  const phone = d.employee_phone ? ` · ${d.employee_phone}` : '';
  return `${d.employee_name}${role}${phone}`;
}

function contactRoleDisplay(d: DocumentDTO): string {
  return d.customer_contact_role || '-';
}
</script>

<template>
  <div class="page">
    <Spin :spinning="loading">
      <div v-if="loadError" class="df-card"><Alert type="error" show-icon :message="loadError" /></div>
      <template v-else-if="doc">
        <div class="page-heading">
          <div>
            <h2 style="display: flex; align-items: center; gap: 10px">
              {{ doc.title }}
              <Tag :color="statusColor(doc.status)">{{ statusLabel(doc.status) }}</Tag>
            </h2>
            <div class="subtitle">{{ doc.doc_type_name }} · {{ doc.doc_no }} · 金额 ￥{{ formatMoney(doc.total_amount) }}</div>
          </div>
          <div class="df-toolbar">
            <Button @click="router.push('/documents')">返回列表</Button>
            <Button type="primary" ghost :loading="pdfLoading || archiving" @click="openPreview">打印预览</Button>
            <Button v-if="doc.status === 'DRAFT' && session.can('document.edit')" type="primary" @click="router.push(`/documents/${doc.id}/edit`)">编辑草稿</Button>
            <Button v-if="session.can('document.create')" @click="duplicate">复制为新草稿</Button>
            <Button v-if="doc.status === 'CONFIRMED' && session.can('document.print')" :loading="archiving" @click="archive">重新归档</Button>
            <Button v-if="doc.status === 'CONFIRMED' && session.can('document.void')" danger @click="voidOpen = true">作废</Button>
          </div>
        </div>

        <Alert v-if="doc.status === 'VOID'" type="warning" show-icon :message="`单据已作废：${doc.void_reason || '无原因'}（${formatDateTime(doc.voided_at)}）`" style="margin-bottom: 12px" />

        <div class="detail-main">
          <div class="df-card">
            <h3 class="df-card-title">单据信息</h3>
            <div class="df-form-grid four">
              <div class="info-item"><span>单据类型</span>{{ doc.doc_type_name }}</div>
              <div class="info-item"><span>单据编号</span>{{ doc.doc_no }}</div>
              <div class="info-item"><span>单据日期</span>{{ doc.doc_date }}</div>
              <div class="info-item"><span>状态</span>{{ statusLabel(doc.status) }}</div>
              <div class="info-item"><span>客户</span>{{ doc.customer_name }}</div>
              <div class="info-item"><span>联系人</span>{{ dash(doc.customer_contact) }}</div>
              <div class="info-item"><span>联系人角色</span>{{ contactRoleDisplay(doc) }}</div>
              <div class="info-item"><span>联系电话</span>{{ dash(doc.customer_phone) }}</div>
              <div class="info-item"><span>经手员工</span>{{ employeeDisplay(doc) }}</div>
              <div class="info-item"><span>客户地址</span>{{ dash(doc.customer_address) }}</div>
              <div class="info-item"><span>邮箱</span>{{ dash(doc.customer_email) }}</div>
              <div class="info-item"><span>税号</span>{{ dash(doc.customer_tax_no) }}</div>
              <div class="info-item"><span>开户行</span>{{ dash(doc.customer_bank_name) }}</div>
              <div class="info-item"><span>银行账号</span>{{ dash(doc.customer_bank_account) }}</div>
              <template v-for="f in customFields" :key="f.label">
                <div class="info-item"><span>{{ f.label }}</span>{{ dash(f.value) }}</div>
              </template>
              <div class="info-item" style="grid-column: span 2"><span>单据备注</span>{{ dash(doc.remark) }}</div>
              <div class="info-item"><span>制单人</span>{{ dash(doc.created_by_name) }}</div>
              <div class="info-item">
                <span>确认信息</span>{{ doc.confirmed_at ? `${doc.confirmed_by_name || ''} ${formatDateTime(doc.confirmed_at)}` : '-' }}
              </div>
            </div>
          </div>

          <div class="df-card">
            <h3 class="df-card-title">商品明细</h3>
            <div v-if="lines.length === 0" class="df-empty" style="padding: 18px 0">无明细</div>
            <div v-else class="table-wrap">
              <table class="detail-table">
                <thead>
                  <tr>
                    <th style="width: 48px">序号</th>
                    <th>商品编码</th>
                    <th>商品名称</th>
                    <th>规格</th>
                    <th>单位</th>
                    <th class="right">数量</th>
                    <th class="right">单价</th>
                    <th class="right">金额</th>
                    <th>备注</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="l in lines" :key="l.line_no">
                    <td class="center">{{ l.line_no }}</td>
                    <td>{{ l.product_code }}</td>
                    <td>{{ l.product_name }}</td>
                    <td>{{ l.spec }}</td>
                    <td class="center">{{ l.unit_name }}</td>
                    <td class="right">{{ formatQty(l.quantity) }}</td>
                    <td class="right">{{ formatMoney(l.unit_price) }}</td>
                    <td class="right df-money">{{ formatMoney(l.amount) }}</td>
                    <td>{{ l.remark }}</td>
                  </tr>
                </tbody>
                <tfoot>
                  <tr>
                    <td colspan="5">合计数量：{{ formatQty(doc.total_qty) }}</td>
                    <td colspan="3" class="right df-money">合计金额：￥{{ formatMoney(doc.total_amount) }}</td>
                    <td>{{ doc.total_amount_cn }}</td>
                  </tr>
                </tfoot>
              </table>
            </div>
          </div>

          <div class="df-card">
            <h3 class="df-card-title">条款</h3>
            <div v-if="clauses.length === 0" class="df-empty" style="padding: 18px 0">无条款</div>
            <div v-for="(c, i) in clauses" :key="i" class="detail-clause">
              <span class="clause-no">{{ i + 1 }}</span>
              <div>
                <div v-if="c.title" class="clause-title">{{ c.title }}</div>
                <div class="clause-content">{{ c.content }}</div>
              </div>
            </div>
          </div>
        </div>
      </template>
    </Spin>

    <PrintPreviewModal
      v-model:open="previewOpen"
      :pdf-base64="pdfBase64"
      :file-name="pdfFileName"
      :title="`打印预览 · ${doc?.doc_no || ''}`"
      :default-paper="previewDefaultPaper"
      :info="previewInfo"
    />

    <Modal v-model:open="voidOpen" title="作废单据" :confirm-loading="voiding" ok-text="确认作废" ok-type="danger" cancel-text="取消" @ok="submitVoid">
      <Alert type="warning" show-icon message="作废后单据不可恢复、不可重新确认，单号保留并带作废水印打印。" style="margin-bottom: 12px" />
      <div class="df-field">
        <label class="required">作废原因</label>
        <Input.TextArea v-model:value="voidReason" :auto-size="{ minRows: 3, maxRows: 5 }" placeholder="请填写作废原因" />
      </div>
    </Modal>
  </div>
</template>

<style scoped>
.detail-main {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}
.info-item {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 13.5px;
  word-break: break-word;
}
.info-item span {
  font-size: 12px;
  color: #98a2b3;
}
.table-wrap {
  overflow-x: auto;
  border: 1px solid var(--df-border-soft);
  border-radius: 8px;
}
.detail-table {
  width: 100%;
  border-collapse: collapse;
  min-width: 760px;
}
.detail-table th {
  background: #f7f9fc;
  color: #4b5563;
  font-weight: 600;
  font-size: 12.5px;
  padding: 8px 10px;
  text-align: left;
  border-bottom: 1px solid var(--df-border-soft);
  white-space: nowrap;
}
.detail-table td {
  padding: 8px 10px;
  border-bottom: 1px solid #f2f4f7;
  font-size: 13px;
}
.detail-table .right {
  text-align: right;
}
.detail-table .center {
  text-align: center;
}
.detail-table tfoot td {
  background: #f9fbfe;
  font-weight: 700;
  border-bottom: none;
}
.detail-clause {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  margin-bottom: 10px;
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
.clause-title {
  font-weight: 700;
  margin-bottom: 2px;
}
.clause-content {
  white-space: pre-wrap;
  color: #4b5563;
  font-size: 13px;
  line-height: 1.7;
}
</style>
