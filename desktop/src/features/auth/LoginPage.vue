<script setup lang="ts">
import { reactive, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Alert, Button, Input } from 'ant-design-vue';
import { useSessionStore } from '@/stores/session';
import { describeError } from '@/utils/errors';
import { isTauriRuntime } from '@/api/transport';

const session = useSessionStore();
const router = useRouter();
const route = useRoute();

const form = reactive({
  serverUrl: session.serverUrl || 'http://127.0.0.1:8090',
  username: '',
  password: '',
});
const error = ref('');

async function submit(): Promise<void> {
  error.value = '';
  if (!form.serverUrl.trim()) {
    error.value = '请填写服务器地址';
    return;
  }
  if (!form.username.trim() || !form.password) {
    error.value = '请输入用户名和密码';
    return;
  }
  try {
    await session.login(form.serverUrl, form.username, form.password);
    const redirect = typeof route.query.redirect === 'string' && route.query.redirect.startsWith('/') ? route.query.redirect : '/dashboard';
    await router.replace(redirect);
  } catch (e) {
    error.value = describeError(e);
  }
}
</script>

<template>
  <div class="login-page">
    <section class="hero">
      <div class="hero-brand">
        <svg viewBox="0 0 32 32" width="44" height="44" aria-hidden="true">
          <defs>
            <linearGradient id="login-brand" x1="0" y1="0" x2="1" y2="1">
              <stop offset="0" stop-color="#4a94ff" />
              <stop offset="1" stop-color="#1660d6" />
            </linearGradient>
          </defs>
          <rect x="1" y="1" width="30" height="30" rx="8" fill="url(#login-brand)" />
          <rect x="9.5" y="7" width="13" height="18" rx="2" fill="#ffffff" />
          <path d="M19 7 L22.5 10.5 L19 10.5 Z" fill="#bcd8ff" />
          <rect x="12" y="14" width="8" height="1.6" rx="0.8" fill="#3b82f6" />
          <rect x="12" y="17.5" width="8" height="1.6" rx="0.8" fill="#3b82f6" />
          <rect x="12" y="21" width="5" height="1.6" rx="0.8" fill="#3b82f6" />
        </svg>
        <div>
          <div class="hero-name">DocForge 单据坊</div>
          <div class="hero-slogan">每一张单据，都拿得出手。</div>
        </div>
      </div>
      <ul class="hero-points">
        <li>
          <span class="num">01</span>
          <div>
            <h4>开单快</h4>
            <p>选客户、选商品，单价与备注按「客户 + 商品」自动带出，金额与大写实时计算。</p>
          </div>
        </li>
        <li>
          <span class="num">02</span>
          <div>
            <h4>条款好管</h4>
            <p>条款库统一维护，按客户与单据类型自动套用，已出单据保存快照不受影响。</p>
          </div>
        </li>
        <li>
          <span class="num">03</span>
          <div>
            <h4>模板灵活</h4>
            <p>可视化拖拽设计任意版式，支持变量、明细表、签章位、条码二维码与针式纸型。</p>
          </div>
        </li>
      </ul>
      <div class="hero-foot">{{ isTauriRuntime() ? '安全桌面客户端' : '浏览器调试模式' }}</div>
    </section>

    <section class="panel">
      <div class="login-card">
        <h1>欢迎回来</h1>
        <p class="login-sub">登录到 DocForge 单据坊服务端</p>
        <Alert v-if="error" type="error" show-icon :message="error" style="margin-bottom: 14px" />
        <div class="field">
          <label>服务器地址</label>
          <Input v-model:value="form.serverUrl" size="large" placeholder="http://127.0.0.1:8090" allow-clear />
        </div>
        <div class="field">
          <label>用户名</label>
          <Input v-model:value="form.username" size="large" placeholder="用户名" autocomplete="username" />
        </div>
        <div class="field">
          <label>密码</label>
          <Input.Password v-model:value="form.password" size="large" placeholder="密码" autocomplete="current-password" @press-enter="submit" />
        </div>
        <Button type="primary" size="large" block :loading="session.loggingIn" style="margin-top: 6px" @click="submit">登录</Button>
        <p class="tip">首次部署默认管理员为 admin，初始密码见部署文档，登录后请及时修改。</p>
      </div>
    </section>
  </div>
</template>

<style scoped>
.login-page {
  display: grid;
  grid-template-columns: minmax(420px, 1.05fr) minmax(380px, 0.95fr);
  min-height: 100vh;
  background: #f4f6f9;
}
.hero {
  background: radial-gradient(120% 90% at 10% 0%, #2a7df2 0%, #1660d6 48%, #0e3f9c 100%);
  color: #ffffff;
  padding: 56px 60px;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  position: relative;
  overflow: hidden;
}
.hero::after {
  content: '';
  position: absolute;
  right: -120px;
  bottom: -140px;
  width: 420px;
  height: 420px;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.08);
}
.hero-brand {
  display: flex;
  align-items: center;
  gap: 14px;
}
.hero-name {
  font-size: 24px;
  font-weight: 800;
  letter-spacing: 0.5px;
}
.hero-slogan {
  font-size: 13px;
  opacity: 0.85;
  margin-top: 4px;
}
.hero-points {
  list-style: none;
  padding: 0;
  margin: 40px 0;
  display: flex;
  flex-direction: column;
  gap: 26px;
  position: relative;
  z-index: 1;
}
.hero-points li {
  display: flex;
  gap: 16px;
  align-items: flex-start;
}
.hero-points .num {
  font-size: 13px;
  font-weight: 700;
  padding: 4px 9px;
  border-radius: 8px;
  background: rgba(255, 255, 255, 0.16);
  letter-spacing: 1px;
}
.hero-points h4 {
  margin: 0 0 4px;
  font-size: 16px;
}
.hero-points p {
  margin: 0;
  font-size: 13px;
  line-height: 1.7;
  opacity: 0.86;
  max-width: 420px;
}
.hero-foot {
  font-size: 12px;
  opacity: 0.7;
  position: relative;
  z-index: 1;
}
.panel {
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 40px;
}
.login-card {
  width: 100%;
  max-width: 380px;
  background: #ffffff;
  border-radius: 16px;
  box-shadow: 0 18px 50px rgba(15, 35, 95, 0.12);
  padding: 34px 32px 28px;
}
.login-card h1 {
  margin: 0 0 4px;
  font-size: 22px;
  font-weight: 800;
  color: #1c2430;
}
.login-sub {
  margin: 0 0 22px;
  color: #7b8799;
  font-size: 13px;
}
.field {
  margin-bottom: 14px;
}
.field label {
  display: block;
  font-size: 12.5px;
  color: #4b5563;
  margin-bottom: 6px;
}
.tip {
  margin: 16px 0 0;
  font-size: 12px;
  color: #98a2b3;
  line-height: 1.6;
}
@media (max-width: 960px) {
  .login-page {
    grid-template-columns: 1fr;
  }
  .hero {
    display: none;
  }
}
</style>
