<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Alert, Button, Select, Input, message, Spin } from 'ant-design-vue';
import { customersApi, docTypesApi, documentsApi, templatesApi } from '@/api';
import type { ClauseDTO, CustomerDTO, CustomerDefaults, DocTypeDTO, TemplateDTO } from '@/api/types';
import { describeError } from '@/utils/errors';
import { todayString } from '@/utils/format';

const route = useRoute();
const router = useRouter();

const loading = ref(false);
const creating = ref(false);
const error = ref('');
const docTypes = ref<DocTypeDTO[]>([]);
const customers = ref<CustomerDTO[]>([]);
const templates = ref<TemplateDTO[]>([]);
const defaults = ref<CustomerDefaults | null>(null);
const libraryClauses = ref<ClauseDTO[]>([]);

const form = reactive({
  doc_type_id: typeof route.query.type === 'string' ? route.query.type : '',
  customer_id: typeof route.query.customer_id === 'string' ? route.query.customer_id : '',
  doc_date: todayString(),
});

async function loadRefs(): Promise<void> {
  loading.value = true;
  try {
    const [types, custs, lib] = await Promise.all([
      docTypesApi.list(true),
      customersApi.list({ page: 1, page_size: 200, enabled: 'true' }),
      (await import('@/api')).clausesApi.list({ page_size: 200, enabled: 'true' }),
    ]);
    docTypes.value = types;
    customers.value = custs.items;
    libraryClauses.value = lib.items;
    if (form.doc_type_id) {
      templates.value = await templatesApi.list(form.doc_type_id, 'ACTIVE');
    }
    if (form.doc_type_id && form.customer_id) {
      await loadDefaults();
    }
  } catch (e) {
    error.value = describeError(e);
  } finally {
    loading.value = false;
  }
}

async function loadDefaults(): Promise<void> {
  if (!form.doc_type_id || !form.customer_id) {
    defaults.value = null;
    return;
  }
  try {
    defaults.value = await docTypesApi.customerDefaults(form.doc_type_id, form.customer_id);
  } catch (e) {
    defaults.value = null;
    message.warning(describeError(e));
  }
}

watch(
  () => form.doc_type_id,
  async (id) => {
    defaults.value = null;
    templates.value = [];
    if (id) {
      try {
        templates.value = await templatesApi.list(id, 'ACTIVE');
      } catch {
        templates.value = [];
      }
    }
    await loadDefaults();
  },
);

watch(
  () => form.customer_id,
  () => {
    void loadDefaults();
  },
);

onMounted(loadRefs);

const resolvedTemplateName = computed(() => {
  if (!defaults.value?.template_id) return '';
  return templates.value.find((t) => t.id === defaults.value?.template_id)?.name || `模板 #${defaults.value.template_id}`;
});

function clauseTitle(clause: { clause_id?: string; title?: string; content?: string }): string {
  if (clause.title) return clause.title;
  const hit = clause.clause_id ? libraryClauses.value.find((c) => c.id === clause.clause_id) : undefined;
  return hit?.title || hit?.category || hit?.code || '条款';
}

async function createDraft(): Promise<void> {
  error.value = '';
  if (!form.doc_type_id) {
    error.value = '请选择单据类型';
    return;
  }
  if (!form.customer_id) {
    error.value = '请选择客户';
    return;
  }
  creating.value = true;
  try {
    const doc = await documentsApi.create({
      doc_type_id: form.doc_type_id,
      customer_id: form.customer_id,
      doc_date: form.doc_date || undefined,
    });
    message.success(`草稿已创建：${doc.doc_no}`);
    await router.replace(`/documents/${doc.id}/edit`);
  } catch (e) {
    error.value = describeError(e);
  } finally {
    creating.value = false;
  }
}
</script>

<template>
  <div class="page">
    <div class="page-heading">
      <div>
        <h2>新建单据</h2>
        <div class="subtitle">选择单据类型与客户，系统将自动分配单号并套用默认模板与条款。</div>
      </div>
      <Button @click="router.push('/documents')">返回列表</Button>
    </div>

    <Spin :spinning="loading">
      <div class="create-grid">
        <div class="df-card">
          <h3 class="df-card-title">第一步：选择单据类型</h3>
          <div class="type-grid">
            <button
              v-for="t in docTypes"
              :key="t.id"
              type="button"
              class="type-card"
              :class="{ active: form.doc_type_id === t.id }"
              @click="form.doc_type_id = t.id"
            >
              <div class="type-name">{{ t.name }}</div>
              <div class="type-code">{{ t.code }}</div>
              <div class="type-rule">单号示例：{{ t.number_rule.prefix || '' }}<span v-if="t.number_rule.date_format">{{ t.number_rule.date_format }}</span>-{{ '0'.repeat(t.number_rule.width).slice(0, -1) }}1</div>
            </button>
          </div>
          <div v-if="docTypes.length === 0 && !loading" class="df-empty">暂无启用的单据类型，请联系管理员在「单据类型」中启用。</div>
        </div>

        <div class="df-card">
          <h3 class="df-card-title">第二步：选择客户与日期</h3>
          <div v-if="error" class="form-error">{{ error }}</div>
          <div class="df-form-grid two">
            <div class="df-field">
              <label class="required">单据类型</label>
              <Select v-model:value="form.doc_type_id" placeholder="选择单据类型" :options="docTypes.map((t) => ({ value: t.id, label: t.name }))" />
            </div>
            <div class="df-field">
              <label class="required">客户</label>
              <Select
                v-model:value="form.customer_id"
                placeholder="搜索并选择客户"
                show-search
                option-filter-prop="label"
                :options="customers.map((c) => ({ value: c.id, label: `${c.code} ${c.name}` }))"
              />
            </div>
            <div class="df-field">
              <label>单据日期</label>
              <Input v-model:value="form.doc_date" type="date" />
            </div>
          </div>

          <Alert v-if="!form.doc_type_id || !form.customer_id" type="info" show-icon style="margin-top: 14px" message="请先选择单据类型和客户，以预览将套用的默认模板与默认条款。" />
          <div v-else-if="defaults" class="defaults-box">
            <div class="default-line">
              <span class="df-muted">默认打印模板</span>
              <span class="df-tag-soft">{{ resolvedTemplateName || '暂无可用的已发布模板' }}</span>
            </div>
            <div class="default-line">
              <span class="df-muted">默认条款（{{ defaults.clauses.length }} 条）</span>
            </div>
            <div v-if="defaults.clauses.length === 0" class="df-hint">该客户在所选单据类型下暂无默认条款，创建后可在单据内手动添加。</div>
            <div v-for="(c, i) in defaults.clauses" :key="i" class="default-clause">
              <span class="clause-no">{{ i + 1 }}</span>
              <span class="clause-name">{{ clauseTitle(c) }}</span>
              <span class="clause-text">{{ c.content }}</span>
            </div>
          </div>

          <div class="create-actions">
            <Button type="primary" size="large" :loading="creating" @click="createDraft">创建草稿并开始编辑</Button>
            <span class="df-hint">创建后自动进入编辑页，可继续填写明细与条款。</span>
          </div>
        </div>
      </div>
    </Spin>
  </div>
</template>

<style scoped>
.create-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.1fr);
  gap: 14px;
  align-items: start;
}
.type-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: 10px;
}
.type-card {
  border: 1px solid #e2e8f0;
  background: #fbfcfe;
  border-radius: 10px;
  padding: 14px;
  text-align: left;
  cursor: pointer;
  transition: all 0.15s;
}
.type-card:hover {
  border-color: #9cc4ff;
  background: #f4f9ff;
}
.type-card.active {
  border-color: var(--df-primary);
  background: #edf5ff;
  box-shadow: 0 0 0 3px rgba(22, 119, 255, 0.12);
}
.type-name {
  font-size: 15px;
  font-weight: 700;
  color: #1c2430;
}
.type-code {
  font-size: 11.5px;
  color: #98a2b3;
  margin-top: 2px;
}
.type-rule {
  font-size: 12px;
  color: #667085;
  margin-top: 8px;
}
.form-error {
  background: #fdecec;
  color: #c03535;
  padding: 8px 12px;
  border-radius: 8px;
  margin-bottom: 12px;
  font-size: 13px;
}
.defaults-box {
  margin-top: 14px;
  border: 1px solid #e6eefb;
  background: #f7faff;
  border-radius: 10px;
  padding: 12px 14px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.default-line {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}
.default-clause {
  display: flex;
  gap: 8px;
  align-items: baseline;
  font-size: 12.5px;
  color: #4b5b70;
}
.clause-no {
  width: 18px;
  height: 18px;
  border-radius: 5px;
  background: #e3efff;
  color: #1660d6;
  font-size: 11px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
}
.clause-name {
  font-weight: 600;
  flex: 0 0 auto;
}
.clause-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.create-actions {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-top: 18px;
}
@media (max-width: 1100px) {
  .create-grid {
    grid-template-columns: 1fr;
  }
}
</style>
