<script setup lang="ts">
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useSessionStore } from '@/stores/session';
import NavIcon from './NavIcon.vue';

interface NavItem {
  label: string;
  path: string;
  icon: string;
  permission?: string;
  match?: string;
}

interface NavSection {
  label: string;
  items: NavItem[];
}

const session = useSessionStore();
const route = useRoute();
const router = useRouter();

const sections: NavSection[] = [
  {
    label: '',
    items: [{ label: '工作台', path: '/dashboard', icon: 'dashboard' }],
  },
  {
    label: '单据',
    items: [
      { label: '单据列表', path: '/documents', icon: 'documents', permission: 'document.view', match: '/documents' },
      { label: '新建单据', path: '/documents/new', icon: 'plus', permission: 'document.create' },
    ],
  },
  {
    label: '基础资料',
    items: [
      { label: '客户管理', path: '/customers', icon: 'customers', permission: 'masterdata.customer.view', match: '/customers' },
      { label: '商品管理', path: '/products', icon: 'products', permission: 'masterdata.product.view' },
      { label: '员工管理', path: '/employees', icon: 'users', permission: 'masterdata.employee.view' },
      { label: '价格备注记忆', path: '/price-memory', icon: 'memory', permission: 'price_memo.view' },
    ],
  },
  {
    label: '配置',
    items: [
      { label: '单据类型', path: '/doc-types', icon: 'doc-types', permission: 'doc_type.view' },
      { label: '条款库', path: '/clauses', icon: 'clauses', permission: 'clause.view' },
      { label: '条款绑定', path: '/clause-bindings', icon: 'bindings', permission: 'clause.view' },
      { label: '模板管理', path: '/templates', icon: 'templates', permission: 'template.view', match: '/templates' },
    ],
  },
  {
    label: '系统',
    items: [
      { label: '公司信息', path: '/system/company', icon: 'company', permission: 'company.view' },
      { label: '用户与角色', path: '/system/users', icon: 'users', permission: 'system.user.manage' },
      { label: '打印记录', path: '/system/print-logs', icon: 'print', permission: 'print_log.view' },
      { label: '审计日志', path: '/system/audit-logs', icon: 'audit', permission: 'system.audit.view' },
      { label: '数据备份', path: '/system/backups', icon: 'backup', permission: 'system.backup.manage' },
    ],
  },
];

const visibleSections = computed(() =>
  sections
    .map((s) => ({ ...s, items: s.items.filter((it) => !it.permission || session.can(it.permission)) }))
    .filter((s) => s.items.length > 0),
);

function isActive(item: NavItem): boolean {
  if (item.path === '/documents/new') return route.path === '/documents/new';
  const base = item.match ?? item.path;
  if (item.path === '/documents') {
    return route.path === '/documents' || (route.path.startsWith('/documents/') && route.path !== '/documents/new');
  }
  return route.path === item.path || route.path.startsWith(`${base}/`);
}

function go(item: NavItem): void {
  if (route.path !== item.path) void router.push(item.path);
}
</script>

<template>
  <aside class="sidebar">
    <div class="brand" @click="router.push('/dashboard')">
      <div class="brand-mark">
        <svg viewBox="0 0 32 32" width="30" height="30" aria-hidden="true">
          <defs>
            <linearGradient id="df-brand" x1="0" y1="0" x2="1" y2="1">
              <stop offset="0" stop-color="#4a94ff" />
              <stop offset="1" stop-color="#1660d6" />
            </linearGradient>
          </defs>
          <rect x="1" y="1" width="30" height="30" rx="8" fill="url(#df-brand)" />
          <rect x="9.5" y="7" width="13" height="18" rx="2" fill="#ffffff" />
          <path d="M19 7 L22.5 10.5 L19 10.5 Z" fill="#bcd8ff" />
          <rect x="12" y="14" width="8" height="1.6" rx="0.8" fill="#3b82f6" />
          <rect x="12" y="17.5" width="8" height="1.6" rx="0.8" fill="#3b82f6" />
          <rect x="12" y="21" width="5" height="1.6" rx="0.8" fill="#3b82f6" />
        </svg>
      </div>
      <div class="brand-text">
        <div class="brand-name">DocForge</div>
        <div class="brand-sub">单据坊</div>
      </div>
    </div>

    <nav class="nav">
      <div v-for="(section, si) in visibleSections" :key="si" class="nav-section">
        <div v-if="section.label" class="nav-label">{{ section.label }}</div>
        <button
          v-for="item in section.items"
          :key="item.path"
          type="button"
          class="nav-item"
          :class="{ active: isActive(item) }"
          @click="go(item)"
        >
          <NavIcon :name="item.icon" />
          <span>{{ item.label }}</span>
        </button>
      </div>
    </nav>

    <div class="sidebar-foot">
      <div class="server-dot" :class="{ on: session.authenticated }" />
      <span class="server-text">{{ session.serverUrl }}</span>
    </div>
  </aside>
</template>

<style scoped>
.sidebar {
  width: var(--df-sidebar-width);
  flex: 0 0 var(--df-sidebar-width);
  height: 100vh;
  background: #ffffff;
  border-right: 1px solid var(--df-border);
  display: flex;
  flex-direction: column;
  position: sticky;
  top: 0;
}
.brand {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 18px 18px 14px;
  cursor: pointer;
}
.brand-name {
  font-size: 17px;
  font-weight: 800;
  color: #1b2a44;
  letter-spacing: 0.2px;
  line-height: 1.1;
}
.brand-sub {
  font-size: 12px;
  color: #7b8799;
  margin-top: 2px;
}
.nav {
  flex: 1;
  overflow-y: auto;
  padding: 6px 12px 12px;
}
.nav-section {
  margin-bottom: 8px;
}
.nav-label {
  font-size: 11.5px;
  color: #98a2b3;
  padding: 8px 10px 4px;
  letter-spacing: 0.5px;
}
.nav-item {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  border: none;
  background: transparent;
  color: #4b5563;
  padding: 9px 12px;
  border-radius: 8px;
  font-size: 13.5px;
  cursor: pointer;
  text-align: left;
  margin-bottom: 2px;
  transition: background 0.15s, color 0.15s;
}
.nav-item:hover {
  background: #f1f6ff;
  color: #1d4ed8;
}
.nav-item.active {
  background: linear-gradient(92deg, #2f8bfd 0%, #1677ff 100%);
  color: #ffffff;
  font-weight: 600;
  box-shadow: 0 4px 10px rgba(22, 119, 255, 0.28);
}
.sidebar-foot {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 10px 16px 14px;
  border-top: 1px solid var(--df-border-soft);
  font-size: 11.5px;
  color: #98a2b3;
}
.server-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #d0d5dd;
  flex: 0 0 auto;
}
.server-dot.on {
  background: #22a06b;
}
.server-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
