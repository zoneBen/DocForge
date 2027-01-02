/**
 * Transport layer: routes every request through the Tauri (Rust) backend so
 * tokens never live in the WebView, and falls back to fetch when running in a
 * plain browser during development (`pnpm dev`).
 */

export interface TransportError {
  code: string;
  message: string;
  traceId?: string | null;
  status?: number | null;
  retryable?: boolean;
  fieldErrors?: { field: string; message: string }[] | null;
}

export interface LoginOutcome {
  accessToken: string;
  expiresIn: number;
  user: { id: string; username: string; display_name: string; role: string; must_change_password: boolean };
}

export interface AuthStatusOutcome {
  authenticated: boolean;
  serverUrl: string | null;
}

export interface DownloadOutcome {
  base64: string;
  contentType: string;
}

export interface PrinterInfo {
  name: string;
  isDefault: boolean;
}

export interface PaperForm {
  name: string;
  widthMm: number;
  heightMm: number;
}

export function isTauriRuntime(): boolean {
  return typeof window !== 'undefined' && ('__TAURI_INTERNALS__' in window || '__TAURI__' in window);
}

type InvokeFn = (cmd: string, args?: Record<string, unknown>) => Promise<unknown>;

let invokePromise: Promise<InvokeFn> | null = null;
async function getInvoke(): Promise<InvokeFn> {
  if (!invokePromise) {
    invokePromise = import('@tauri-apps/api/core').then((m) => m.invoke as InvokeFn);
  }
  return invokePromise;
}

async function tauriInvoke<T>(cmd: string, args?: Record<string, unknown>): Promise<T> {
  const invoke = await getInvoke();
  try {
    return (await invoke(cmd, args)) as T;
  } catch (err) {
    throw normalizeInvokeError(err);
  }
}

function normalizeInvokeError(err: unknown): TransportError {
  if (err && typeof err === 'object') {
    const e = err as Record<string, unknown>;
    if (typeof e.code === 'string' || typeof e.message === 'string') {
      return {
        code: typeof e.code === 'string' ? e.code : 'REQUEST_FAILED',
        message: typeof e.message === 'string' ? e.message : '请求失败',
        traceId: typeof e.traceId === 'string' ? e.traceId : null,
        status: typeof e.status === 'number' ? e.status : null,
        retryable: Boolean(e.retryable),
        fieldErrors: Array.isArray(e.fieldErrors) ? (e.fieldErrors as { field: string; message: string }[]) : null,
      };
    }
  }
  return { code: 'REQUEST_FAILED', message: typeof err === 'string' ? err : '请求失败' };
}

// ---- Browser fallback ----

const BROWSER_SERVER_KEY = 'docforge.serverUrl';
const BROWSER_REFRESH_KEY = 'docforge.refreshToken';

interface BrowserState {
  serverUrl: string;
  accessToken: string | null;
  refreshToken: string | null;
}

const browserState: BrowserState = {
  serverUrl: (typeof localStorage !== 'undefined' && localStorage.getItem(BROWSER_SERVER_KEY)) || import.meta.env.VITE_API_BASE_URL || 'http://127.0.0.1:8090',
  accessToken: null,
  refreshToken: (typeof sessionStorage !== 'undefined' && sessionStorage.getItem(BROWSER_REFRESH_KEY)) || null,
};

export function normalizeServerUrlInput(raw: string): string {
  let v = raw.trim();
  if (!v) return '';
  if (!/^https?:\/\//i.test(v)) v = `http://${v}`;
  v = v.replace(/\/+$/, '');
  v = v.replace(/\/api\/v1$/i, '');
  return v;
}

function browserBase(): string {
  return browserState.serverUrl;
}

async function browserParseError(status: number, resp: Response): Promise<TransportError> {
  try {
    const data = (await resp.json()) as Record<string, unknown>;
    if (data && (typeof data.code === 'string' || typeof data.message === 'string')) {
      return {
        code: typeof data.code === 'string' ? data.code : 'REQUEST_FAILED',
        message: typeof data.message === 'string' ? data.message : '请求失败',
        traceId: typeof data.trace_id === 'string' ? data.trace_id : null,
        status,
        retryable: status === 429 || status >= 500,
        fieldErrors: Array.isArray(data.field_errors) ? (data.field_errors as { field: string; message: string }[]) : null,
      };
    }
  } catch {
    // fall through
  }
  return { code: 'REQUEST_FAILED', message: `请求失败（HTTP ${status}）`, status };
}

function buildQuery(query?: string): string {
  if (!query) return '';
  const q = query.trim().replace(/^\?/, '');
  return q ? `?${q}` : '';
}

async function browserRequest<T>(method: string, path: string, body?: unknown, query?: string): Promise<T> {
  const url = `${browserBase()}${path}${buildQuery(query)}`;
  const doFetch = async (): Promise<Response> =>
    fetch(url, {
      method,
      headers: {
        'Content-Type': 'application/json',
        ...(browserState.accessToken ? { Authorization: `Bearer ${browserState.accessToken}` } : {}),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  let resp = await doFetch();
  if (resp.status === 401 && browserState.refreshToken && !path.startsWith('/api/v1/auth/')) {
    const refreshed = await browserRefresh(true);
    if (refreshed) resp = await doFetch();
  }
  if (!resp.ok) throw await browserParseError(resp.status, resp);
  if (resp.status === 204) return undefined as T;
  const text = await resp.text();
  return (text ? JSON.parse(text) : undefined) as T;
}

async function browserRefresh(force: boolean): Promise<string | null> {
  if (!force && browserState.accessToken) return browserState.accessToken;
  if (!browserState.refreshToken) return null;
  const url = `${browserBase()}/api/v1/auth/refresh`;
  const resp = await fetch(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ refresh_token: browserState.refreshToken, device_name: 'DocForge Web' }),
  });
  if (!resp.ok) {
    browserState.accessToken = null;
    browserState.refreshToken = null;
    sessionStorage.removeItem(BROWSER_REFRESH_KEY);
    return null;
  }
  const data = (await resp.json()) as { access_token: string; refresh_token?: string };
  browserState.accessToken = data.access_token;
  if (data.refresh_token) {
    browserState.refreshToken = data.refresh_token;
    sessionStorage.setItem(BROWSER_REFRESH_KEY, data.refresh_token);
  }
  return browserState.accessToken;
}

function arrayBufferToBase64(buffer: ArrayBuffer): string {
  const bytes = new Uint8Array(buffer);
  let binary = '';
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
  }
  return btoa(binary);
}

async function browserDownload(path: string, body?: unknown): Promise<DownloadOutcome> {
  const doFetch = async (): Promise<Response> =>
    fetch(`${browserBase()}${path}`, {
      method: body === undefined ? 'GET' : 'POST',
      headers: {
        Accept: 'application/pdf',
        ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
        ...(browserState.accessToken ? { Authorization: `Bearer ${browserState.accessToken}` } : {}),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  let resp = await doFetch();
  if (resp.status === 401 && browserState.refreshToken) {
    if (await browserRefresh(true)) resp = await doFetch();
  }
  if (!resp.ok) throw await browserParseError(resp.status, resp);
  const contentType = resp.headers.get('Content-Type') ?? 'application/octet-stream';
  const buffer = await resp.arrayBuffer();
  return { base64: arrayBufferToBase64(buffer), contentType };
}

async function browserUpload(path: string, kind: string, fileName: string, mime: string, base64Data: string): Promise<unknown> {
  const binary = atob(base64Data);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
  const form = new FormData();
  form.append('file', new Blob([bytes], { type: mime || 'application/octet-stream' }), fileName);
  form.append('kind', kind);
  const doFetch = async (): Promise<Response> =>
    fetch(`${browserBase()}${path}`, {
      method: 'POST',
      headers: browserState.accessToken ? { Authorization: `Bearer ${browserState.accessToken}` } : {},
      body: form,
    });
  let resp = await doFetch();
  if (resp.status === 401 && browserState.refreshToken) {
    if (await browserRefresh(true)) resp = await doFetch();
  }
  if (!resp.ok) throw await browserParseError(resp.status, resp);
  return resp.json();
}

function base64ToBlob(base64: string, mime: string): Blob {
  const binary = atob(base64);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
  return new Blob([bytes], { type: mime });
}

// ---- Public transport API ----

export const transport = {
  isTauri: isTauriRuntime(),

  async authLogin(serverUrl: string, username: string, password: string): Promise<LoginOutcome> {
    if (isTauriRuntime()) {
      return tauriInvoke<LoginOutcome>('auth_login', { serverUrl, username, password });
    }
    browserState.serverUrl = normalizeServerUrlInput(serverUrl);
    localStorage.setItem(BROWSER_SERVER_KEY, browserState.serverUrl);
    const resp = await fetch(`${browserBase()}/api/v1/auth/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username, password, device_name: 'DocForge Web' }),
    });
    if (!resp.ok) throw await browserParseError(resp.status, resp);
    const data = (await resp.json()) as { access_token: string; refresh_token?: string; expires_in: number; user: LoginOutcome['user'] };
    browserState.accessToken = data.access_token;
    if (data.refresh_token) {
      browserState.refreshToken = data.refresh_token;
      sessionStorage.setItem(BROWSER_REFRESH_KEY, data.refresh_token);
    }
    return { accessToken: data.access_token, expiresIn: data.expires_in, user: data.user };
  },

  async authLogout(): Promise<void> {
    if (isTauriRuntime()) {
      await tauriInvoke<void>('auth_logout');
      return;
    }
    const refresh = browserState.refreshToken;
    if (refresh) {
      await fetch(`${browserBase()}/api/v1/auth/logout`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: refresh }),
      }).catch(() => undefined);
    }
    browserState.accessToken = null;
    browserState.refreshToken = null;
    sessionStorage.removeItem(BROWSER_REFRESH_KEY);
  },

  async authRefresh(force = true): Promise<string | null> {
    if (isTauriRuntime()) {
      return tauriInvoke<string>('auth_refresh', { force });
    }
    return browserRefresh(force);
  },

  async authStatus(serverUrl?: string): Promise<AuthStatusOutcome> {
    if (isTauriRuntime()) {
      return tauriInvoke<AuthStatusOutcome>('auth_status', { serverUrl: serverUrl ?? null });
    }
    if (serverUrl) {
      browserState.serverUrl = normalizeServerUrlInput(serverUrl);
      localStorage.setItem(BROWSER_SERVER_KEY, browserState.serverUrl);
    }
    return { authenticated: Boolean(browserState.refreshToken), serverUrl: browserState.serverUrl };
  },

  async request<T>(method: string, path: string, body?: unknown, query?: string): Promise<T> {
    if (isTauriRuntime()) {
      return tauriInvoke<T>('api_request', { method, path, body: body === undefined ? null : body, query: query ?? null });
    }
    return browserRequest<T>(method, path, body, query);
  },

  async download(path: string, body?: unknown): Promise<DownloadOutcome> {
    if (isTauriRuntime()) {
      return tauriInvoke<DownloadOutcome>('api_download', { path, body: body === undefined ? null : body });
    }
    return browserDownload(path, body);
  },

  async upload(path: string, kind: string, fileName: string, mime: string, base64Data: string): Promise<unknown> {
    if (isTauriRuntime()) {
      return tauriInvoke<unknown>('api_upload', { path, kind, fileName, mime, base64Data });
    }
    return browserUpload(path, kind, fileName, mime, base64Data);
  },

  async savePdf(pdfBase64: string, fileName: string): Promise<string | null> {
    if (isTauriRuntime()) {
      return tauriInvoke<string | null>('save_pdf', { pdfBase64, fileName });
    }
    const blob = base64ToBlob(pdfBase64, 'application/pdf');
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = fileName;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 5000);
    return fileName;
  },

  async openPdf(pdfBase64: string, fileName: string): Promise<void> {
    if (isTauriRuntime()) {
      await tauriInvoke<void>('open_pdf', { pdfBase64, fileName });
      return;
    }
    const blob = base64ToBlob(pdfBase64, 'application/pdf');
    window.open(URL.createObjectURL(blob), '_blank');
  },

  async printPdf(pdfBase64: string, fileName: string, printer?: string, paper?: string): Promise<void> {
    if (isTauriRuntime()) {
      await tauriInvoke<void>('print_pdf', {
        pdfBase64,
        fileName,
        printer: printer && printer.trim() ? printer.trim() : null,
        paper: paper && paper.trim() ? paper.trim() : null,
      });
      return;
    }
    throw { code: 'NOT_DESKTOP', message: '直接打印仅在 DocForge 桌面客户端中可用，请使用「另存为 PDF」后打印' } satisfies TransportError;
  },

  async listPrinters(): Promise<PrinterInfo[]> {
    if (isTauriRuntime()) {
      return tauriInvoke<PrinterInfo[]>('list_printers');
    }
    return [];
  },

  async listPapers(printer?: string): Promise<PaperForm[]> {
    if (isTauriRuntime()) {
      return tauriInvoke<PaperForm[]>('list_papers', { printer: printer && printer.trim() ? printer.trim() : null });
    }
    return [];
  },

  async systemInfo(): Promise<{ name: string; version: string; tauriVersion: string; os: string; arch: string; debug: boolean }> {
    if (isTauriRuntime()) {
      return tauriInvoke('system_info');
    }
    return { name: 'DocForge', version: 'dev', tauriVersion: 'web', os: 'browser', arch: 'web', debug: true };
  },
};
