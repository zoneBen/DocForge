import { ApiError } from '@/api/client';

export function describeError(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.fieldErrors.length > 0) {
      return err.fieldErrors.map((f) => f.message).join('；');
    }
    return err.message || '操作失败';
  }
  if (err && typeof err === 'object' && 'message' in err) {
    const m = (err as { message?: unknown }).message;
    if (typeof m === 'string' && m) return m;
  }
  if (typeof err === 'string' && err) return err;
  return '操作失败';
}

export function fieldMessage(err: unknown, field: string): string | undefined {
  if (!(err instanceof ApiError)) return undefined;
  const hit = err.fieldErrors.find((f) => f.field === field || f.field.endsWith(`.${field}`));
  return hit?.message;
}
