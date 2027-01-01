import { defineConfig } from 'vitest/config';
import vue from '@vitejs/plugin-vue';
import pkg from './package.json';

const host = process.env.TAURI_DEV_HOST ?? '127.0.0.1';
const tauriDebug = Boolean(process.env.TAURI_ENV_DEBUG);
const platform = process.env.TAURI_ENV_PLATFORM;

export default defineConfig({
  plugins: [vue()],
  define: {
    __APP_VERSION__: JSON.stringify(pkg.version),
  },
  resolve: {
    alias: {
      '@': new URL('./src', import.meta.url).pathname,
    },
  },
  clearScreen: false,
  envPrefix: ['VITE_', 'TAURI_'],
  server: {
    host,
    port: 1420,
    strictPort: true,
    hmr: process.env.TAURI_DEV_HOST ? { protocol: 'ws', host, port: 1421 } : undefined,
    watch: { ignored: ['**/src-tauri/**'] },
  },
  build: {
    target: platform === 'windows' ? 'chrome105' : 'safari13',
    minify: tauriDebug ? false : 'esbuild',
    sourcemap: tauriDebug,
  },
  test: {
    environment: 'node',
    include: ['src/**/*.spec.ts', 'tests/**/*.spec.ts'],
  },
});
