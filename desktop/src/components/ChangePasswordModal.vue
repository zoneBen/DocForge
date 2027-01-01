<script setup lang="ts">
import { reactive, ref, watch } from 'vue';
import { Modal, Form, Input, message, Alert } from 'ant-design-vue';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';

const props = defineProps<{ open: boolean; reason?: string }>();
const emit = defineEmits<{ (e: 'update:open', v: boolean): void; (e: 'done'): void }>();

const session = useSessionStore();
const saving = ref(false);
const error = ref('');
const form = reactive({ oldPassword: '', newPassword: '', confirmPassword: '' });

watch(
  () => props.open,
  (v) => {
    if (v) {
      form.oldPassword = '';
      form.newPassword = '';
      form.confirmPassword = '';
      error.value = '';
    }
  },
);

async function submit(): Promise<void> {
  error.value = '';
  if (!form.oldPassword || !form.newPassword) {
    error.value = '请填写原密码和新密码';
    return;
  }
  if (form.newPassword.length < 8) {
    error.value = '新密码长度至少 8 位';
    return;
  }
  if (form.newPassword !== form.confirmPassword) {
    error.value = '两次输入的新密码不一致';
    return;
  }
  saving.value = true;
  try {
    await session.changePassword(form.oldPassword, form.newPassword);
    message.success('密码已修改');
    emit('update:open', false);
    emit('done');
  } catch (e) {
    error.value = describeError(e);
  } finally {
    saving.value = false;
  }
}

function cancel(): void {
  emit('update:open', false);
}
</script>

<template>
  <Modal :open="props.open" title="修改密码" :confirm-loading="saving" ok-text="确认修改" cancel-text="稍后再说" @ok="submit" @cancel="cancel">
    <Alert v-if="props.reason" type="info" show-icon :message="props.reason" style="margin-bottom: 12px" />
    <Alert v-if="error" type="error" show-icon :message="error" style="margin-bottom: 12px" />
    <Form layout="vertical">
      <Form.Item label="原密码" required><Input.Password v-model:value="form.oldPassword" placeholder="请输入原密码" /></Form.Item>
      <Form.Item label="新密码" required><Input.Password v-model:value="form.newPassword" placeholder="至少 8 位" /></Form.Item>
      <Form.Item label="确认新密码" required><Input.Password v-model:value="form.confirmPassword" placeholder="再次输入新密码" @press-enter="submit" /></Form.Item>
    </Form>
  </Modal>
</template>
