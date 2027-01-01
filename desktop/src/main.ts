import { createApp } from 'vue';
import { createPinia } from 'pinia';
import 'ant-design-vue/dist/reset.css';
import '@/styles/global.css';
import App from './App.vue';
import { createAppRouter, installRouterGuards } from './app/router';
import { permissionDirective } from './app/permission';

const app = createApp(App);
const pinia = createPinia();
app.use(pinia);
const router = createAppRouter();
installRouterGuards(router, pinia);
app.use(router);
app.directive('perm', permissionDirective);
app.mount('#app');
