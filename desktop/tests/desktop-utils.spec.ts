import { describe, expect, it } from 'vitest';
import { formatBytes, formatMoney, formatQty, roleLabel, statusLabel } from '../src/utils/format';
import { amountCN } from '../src/utils/rmb';
import {
  appendTarget,
  blankModel,
  createBlock,
  duplicateNode,
  findNode,
  moveNode,
  removeNode,
  serializeModel,
  assignIds,
  type EditableBlock,
} from '../src/features/templates/templateDefaults';

describe('format utils', () => {
  it('formats money with thousands separators', () => {
    expect(formatMoney('1234.5')).toBe('1,234.50');
    expect(formatMoney(0)).toBe('0.00');
    expect(formatMoney('-1234.567')).toBe('-1,234.57');
    expect(formatMoney(null)).toBe('0.00');
    expect(formatMoney('1000000')).toBe('1,000,000.00');
  });

  it('trims trailing zeros on quantities', () => {
    expect(formatQty('2.0000')).toBe('2');
    expect(formatQty('2.5000')).toBe('2.5');
    expect(formatQty('0.0000')).toBe('0');
    expect(formatQty('10')).toBe('10');
  });

  it('formats bytes and labels', () => {
    expect(formatBytes(512)).toBe('512 B');
    expect(formatBytes(2048)).toBe('2.0 KB');
    expect(statusLabel('DRAFT')).toBe('草稿');
    expect(statusLabel('CONFIRMED')).toBe('已确认');
    expect(statusLabel('VOID')).toBe('已作废');
    expect(roleLabel('ADMIN')).toBe('管理员');
    expect(roleLabel('VIEWER')).toBe('只读');
  });
});

describe('amountCN', () => {
  const cases: [string | number, string][] = [
    [0, '零元整'],
    [0.01, '壹分'],
    [0.1, '壹角整'],
    [0.15, '壹角伍分'],
    [1, '壹元整'],
    [10, '壹拾元整'],
    [100.5, '壹佰元伍角整'],
    [1234.5, '壹仟贰佰叁拾肆元伍角整'],
    [10001, '壹万零壹元整'],
    [100000001, '壹亿零壹元整'],
    [123456789.12, '壹亿贰仟叁佰肆拾伍万陆仟柒佰捌拾玖元壹角贰分'],
    [-123.45, '负壹佰贰拾叁元肆角伍分'],
    ['0.999', '壹元整'],
  ];
  it.each(cases)('converts %s', (input, expected) => {
    expect(amountCN(input)).toBe(expected);
  });
});

describe('template model helpers', () => {
  function sampleModel() {
    const m = blankModel();
    m.blocks = assignIds(m.blocks);
    return m;
  }

  it('creates blank model with three containers', () => {
    const m = blankModel();
    expect(m.schema_version).toBe(1);
    expect(m.blocks.map((b) => b.type)).toEqual(['header', 'body', 'footer']);
    expect(m.page.size).toBe('A4');
  });

  it('appends blocks into the body by default and into selected containers', () => {
    const m = sampleModel();
    const body = m.blocks.find((b) => b.type === 'body') as EditableBlock;
    appendTarget(m, null)?.push(createBlock('text'));
    expect(body.blocks?.length).toBe(1);
    const row = createBlock('row');
    appendTarget(m, body._id)?.push(row);
    // selecting the row appends into its first column
    appendTarget(m, row._id)?.push(createBlock('spacer'));
    const rowNode = findNode(m, row._id);
    expect(rowNode?.block.columns?.[0].blocks?.length).toBe(2);
  });

  it('moves, duplicates and removes nodes', () => {
    const m = sampleModel();
    const body = m.blocks.find((b) => b.type === 'body') as EditableBlock;
    const a = createBlock('text');
    const b = createBlock('divider');
    body.blocks = [a, b];
    m.blocks = assignIds(m.blocks);
    const aId = (body.blocks[0] as EditableBlock)._id;
    const bId = (body.blocks[1] as EditableBlock)._id;
    moveNode(m, aId, 1);
    expect((body.blocks[0] as EditableBlock)._id).toBe(bId);
    const copy = duplicateNode(m, bId);
    expect(copy).not.toBeNull();
    expect(body.blocks.length).toBe(3);
    expect((body.blocks[1] as EditableBlock)._id).not.toBe(bId);
    removeNode(m, bId);
    expect(body.blocks.length).toBe(2);
    expect(findNode(m, bId)).toBeNull();
  });

  it('marks blocks with transient ids that are stripped on serialize', () => {
    const m = sampleModel();
    const body = m.blocks.find((b) => b.type === 'body') as EditableBlock;
    body.blocks = [createBlock('conditional')];
    m.blocks = assignIds(m.blocks);
    const serialized = JSON.stringify(serializeModel(m));
    expect(serialized.includes('_id')).toBe(false);
    expect(JSON.stringify(m).includes('_id')).toBe(true);
  });
});
