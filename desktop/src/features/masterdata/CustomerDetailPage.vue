<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Button, Select, Tabs, Tag, Spin, message } from 'ant-design-vue';
import { customersApi, docTypesApi, templatesApi } from '@/api';
import type { CustomerDTO, DocTypeDTO, TemplateBindingDTO, TemplateDTO } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';
import ClauseBindingEditor from '@/components/ClauseBindingEditor.vue';

const route = useRoute();
const router = useRouter();
const session = useSessionStore();

const customerId = computed(() => String(route.params.id));
const loading = ref(false);
const customer = ref<CustomerDTO | null>(null);
const docTypes = ref<DocTypeDTO[]>([]);
const activeTab = ref('info');

// 默认条款
const clauseTypeId = ref('');
// 专属模板
const templateTypeId = ref('');
const activeTemplates = ref<TemplateDTO[]>([]);
const bindings = ref<TemplateBindingDTO[]>([]);
const selectedTemplateId = ref('');
const savingTemplate = ref(false);

const currentTemplateBinding = computed(() => bindings.value.find((b) => b.doc_type_id === templateTypeId.value && b.customer_id === customerId.value));

async function load(): Promise<void> {
  loading.value = true;
  try {
    const [c, types] = await Promise.all([customersApi.get(customerId.value), docTypesApi.list()]);
    customer.value = c;
    docTypes.value = types;
    if (!clauseTypeId.value && types.length > 0) clauseTypeId.value = types[0].id;
    if (!templateTypeId.value && types.length > 0) templateTypeId.value = types[0].id;
    await loadTemplates();
  } catch (e) {
    message.error(describeError(e));
  } finally {
    loading.value = false;
  }
}

async function loadTemplates(): Promise<void> {
  if (!templateTypeId.value) return;
  try {
    const [tpls, bnds] = await Promise.all([templatesApi.list(templateTypeId.value, 'ACTIVE'), templatesApi.bindings(templateTypeId.value)]);
    activeTemplates.value = tpls;
    bindings.value = bnds;
    selectedTemplateId.value = currentTemplateBinding.value?.template_id ?? '';
  } catch (e) {
    message.error(describeError(e));
  }
}

watch(templateTypeId, () => {
  void loadTemplates();
});

onMounted(load);

async function saveTemplateBinding(): Promise<void> {
  if (!selectedTemplateId.value) {
    message.warning('请选择模板');
    return;
  }
  savingTemplate.value = true;
  try {
    bindings.value = await templatesApi.setBinding(templateTypeId.value, customerId.value, selectedTemplateId.value);
    message.success('专属模板已保存');
  } catch (e) {
    message.error(describeError(e));
  } finally {
    savingTemplate.value = false;
  }
}

async function clearTemplateBinding(): Promise<void> {
  // Rebind a customer-specific slot to the doc type default template is not possible via delete API;
  // inform the user instead.
  message.info('如需取消专属模板，请在「模板管理 → 绑定」中把该客户绑定改为其他模板；未绑定专属模板的客户会自动使用类型默认模板。');
}
</script>

<template>
  <div class="page">
    <div class="page-heading">
      <div>
        <h2>
          {{ customer?.name || '客户详情' }}
          <Tag v-if="customer" :color="customer.enabled ? 'green' : 'default'" style="margin-left: 8px">{{ customer.enabled ? '启用' : '停用' }}</Tag>
        </h2>
        <div class="subtitle">编码 {{ customer?.code }} · 单据统计 {{ customer?.doc_count ?? 0 }} 张</div>
      </div>
      <div class="df-toolbar">
        <Button @click="router.push({ path: '/documents', query: { customer_id: customerId } })">查看单据</Button>
        <Button @click="router.push('/customers')">返回列表</Button>
      </div>
    </div>

    <Spin :spinning="loading">
      <div class="df-card">
        <Tabs v-model:active-key="activeTab">
          <Tabs.TabPane key="info" tab="基本信息">
            <div v-if="customer" class="df-form-grid">
              <div class="info-item"><span>客户编码</span>{{ customer.code }}</div>
              <div class="info-item"><span>客户名称</span>{{ customer.name }}</div>
              <div class="info-item"><span>简称</span>{{ customer.short_name || '-' }}</div>
              <div class="info-item"><span>联系人</span>{{ customer.contact || '-' }}</div>
              <div class="info-item"><span>电话</span>{{ customer.phone || '-' }}</div>
              <div class="info-item"><span>邮箱</span>{{ customer.email || '-' }}</div>
              <div class="info-item" style="grid-column: span 2"><span>地址</span>{{ customer.address || '-' }}</div>
              <div class="info-item"><span>税号</span>{{ customer.tax_no || '-' }}</div>
              <div class="info-item"><span>开户行</span>{{ customer.bank_name || '-' }}</div>
              <div class="info-item"><span>银行账号</span>{{ customer.bank_account || '-' }}</div>
              <div class="info-item" style="grid-column: span 3"><span>内部备注</span>{{ customer.remark || '-' }}</div>
            </div>
          </Tabs.TabPane>

          <Tabs.TabPane key="clauses" tab="默认条款">
            <div class="panel-toolbar">
              <span class="df-muted">按单据类型为该客户配置专属条款；专属组存在时整体覆盖类型默认条款组。</span>
              <Select v-model:value="clauseTypeId" style="width: 220px" :options="docTypes.map((t) => ({ value: t.id, label: t.name }))" />
            </div>
            <ClauseBindingEditor v-if="clauseTypeId" :doc-type-id="clauseTypeId" :customer-id="customerId" :can-edit="session.can('clause.write')" title="客户专属条款" />
          </Tabs.TabPane>

          <Tabs.TabPane key="templates" tab="专属模板">
            <div class="panel-toolbar">
              <span class="df-muted">为该客户在指定单据类型下指定专用打印模板（优先级高于类型默认模板）。</span>
              <Select v-model:value="templateTypeId" style="width: 220px" :options="docTypes.map((t) => ({ value: t.id, label: t.name }))" />
            </div>
            <div class="tpl-binding">
              <div class="df-field" style="max-width: 420px">
                <label>专属打印模板</label>
                <Select
                  v-model:value="selectedTemplateId"
                  style="width: 100%"
                  placeholder="选择已发布的模板"
                  allow-clear
                  :options="activeTemplates.map((t) => ({ value: t.id, label: `${t.name}（v${t.current_version}${t.is_default ? ' · 类型默认' : ''}）` }))"
                />
              </div>
              <div class="df-toolbar">
                <Button v-if="session.can('template.write')" type="primary" :loading="savingTemplate" @click="saveTemplateBinding">保存专属模板</Button>
                <Button v-if="currentTemplateBinding" @click="clearTemplateBinding">当前专属：{{ currentTemplateBinding.template_name }}</Button>
              </div>
              <div v-if="activeTemplates.length === 0" class="df-hint">该单据类型暂无已发布的模板，请先到「模板管理」发布模板。</div>
            </div>
          </Tabs.TabPane>
        </Tabs>
      </div>
    </Spin>
  </div>
</template>

<style scoped>
.info-item {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 13.5px;
}
.info-item span {
  font-size: 12px;
  color: #98a2b3;
}
.panel-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
  flex-wrap: wrap;
}
.tpl-binding {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
</style>
