<script setup lang="ts">
import { onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { Alert, Select, message } from 'ant-design-vue';
import { clausesApi, customersApi, docTypesApi } from '@/api';
import type { ClauseDTO, CustomerDTO, DocTypeDTO } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';
import ClauseBindingEditor from '@/components/ClauseBindingEditor.vue';

const route = useRoute();
const session = useSessionStore();

const docTypes = ref<DocTypeDTO[]>([]);
const customers = ref<CustomerDTO[]>([]);
const docTypeId = ref('');
const customerId = ref<string>('');
const library = ref<ClauseDTO[]>([]);

async function loadRefs(): Promise<void> {
  try {
    const [types, custs, lib] = await Promise.all([docTypesApi.list(), customersApi.list({ page: 1, page_size: 200 }), clausesApi.list({ page_size: 200 })]);
    docTypes.value = types;
    customers.value = custs.items;
    library.value = lib.items.filter((c) => c.enabled);
    const qt = route.query.doc_type_id;
    if (typeof qt === 'string' && types.some((t) => t.id === qt)) {
      docTypeId.value = qt;
    } else if (types.length > 0) {
      docTypeId.value = types[0].id;
    }
    const qc = route.query.customer_id;
    if (typeof qc === 'string') customerId.value = qc;
  } catch (e) {
    message.error(describeError(e));
  }
}

onMounted(loadRefs);

watch(docTypeId, () => {
  // Editor reloads itself through props watch.
});
</script>

<template>
  <div class="page">
    <div class="page-heading">
      <div>
        <h2>条款绑定</h2>
        <div class="subtitle">为单据类型配置默认条款组，或为特定客户配置专属条款组（专属组整体覆盖默认组）。</div>
      </div>
    </div>

    <div class="df-card">
      <div class="df-toolbar" style="margin-bottom: 14px">
        <span class="df-muted">单据类型</span>
        <Select v-model:value="docTypeId" style="width: 200px" :options="docTypes.map((t) => ({ value: t.id, label: t.name }))" />
        <span class="df-muted" style="margin-left: 12px">客户（留空 = 类型默认条款组）</span>
        <Select
          v-model:value="customerId"
          style="width: 280px"
          placeholder="未选择客户（默认条款组）"
          allow-clear
          show-search
          option-filter-prop="label"
          :options="customers.map((c) => ({ value: c.id, label: `${c.code} ${c.name}` }))"
        />
      </div>

      <Alert
        v-if="docTypeId"
        type="info"
        show-icon
        style="margin-bottom: 14px"
        :message="customerId ? '正在编辑该客户的专属条款组；专属组为空时开单将回退使用类型默认条款组。' : '正在编辑该单据类型的默认条款组；适用于未配置专属条款组的客户。'"
      />

      <ClauseBindingEditor
        v-if="docTypeId"
        :key="`${docTypeId}-${customerId}`"
        :doc-type-id="docTypeId"
        :customer-id="customerId || undefined"
        :can-edit="session.can('clause.write')"
        :title="customerId ? '客户专属条款组' : '类型默认条款组'"
      />

      <div class="library-hint">
        <span class="df-hint">可用条款（启用中）：</span>
        <span v-for="c in library.slice(0, 12)" :key="c.id" class="df-tag-soft gray" style="margin: 2px">{{ c.title || c.code }}</span>
        <span v-if="library.length === 0" class="df-hint">条款库为空，请先到「条款库」新建条款。</span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.library-hint {
  margin-top: 16px;
  padding-top: 12px;
  border-top: 1px dashed var(--df-border);
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
}
</style>
