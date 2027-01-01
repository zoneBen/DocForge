import { computed, ref } from 'vue';
import { defineStore } from 'pinia';
import { api } from '@/api/client';
import { normalizeServerUrlInput, transport } from '@/api/transport';
import type { MeDTO, UserDTO } from '@/api/types';

const SERVER_KEY = 'docforge.serverUrl';

export const useSessionStore = defineStore('session', () => {
  const serverUrl = ref(localStorage.getItem(SERVER_KEY) || 'http://127.0.0.1:8090');
  const user = ref<UserDTO | null>(null);
  const permissions = ref<string[]>([]);
  const serverVersion = ref('');
  const ready = ref(false);
  const loggingIn = ref(false);

  let restorePromise: Promise<void> | null = null;

  const authenticated = computed(() => user.value !== null);
  const displayName = computed(() => user.value?.display_name || '');
  const role = computed(() => user.value?.role || '');

  function can(permission: string): boolean {
    return permissions.value.includes(permission);
  }

  function canAny(...perms: string[]): boolean {
    return perms.some((p) => can(p));
  }

  async function loadMe(): Promise<void> {
    const me = await api.get<MeDTO>('/api/v1/me');
    user.value = me.user;
    permissions.value = me.permissions;
    serverVersion.value = me.server_version;
  }

  async function login(url: string, username: string, password: string): Promise<void> {
    loggingIn.value = true;
    try {
      const normalized = normalizeServerUrlInput(url);
      await transport.authLogin(normalized, username.trim(), password);
      serverUrl.value = normalized;
      localStorage.setItem(SERVER_KEY, normalized);
      await loadMe();
    } finally {
      loggingIn.value = false;
    }
  }

  async function logout(): Promise<void> {
    try {
      await transport.authLogout();
    } finally {
      user.value = null;
      permissions.value = [];
    }
  }

  async function restore(): Promise<void> {
    if (restorePromise) return restorePromise;
    restorePromise = (async () => {
      try {
        const st = await transport.authStatus(serverUrl.value || undefined);
        if (st.serverUrl) serverUrl.value = st.serverUrl;
        if (st.authenticated) {
          try {
            await loadMe();
          } catch {
            try {
              const token = await transport.authRefresh(true);
              if (token) {
                await loadMe();
              } else {
                user.value = null;
                permissions.value = [];
              }
            } catch {
              user.value = null;
              permissions.value = [];
            }
          }
        }
      } catch {
        user.value = null;
        permissions.value = [];
      } finally {
        ready.value = true;
      }
    })();
    return restorePromise;
  }

  async function changePassword(oldPassword: string, newPassword: string): Promise<void> {
    await api.post('/api/v1/auth/change-password', { old_password: oldPassword, new_password: newPassword });
    if (user.value) {
      user.value = { ...user.value, must_change_password: false };
    }
  }

  function dismissMustChangePassword(): void {
    if (user.value) {
      user.value = { ...user.value, must_change_password: false };
    }
  }

  return {
    serverUrl,
    user,
    permissions,
    serverVersion,
    ready,
    loggingIn,
    authenticated,
    displayName,
    role,
    can,
    canAny,
    login,
    logout,
    restore,
    loadMe,
    changePassword,
    dismissMustChangePassword,
  };
});
