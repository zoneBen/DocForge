<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue';
import { Alert, Button, Input, Spin, message } from 'ant-design-vue';
import { companyApi } from '@/api';
import type { CompanyDTO } from '@/api/types';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';

type AssetKind = 'LOGO' | 'SEAL' | 'SIGNATURE';

const session = useSessionStore();
const loading = ref(true);
const saving = ref(false);
const uploading = ref<AssetKind | ''>('');
const error = ref('');
const savedAt = ref('');

const form = reactive<CompanyDTO>({
  name: '',
  short_name: '',
  address: '',
  phone: '',
  email: '',
  tax_no: '',
  bank_name: '',
  bank_account: '',
  logo_file_id: '',
  seal_file_id: '',
  signature_file_id: '',
  updated_at: '',
});

const previews = reactive<Record<AssetKind, string>>({ LOGO: '', SEAL: '', SIGNATURE: '' });

const assetDefs: { kind: AssetKind; field: 'logo_file_id' | 'seal_file_id' | 'signature_file_id'; title: string; hint: string }[] = [
  { kind: 'LOGO', field: 'logo_file_id', title: '公司 Logo', hint: '用于页眉或 {{company.logo}} 变量' },
  { kind: 'SEAL', field: 'seal_file_id', title: '电子印章', hint: '用于盖章图层或 {{company.seal}}，建议透明白底 PNG' },
  { kind: 'SIGNATURE', field: 'signature_file_id', title: '电子签名', hint: '用于签章位或 {{company.signature}}，建议透明 PNG' },
];

const canManage = () => session.can('company.manage');

async function loadPreview(kind: AssetKind, fileId: string): Promise<void> {
  if (!fileId) {
    previews[kind] = '';
    return;
  }
  try {
    const res = await companyApi.fileBinary(fileId);
    previews[kind] = `data:${res.contentType || 'image/png'};base64,${res.base64}`;
  } catch {
    previews[kind] = '';
  }
}

async function load(): Promise<void> {
  loading.value = true;
  try {
    const data = await companyApi.get();
    Object.assign(form, data);
    await Promise.all(assetDefs.map((a) => loadPreview(a.kind, data[a.field])));
  } catch (e) {
    error.value = describeError(e);
  } finally {
    loading.value = false;
  }
}

onMounted(load);

async function save(): Promise<void> {
  if (!form.name.trim()) {
    error.value = '公司名称不能为空';
    return;
  }
  saving.value = true;
  error.value = '';
  try {
    // Only send update fields: extra DTO properties (e.g. updated_at) are rejected by the API.
    const updated = await companyApi.update({
      name: form.name,
      short_name: form.short_name,
      address: form.address,
      phone: form.phone,
      email: form.email,
      tax_no: form.tax_no,
      bank_name: form.bank_name,
      bank_account: form.bank_account,
      logo_file_id: form.logo_file_id,
      seal_file_id: form.seal_file_id,
      signature_file_id: form.signature_file_id,
    });
    Object.assign(form, updated);
    savedAt.value = updated.updated_at;
    message.success('公司信息已保存');
  } catch (e) {
    error.value = describeError(e);
  } finally {
    saving.value = false;
  }
}

function triggerUpload(kind: AssetKind): void {
  const input = document.createElement('input');
  input.type = 'file';
  input.accept = 'image/png,image/jpeg,image/webp,image/svg+xml';
  input.onchange = async () => {
    const file = input.files?.[0];
    if (!file) return;
    if (file.size > 5 * 1024 * 1024) {
      message.error('图片不能超过 5 MB');
      return;
    }
    uploading.value = kind;
    try {
      const uploaded = await companyApi.upload(file, kind);
      const field = assetDefs.find((a) => a.kind === kind)!.field;
      form[field] = uploaded.id;
      await loadPreview(kind, uploaded.id);
      message.success('图片已上传，请点击「保存公司信息」使其生效');
    } catch (e) {
      message.error(describeError(e));
    } finally {
      uploading.value = '';
    }
  };
  input.click();
}

function clearAsset(kind: AssetKind): void {
  const def = assetDefs.find((a) => a.kind === kind)!;
  form[def.field] = '';
  previews[kind] = '';
}
</script>

<template>
  <div class="page">
    <div class="page-heading">
      <div>
        <h2>公司信息</h2>
        <div class="subtitle">公司信息、Logo、电子印章与签名对全部模板与单据生效。</div>
      </div>
      <Button v-if="canManage()" type="primary" :loading="saving" @click="save">保存公司信息</Button>
    </div>

    <Alert v-if="error" type="error" show-icon :message="error" />
    <Spin :spinning="loading">
      <div class="df-card">
        <h3 class="df-card-title">基本资料</h3>
        <div class="df-form-grid">
          <div class="df-field">
            <label class="required">公司名称</label>
            <Input v-model:value="form.name" :disabled="!canManage()" />
          </div>
          <div class="df-field">
            <label>公司简称</label>
            <Input v-model:value="form.short_name" :disabled="!canManage()" />
          </div>
          <div class="df-field">
            <label>电话</label>
            <Input v-model:value="form.phone" :disabled="!canManage()" />
          </div>
          <div class="df-field" style="grid-column: span 2">
            <label>地址</label>
            <Input v-model:value="form.address" :disabled="!canManage()" />
          </div>
          <div class="df-field">
            <label>邮箱</label>
            <Input v-model:value="form.email" :disabled="!canManage()" />
          </div>
          <div class="df-field">
            <label>税号</label>
            <Input v-model:value="form.tax_no" :disabled="!canManage()" />
          </div>
          <div class="df-field">
            <label>开户行</label>
            <Input v-model:value="form.bank_name" :disabled="!canManage()" />
          </div>
          <div class="df-field">
            <label>银行账号</label>
            <Input v-model:value="form.bank_account" :disabled="!canManage()" />
          </div>
        </div>
        <div v-if="savedAt" class="df-hint" style="margin-top: 8px">最近保存：{{ savedAt }}</div>
      </div>

      <div class="df-card">
        <h3 class="df-card-title">图片资产</h3>
        <div class="asset-grid">
          <div v-for="a in assetDefs" :key="a.kind" class="asset-card">
            <div class="asset-title">{{ a.title }}</div>
            <div class="asset-hint">{{ a.hint }}</div>
            <div class="asset-preview">
              <img v-if="previews[a.kind]" :src="previews[a.kind]" :alt="a.title" />
              <span v-else class="df-hint">未上传</span>
            </div>
            <div class="df-toolbar">
              <Button v-if="canManage()" size="small" :loading="uploading === a.kind" @click="triggerUpload(a.kind)">上传 / 更换</Button>
              <Button v-if="canManage() && form[a.field]" size="small" danger @click="clearAsset(a.kind)">清除</Button>
            </div>
          </div>
        </div>
        <div class="df-hint" style="margin-top: 10px">支持 PNG / JPG / WEBP / SVG，单文件不超过 5 MB；更换后重新渲染即刻生效，已归档 PDF 不受影响。</div>
      </div>
    </Spin>
  </div>
</template>

<style scoped>
.asset-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
}
.asset-card {
  border: 1px solid var(--df-border-soft);
  border-radius: 10px;
  padding: 14px;
  background: #fbfcfe;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.asset-title {
  font-weight: 700;
  font-size: 14px;
}
.asset-hint {
  font-size: 12px;
  color: #98a2b3;
  min-height: 32px;
}
.asset-preview {
  height: 120px;
  border-radius: 8px;
  background: repeating-conic-gradient(#eef1f5 0% 25%, #ffffff 0% 50%) 50% / 18px 18px;
  border: 1px solid var(--df-border-soft);
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
}
.asset-preview img {
  max-width: 92%;
  max-height: 92%;
  object-fit: contain;
}
</style>
