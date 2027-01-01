import { transport, type TransportError } from './transport';

export class ApiError extends Error {
  code: string;
  status: number | null;
  traceId: string | null;
  retryable: boolean;
  fieldErrors: { field: string; message: string }[];

  constructor(err: TransportError) {
    super(err.message || '请求失败');
    this.name = 'ApiError';
    this.code = err.code || 'REQUEST_FAILED';
    this.status = err.status ?? null;
    this.traceId = err.traceId ?? null;
    this.retryable = Boolean(err.retryable);
    this.fieldErrors = err.fieldErrors ?? [];
  }
}

function toApiError(err: unknown): ApiError {
  if (err instanceof ApiError) return err;
  if (err && typeof err === 'object') {
    return new ApiError(err as TransportError);
  }
  return new ApiError({ code: 'REQUEST_FAILED', message: typeof err === 'string' ? err : '请求失败' });
}

export interface RequestOptions {
  body?: unknown;
  query?: Record<string, string | number | boolean | undefined | null>;
}

function buildQuery(query?: RequestOptions['query']): string | undefined {
  if (!query) return undefined;
  const params = new URLSearchParams();
  for (const [k, v] of Object.entries(query)) {
    if (v === undefined || v === null || v === '') continue;
    params.append(k, String(v));
  }
  const s = params.toString();
  return s || undefined;
}

export async function request<T>(method: string, path: string, opts?: RequestOptions): Promise<T> {
  try {
    return await transport.request<T>(method, path, opts?.body, buildQuery(opts?.query));
  } catch (err) {
    throw toApiError(err);
  }
}

export const api = {
  get<T>(path: string, query?: RequestOptions['query']): Promise<T> {
    return request<T>('GET', path, { query });
  },
  post<T>(path: string, body?: unknown, query?: RequestOptions['query']): Promise<T> {
    return request<T>('POST', path, { body: body ?? {}, query });
  },
  put<T>(path: string, body?: unknown): Promise<T> {
    return request<T>('PUT', path, { body: body ?? {} });
  },
  del<T>(path: string, query?: RequestOptions['query']): Promise<T> {
    return request<T>('DELETE', path, { query });
  },
};

export interface PageResult<T> {
  items: T[];
  total: number;
  page: number;
  page_size: number;
}

export async function downloadBinary(path: string, body?: unknown): Promise<{ base64: string; contentType: string }> {
  try {
    return await transport.download(path, body);
  } catch (err) {
    throw toApiError(err);
  }
}

export async function downloadBlob(path: string): Promise<{ blob: Blob; contentType: string }> {
  const { base64, contentType } = await downloadBinary(path);
  const binary = atob(base64);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
  return { blob: new Blob([bytes], { type: contentType }), contentType };
}

export async function uploadImage(
  file: File,
  kind: 'LOGO' | 'SEAL' | 'SIGNATURE' | 'ASSET',
): Promise<{ id: string; file_name: string; mime: string; size_bytes: number }> {
  const base64 = await fileToBase64(file);
  try {
    return (await transport.upload('/api/v1/files', kind, file.name, file.type || 'application/octet-stream', base64)) as {
      id: string;
      file_name: string;
      mime: string;
      size_bytes: number;
    };
  } catch (err) {
    throw toApiError(err);
  }
}

export function fileToBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const result = String(reader.result || '');
      const idx = result.indexOf(',');
      resolve(idx >= 0 ? result.slice(idx + 1) : result);
    };
    reader.onerror = () => reject(new Error('读取文件失败'));
    reader.readAsDataURL(file);
  });
}

export { transport };
