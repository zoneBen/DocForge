import { createRouter, createWebHashHistory, type Router } from 'vue-router';
import type { Pinia } from 'pinia';
import { useSessionStore } from '@/stores/session';

const routes = [
  {
    path: '/login',
    name: 'login',
    component: () => import('@/features/auth/LoginPage.vue'),
    meta: { public: true, title: '登录' },
  },
  {
    path: '/',
    component: () => import('@/components/AppShell.vue'),
    children: [
      { path: '', redirect: '/dashboard' },
      { path: 'dashboard', name: 'dashboard', component: () => import('@/features/dashboard/DashboardPage.vue'), meta: { title: '工作台' } },
      { path: 'documents', name: 'documents', component: () => import('@/features/documents/DocumentListPage.vue'), meta: { title: '单据列表', permission: 'document.view' } },
      { path: 'documents/new', name: 'document-new', component: () => import('@/features/documents/DocumentCreatePage.vue'), meta: { title: '新建单据', permission: 'document.create' } },
      { path: 'documents/:id/edit', name: 'document-edit', component: () => import('@/features/documents/DocumentEditPage.vue'), meta: { title: '单据编辑', permission: 'document.edit' } },
      { path: 'documents/:id', name: 'document-detail', component: () => import('@/features/documents/DocumentDetailPage.vue'), meta: { title: '单据详情', permission: 'document.view' } },
      { path: 'customers', name: 'customers', component: () => import('@/features/masterdata/CustomersPage.vue'), meta: { title: '客户管理', permission: 'masterdata.customer.view' } },
      { path: 'customers/:id', name: 'customer-detail', component: () => import('@/features/masterdata/CustomerDetailPage.vue'), meta: { title: '客户详情', permission: 'masterdata.customer.view' } },
      { path: 'products', name: 'products', component: () => import('@/features/masterdata/ProductsPage.vue'), meta: { title: '商品管理', permission: 'masterdata.product.view' } },
      { path: 'employees', name: 'employees', component: () => import('@/features/masterdata/EmployeesPage.vue'), meta: { title: '员工管理', permission: 'masterdata.employee.view' } },
      { path: 'price-memory', name: 'price-memory', component: () => import('@/features/masterdata/PriceMemoryPage.vue'), meta: { title: '价格备注记忆', permission: 'price_memo.view' } },
      { path: 'doc-types', name: 'doc-types', component: () => import('@/features/doctypes/DocTypesPage.vue'), meta: { title: '单据类型', permission: 'doc_type.view' } },
      { path: 'clauses', name: 'clauses', component: () => import('@/features/clauses/ClausesPage.vue'), meta: { title: '条款库', permission: 'clause.view' } },
      { path: 'clause-bindings', name: 'clause-bindings', component: () => import('@/features/clauses/ClauseBindingsPage.vue'), meta: { title: '条款绑定', permission: 'clause.view' } },
      { path: 'templates', name: 'templates', component: () => import('@/features/templates/TemplatesPage.vue'), meta: { title: '模板管理', permission: 'template.view' } },
      { path: 'system/company', name: 'company', component: () => import('@/features/system/CompanyPage.vue'), meta: { title: '公司信息', permission: 'company.view' } },
      { path: 'system/users', name: 'users', component: () => import('@/features/system/UsersPage.vue'), meta: { title: '用户与角色', permission: 'system.user.manage' } },
      { path: 'system/print-logs', name: 'print-logs', component: () => import('@/features/system/PrintLogsPage.vue'), meta: { title: '打印记录', permission: 'print_log.view' } },
      { path: 'system/audit-logs', name: 'audit-logs', component: () => import('@/features/system/AuditLogsPage.vue'), meta: { title: '审计日志', permission: 'system.audit.view' } },
      { path: 'system/backups', name: 'backups', component: () => import('@/features/system/BackupsPage.vue'), meta: { title: '数据备份与还原', permission: 'system.backup.manage' } },
    ],
  },
  {
    path: '/templates/:id/designer',
    name: 'template-designer',
    component: () => import('@/features/templates/TemplateDesignerPage.vue'),
    meta: { title: '模板设计器', permission: 'template.view' },
  },
  { path: '/:pathMatch(.*)*', redirect: '/dashboard' },
];

export function createAppRouter(): Router {
  return createRouter({
    history: createWebHashHistory(),
    routes,
    scrollBehavior: () => ({ top: 0 }),
  });
}

export function installRouterGuards(router: Router, pinia: Pinia): void {
  router.beforeEach(async (to) => {
    const session = useSessionStore(pinia);
    if (!session.ready) {
      await session.restore();
    }
    if (to.meta.public) {
      if (session.authenticated) {
        return { path: '/dashboard' };
      }
      return true;
    }
    if (!session.authenticated) {
      return { name: 'login', query: { redirect: to.fullPath } };
    }
    const perm = to.meta.permission as string | undefined;
    if (perm && !session.can(perm)) {
      return { path: '/dashboard' };
    }
    return true;
  });
}
