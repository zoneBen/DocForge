<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { Button, Select, Modal, message, Empty, Spin } from 'ant-design-vue';
import { clausesApi } from '@/api';
import type { ClauseBindingItem, ClauseDTO } from '@/api/types';
import { describeError } from '@/utils/errors';
import NavIcon from './NavIcon.vue';

const props = defineProps<{ docTypeId: string; customerId?: string; canEdit?: boolean; title?: string }>();

const loading = ref(false);
const saving = ref(false);
const items = ref<ClauseBindingItem[]>([]);
const effective = ref<ClauseBindingItem[]>([]);
const inherited = ref(false);
const library = ref<ClauseDTO[]>([]);
const pickerOpen = ref(false);
const pickedIds = ref<string[]>([]);

const canEdit = computed(() => props.canEdit !== false);
const isCustomerGroup = computed(() => Boolean(props.customerId));
const hasOwn = computed(() => items.value.length > 0);
const sortedLibrary = computed(() => library.value.filter((c) => c.enabled));

async function load(): Promise<void> {
  if (!props.docTypeId) return;
  loading.value = true;
  try {
    const [binding, lib] = await Promise.all([
      clausesApi.getBinding(props.docTypeId, props.customerId),
      clausesApi.list({ page_size: 200, enabled: 'true' }),
    ]);
    items.value = binding.items;
    effective.value = binding.effective_items;
    inherited.value = binding.inherited;
    library.value = lib.items;
  } catch (e) {
    message.error(describeError(e));
  } finally {
    loading.value = false;
  }
}

watch(
  () => [props.docTypeId, props.customerId],
  () => {
    void load();
  },
  { immediate: true },
);

function openPicker(): void {
  pickedIds.value = [];
  pickerOpen.value = true;
}

function addPicked(): void {
  const existing = new Set(items.value.map((it) => it.clause_id));
  for (const id of pickedIds.value) {
    const c = library.value.find((x) => x.id === id);
    if (!c || existing.has(id)) continue;
    items.value = [
      ...items.value,
      { clause_id: c.id, code: c.code, category: c.category, title: c.title, content: c.content, enabled: c.enabled, seq_no: items.value.length + 1 },
    ];
    existing.add(id);
  }
  pickerOpen.value = false;
}

function removeAt(index: number): void {
  items.value = items.value.filter((_, i) => i !== index).map((it, i) => ({ ...it, seq_no: i + 1 }));
}

function move(index: number, delta: number): void {
  const target = index + delta;
  if (target < 0 || target >= items.value.length) return;
  const next = [...items.value];
  const tmp = next[index];
  next[index] = next[target];
  next[target] = tmp;
  items.value = next.map((it, i) => ({ ...it, seq_no: i + 1 }));
}

async function save(): Promise<void> {
  if (!props.docTypeId) return;
  saving.value = true;
  try {
    const res = await clausesApi.setBinding(props.docTypeId, props.customerId, items.value.map((it) => it.clause_id));
    items.value = res.items;
    effective.value = res.effective_items;
    inherited.value = res.inherited;
    message.success('条款绑定已保存');
  } catch (e) {
    message.error(describeError(e));
  } finally {
    saving.value = false;
  }
}

async function copyFromDefault(): Promise<void> {
  if (!props.customerId) return;
  saving.value = true;
  try {
    const res = await clausesApi.copyDefault(props.docTypeId, props.customerId);
    items.value = res.items;
    effective.value = res.effective_items;
    inherited.value = res.inherited;
    message.success('已从默认条款复制');
  } catch (e) {
    message.error(describeError(e));
  } finally {
    saving.value = false;
  }
}

function clearGroup(): void {
  items.value = [];
}

function clauseTitle(it: ClauseBindingItem): string {
  return it.title || it.code || '未命名条款';
}
</script>

<template>
  <div class="binding-editor">
    <Spin :spinning="loading">
      <div class="binding-head">
        <div class="binding-title">
          {{ props.title || (isCustomerGroup ? '客户专属条款' : '默认条款组') }}
          <span v-if="isCustomerGroup && inherited && hasOwn === false" class="df-tag-soft gray">未配置专属，使用默认条款组</span>
          <span v-else-if="isCustomerGroup && inherited" class="df-tag-soft orange">专属组为空，使用默认条款组</span>
        </div>
        <div class="df-toolbar">
          <Button v-if="isCustomerGroup" :loading="saving" @click="copyFromDefault">从默认条款复制</Button>
          <template v-if="canEdit">
            <Button @click="openPicker">＋ 添加条款</Button>
            <Button v-if="items.length > 0" @click="clearGroup">清空</Button>
            <Button type="primary" :loading="saving" @click="save">保存绑定</Button>
          </template>
        </div>
      </div>

      <div v-if="items.length === 0" class="binding-empty">
        <Empty :description="isCustomerGroup ? '尚未为客户配置专属条款，开单时将使用默认条款组' : '默认条款组为空'" />
        <div v-if="isCustomerGroup && effective.length > 0" class="effective-list">
          <div class="df-hint">当前生效的默认条款（只读预览）：</div>
          <div v-for="it in effective" :key="it.clause_id" class="clause-row readonly">
            <div class="clause-main">
              <div class="clause-title">{{ clauseTitle(it) }}</div>
              <div class="clause-content">{{ it.content }}</div>
            </div>
          </div>
        </div>
      </div>

      <div v-else class="clause-list">
        <div v-for="(it, index) in items" :key="`${it.clause_id}-${index}`" class="clause-row">
          <div class="clause-index">{{ index + 1 }}</div>
          <div class="clause-main">
            <div class="clause-title">
              {{ clauseTitle(it) }}
              <span v-if="it.category" class="df-tag-soft gray">{{ it.category }}</span>
              <span v-if="!it.enabled" class="df-tag-soft red">条款已停用（不会生效）</span>
            </div>
            <div class="clause-content">{{ it.content }}</div>
          </div>
          <div v-if="canEdit" class="clause-actions">
            <Button size="small" :disabled="index === 0" @click="move(index, -1)">上移</Button>
            <Button size="small" :disabled="index === items.length - 1" @click="move(index, 1)">下移</Button>
            <Button size="small" danger @click="removeAt(index)">移除</Button>
          </div>
        </div>
      </div>
    </Spin>

    <Modal v-model:open="pickerOpen" title="从条款库添加" width="640px" @ok="addPicked">
      <div class="df-hint" style="margin-bottom: 8px">仅显示启用的条款，可多选。</div>
      <Select
        v-model:value="pickedIds"
        mode="multiple"
        style="width: 100%"
        placeholder="搜索并选择条款"
        option-filter-prop="label"
        :options="sortedLibrary.map((c) => ({ value: c.id, label: `${c.code} · ${c.title || c.category || '未命名'}` }))"
        show-search
      />
      <div class="picker-hint">
        <NavIcon name="clauses" :size="14" /> 可到「条款库」维护更多常用条款。
      </div>
    </Modal>
  </div>
</template>

<style scoped>
.binding-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
  flex-wrap: wrap;
}
.binding-title {
  font-size: 14px;
  font-weight: 700;
  display: flex;
  align-items: center;
  gap: 8px;
}
.clause-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.clause-row {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  border: 1px solid var(--df-border-soft);
  border-radius: 8px;
  padding: 10px 12px;
  background: #fbfcfe;
}
.clause-index {
  width: 24px;
  height: 24px;
  border-radius: 6px;
  background: var(--df-primary-soft);
  color: var(--df-primary);
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 700;
  font-size: 12px;
  flex: 0 0 auto;
}
.clause-main {
  flex: 1;
  min-width: 0;
}
.clause-title {
  font-weight: 600;
  margin-bottom: 4px;
  display: flex;
  align-items: center;
  gap: 6px;
}
.clause-content {
  white-space: pre-wrap;
  color: #5b6472;
  font-size: 12.5px;
  line-height: 1.6;
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.clause-actions {
  display: flex;
  gap: 6px;
  flex: 0 0 auto;
}
.binding-empty {
  padding: 8px 0;
}
.effective-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 8px;
}
.picker-hint {
  margin-top: 10px;
  color: #98a2b3;
  font-size: 12px;
  display: flex;
  align-items: center;
  gap: 6px;
}
</style>
