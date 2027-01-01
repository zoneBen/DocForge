<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Dropdown, Menu, MenuItem, Avatar, message } from 'ant-design-vue';
import { useSessionStore } from '@/stores/session';
import { roleLabel } from '@/utils/format';
import AppSidebar from './AppSidebar.vue';
import ChangePasswordModal from './ChangePasswordModal.vue';

const session = useSessionStore();
const route = useRoute();
const router = useRouter();

const pageTitle = computed(() => (route.meta.title as string) || 'DocForge');
const changeOpen = ref(false);
const DISMISS_KEY = 'docforge.mustChangeDismissed';
const dismissedMustChange = ref(sessionStorage.getItem(DISMISS_KEY) === '1');

watch(
  () => session.user?.id,
  () => {
    dismissedMustChange.value = sessionStorage.getItem(DISMISS_KEY) === '1';
  },
);

const mustChangeOpen = computed({
  get: () => Boolean(session.user?.must_change_password) && !dismissedMustChange.value && !changeOpen.value,
  set: (v: boolean) => {
    if (!v) {
      dismissedMustChange.value = true;
      sessionStorage.setItem(DISMISS_KEY, '1');
    }
  },
});

async function onMenu(info: { key: string | number }): Promise<void> {
  const key = String(info.key);
  if (key === 'password') {
    dismissedMustChange.value = true;
    changeOpen.value = true;
    return;
  }
  if (key === 'logout') {
    await session.logout();
    await router.replace({ name: 'login' });
    message.success('已退出登录');
  }
}
</script>

<template>
  <div class="shell">
    <AppSidebar />
    <div class="shell-main">
      <header class="topbar">
        <div class="topbar-title">{{ pageTitle }}</div>
        <div class="topbar-right">
          <span class="status-pill">
            <span class="dot" />
            已连接 {{ session.serverUrl }}
          </span>
          <Dropdown>
            <button type="button" class="user-btn">
              <Avatar :size="28" style="background: #1677ff; font-weight: 700">
                {{ (session.displayName || 'U').slice(0, 1) }}
              </Avatar>
              <span class="user-meta">
                <span class="user-name">{{ session.displayName }}</span>
                <span class="user-role">{{ roleLabel(session.role) }}</span>
              </span>
            </button>
            <template #overlay>
              <Menu @click="onMenu">
                <MenuItem key="password"><span>修改密码</span></MenuItem>
                <Menu.Divider />
                <MenuItem key="logout"><span style="color: #e5484d">退出登录</span></MenuItem>
              </Menu>
            </template>
          </Dropdown>
        </div>
      </header>
      <main class="shell-content">
        <RouterView v-slot="{ Component }">
          <component :is="Component" :key="route.fullPath" />
        </RouterView>
      </main>
    </div>

    <ChangePasswordModal v-model:open="mustChangeOpen" reason="当前账号需要修改初始密码后才能继续使用。" />
    <ChangePasswordModal v-model:open="changeOpen" />
  </div>
</template>

<style scoped>
.shell {
  display: flex;
  min-height: 100vh;
  background: var(--df-bg);
}
.shell-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.topbar {
  height: var(--df-topbar-height);
  background: rgba(255, 255, 255, 0.92);
  backdrop-filter: blur(8px);
  border-bottom: 1px solid var(--df-border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 22px;
  position: sticky;
  top: 0;
  z-index: 20;
}
.topbar-title {
  font-size: 15px;
  font-weight: 700;
  color: #1f2937;
}
.topbar-right {
  display: flex;
  align-items: center;
  gap: 16px;
}
.status-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: #667085;
  background: #f4f7fb;
  border: 1px solid var(--df-border-soft);
  padding: 4px 10px;
  border-radius: 999px;
  max-width: 280px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.status-pill .dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #22a06b;
  flex: 0 0 auto;
}
.user-btn {
  display: flex;
  align-items: center;
  gap: 8px;
  border: none;
  background: transparent;
  cursor: pointer;
  padding: 4px 6px;
  border-radius: 8px;
}
.user-btn:hover {
  background: #f2f5fa;
}
.user-meta {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  line-height: 1.2;
}
.user-name {
  font-size: 13px;
  font-weight: 600;
  color: #1f2937;
}
.user-role {
  font-size: 11px;
  color: #98a2b3;
}
.shell-content {
  padding: 18px 22px 32px;
  flex: 1;
  min-width: 0;
}
</style>
