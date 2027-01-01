const CN_DIGITS = ['零', '壹', '贰', '叁', '肆', '伍', '陆', '柒', '捌', '玖'];
const CN_UNITS = ['', '拾', '佰', '仟'];
const CN_BIG_UNITS = ['', '万', '亿', '万亿'];

function cnFour(n: number): string {
  let out = '';
  let zeroPending = false;
  for (let i = 0; i < 4; i += 1) {
    const digit = Math.floor(n / Math.pow(10, 3 - i)) % 10;
    if (digit === 0) {
      if (out.length > 0) zeroPending = true;
      continue;
    }
    if (zeroPending) {
      out += '零';
      zeroPending = false;
    }
    out += CN_DIGITS[digit] + CN_UNITS[3 - i];
  }
  return out;
}

function cnInteger(n: number): string {
  if (n === 0) return '零';
  const groups: number[] = [];
  let rest = n;
  while (rest > 0) {
    groups.push(rest % 10000);
    rest = Math.floor(rest / 10000);
  }
  let out = '';
  let needZero = false;
  for (let i = groups.length - 1; i >= 0; i -= 1) {
    const g = groups[i];
    if (g === 0) {
      if (out.length > 0) needZero = true;
      continue;
    }
    if (out.length > 0 && (needZero || g < 1000)) {
      if (!out.endsWith('零')) out += '零';
    }
    out += cnFour(g);
    if (i < CN_BIG_UNITS.length) out += CN_BIG_UNITS[i];
    needZero = false;
  }
  return out;
}

/** Renders an amount as Chinese RMB uppercase (e.g. 1234.50 -> 壹仟贰佰叁拾肆元伍角整). */
export function amountCN(value: string | number): string {
  const num = typeof value === 'number' ? value : Number(value);
  if (!Number.isFinite(num)) return '零元整';
  let centsTotal = Math.round(num * 100);
  let negative = false;
  if (centsTotal < 0) {
    negative = true;
    centsTotal = -centsTotal;
  }
  const intPart = Math.floor(centsTotal / 100);
  const cents = centsTotal % 100;
  const jiao = Math.floor(cents / 10);
  const fen = cents % 10;

  let out: string;
  if (cents === 0) {
    out = intPart === 0 ? '零元整' : `${cnInteger(intPart)}元整`;
  } else if (intPart > 0) {
    out = `${cnInteger(intPart)}元`;
    if (jiao === 0) {
      out += `零${CN_DIGITS[fen]}分`;
    } else {
      out += `${CN_DIGITS[jiao]}角`;
      out += fen > 0 ? `${CN_DIGITS[fen]}分` : '整';
    }
  } else if (jiao > 0) {
    out = `${CN_DIGITS[jiao]}角`;
    out += fen > 0 ? `${CN_DIGITS[fen]}分` : '整';
  } else {
    out = `${CN_DIGITS[fen]}分`;
  }
  if (negative && out !== '零元整') out = `负${out}`;
  return out;
}
