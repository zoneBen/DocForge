import type { Directive } from 'vue';
import { watchEffect } from 'vue';
import { useSessionStore } from '@/stores/session';

/** v-perm="'perm.code'" — hides the element when the user lacks the permission. */
export const permissionDirective: Directive<HTMLElement, string | string[]> = {
  mounted(el, binding) {
    const session = useSessionStore();
    const perms = Array.isArray(binding.value) ? binding.value : [binding.value];
    const stop = watchEffect(() => {
      const ok = perms.some((p) => session.can(p));
      el.style.display = ok ? '' : 'none';
    });
    (el as HTMLElement & { __permStop?: () => void }).__permStop = stop;
  },
  unmounted(el) {
    (el as HTMLElement & { __permStop?: () => void }).__permStop?.();
  },
};
