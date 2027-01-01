export function formatMoney(value: string | number | null | undefined, digits = 2): string {
  if (value === null || value === undefined || value === '') return (0).toFixed(digits);
  const num = typeof value === 'number' ? value : Number(value);
  if (!Number.isFinite(num)) return String(value);
  const fixed = num.toFixed(digits);
  const [intPart, frac] = fixed.split('.');
  const neg = intPart.startsWith('-');
  const digitsOnly = neg ? intPart.slice(1) : intPart;
  const grouped = digitsOnly.replace(/\B(?=(\d{3})+(?!\d))/g, ',');
  return `${neg ? '-' : ''}${grouped}${frac !== undefined ? `.${frac}` : ''}`;
}

export function formatQty(value: string | number | null | undefined): string {
  if (value === null || value === undefined || value === '') return '0';
  const s = String(value);
  if (!s.includes('.')) return s;
  return s.replace(/\.?0+$/, '') || '0';
}

export function formatDateTime(iso: string | null | undefined): string {
  if (!iso) return '-';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function formatDate(iso: string | null | undefined): string {
  if (!iso) return '-';
  if (/^\d{4}-\d{2}-\d{2}/.test(iso)) return iso.slice(0, 10);
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export function todayString(): string {
  const d = new Date();
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export function statusLabel(status: string): string {
  switch (status) {
    case 'DRAFT':
      return '草稿';
    case 'CONFIRMED':
      return '已确认';
    case 'VOID':
      return '已作废';
    default:
      return status;
  }
}

export function statusColor(status: string): string {
  switch (status) {
    case 'DRAFT':
      return 'blue';
    case 'CONFIRMED':
      return 'green';
    case 'VOID':
      return 'default';
    default:
      return 'default';
  }
}

export function templateStatusLabel(status: string): string {
  switch (status) {
    case 'DRAFT':
      return '草稿';
    case 'ACTIVE':
      return '已发布';
    case 'INACTIVE':
      return '已停用';
    default:
      return status;
  }
}

export function templateStatusColor(status: string): string {
  switch (status) {
    case 'ACTIVE':
      return 'green';
    case 'DRAFT':
      return 'orange';
    case 'INACTIVE':
      return 'default';
    default:
      return 'default';
  }
}

export function roleLabel(role: string): string {
  switch (role) {
    case 'ADMIN':
      return '管理员';
    case 'CLERK':
      return '制单员';
    case 'VIEWER':
      return '只读';
    default:
      return role;
  }
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB'];
  let v = bytes;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i += 1;
  }
  return `${v.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

export function pageSizeLabel(size: string): string {
  return size.replace('X', '×');
}
