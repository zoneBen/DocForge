import type { InfoSchema, TemplateBlock, TemplateColumn, TemplateModel } from '@/api/types';

export type EditableBlock = TemplateBlock & { _id: string };

export const PAGE_SIZES: Record<string, { width: number; height: number; label: string }> = {
  A4: { width: 210, height: 297, label: 'A4 (210×297)' },
  A5: { width: 148, height: 210, label: 'A5 (148×210)' },
  A3: { width: 297, height: 420, label: 'A3 (297×420)' },
  LETTER: { width: 215.9, height: 279.4, label: 'Letter (216×279)' },
  '241X279': { width: 241, height: 279, label: '241×279 针式整张' },
  '241X140': { width: 241, height: 140, label: '241×140 二等分' },
  '241X93': { width: 241, height: 93, label: '241×93 三等分' },
  '381X279': { width: 381, height: 279, label: '381×279 针式整张' },
  '381X140': { width: 381, height: 140, label: '381×140 二等分' },
  '381X93': { width: 381, height: 93, label: '381×93 三等分' },
};

export const DEFAULT_FONT_FAMILY = '"Noto Sans CJK SC", "Source Han Sans SC", "Microsoft YaHei", "PingFang SC", sans-serif';

let idSeq = 1;
export function newBlockId(): string {
  idSeq += 1;
  return `b${Date.now().toString(36)}${idSeq}`;
}

export function blankModel(): TemplateModel {
  return {
    schema_version: 1,
    page: {
      size: 'A4',
      orientation: 'PORTRAIT',
      margin: { top: 18, right: 15, bottom: 18, left: 15 },
      footer_height: 10,
      printer_type: 'STANDARD',
      paper_name: '',
      print_scale: 1,
      print_offset_x: 0,
      print_offset_y: 0,
    },
    theme: {
      font_family: DEFAULT_FONT_FAMILY,
      font_size: 10.5,
      line_height: 1.5,
      color: '#1f2328',
      accent_color: '#1a5fb4',
    },
    blocks: [
      { type: 'header', blocks: [] },
      { type: 'body', blocks: [] },
      { type: 'footer', blocks: [] },
    ],
    layers: [],
  };
}

export function defaultPageNumberFormat(): string {
  return '第 {{page.current}} / {{page.total}} 页';
}

export function blockLabel(type: string): string {
  const map: Record<string, string> = {
    header: '页眉', body: '正文', footer: '页脚', text: '文本', image: '图片', row: '分栏行', column: '分栏',
    spacer: '间距', divider: '分割线', table: '明细表', clauses: '条款', signature: '签章', conditional: '条件区块',
    loop: '循环区块', page_break: '分页', watermark: '水印', page_number: '页码', barcode: '条形码', qrcode: '二维码',
  };
  return map[type] || type;
}

export function createBlock(type: string): EditableBlock {
  const base: Record<string, unknown> = { type };
  switch (type) {
    case 'header':
    case 'footer':
      base.blocks = [];
      break;
    case 'text':
      base.content = '请输入文本 {{document.doc_no}}';
      base.style = { font_size: 10.5 };
      break;
    case 'image':
      Object.assign(base, { source: 'company.logo', width: 30, height: 30, fit: 'contain' });
      break;
    case 'row':
      Object.assign(base, {
        gap: 3,
        columns: [
          { width: '50%', blocks: [{ type: 'text', content: '左栏文本', _id: newBlockId() }] },
          { width: '50%', blocks: [{ type: 'text', content: '右栏文本', _id: newBlockId() }] },
        ],
      });
      break;
    case 'column':
      Object.assign(base, { width: '50%', blocks: [{ type: 'text', content: '分栏内容', _id: newBlockId() }] });
      break;
    case 'table':
      Object.assign(base, {
        source: 'document.lines',
        header_repeat: true,
        columns: [
          { field: 'line_no', title: '序号', width: '6%', align: 'center' },
          { field: 'product_name', title: '商品名称', width: '26%' },
          { field: 'spec', title: '规格', width: '14%' },
          { field: 'quantity', title: '数量', width: '9%', align: 'right' },
          { field: 'unit_name', title: '单位', width: '7%', align: 'center' },
          { field: 'unit_price', title: '单价', width: '11%', align: 'right', format: 'money' },
          { field: 'amount', title: '金额', width: '13%', align: 'right', format: 'money' },
          { field: 'remark', title: '备注', width: '14%' },
        ],
      });
      break;
    case 'clauses':
      Object.assign(base, { title: '条款', numbered: true, bullet: 'cn', font_size: 9.5, line_height: 1.5 });
      break;
    case 'divider':
      Object.assign(base, { thickness: 0.5, color: '#1f2328' });
      break;
    case 'spacer':
      base.height = 4;
      break;
    case 'signature':
      Object.assign(base, {
        height: 40,
        left: { label: '甲方（盖章）：' },
        right: { label: '乙方（盖章）：{{company.name}}' },
      });
      break;
    case 'page_number':
      base.format = defaultPageNumberFormat();
      break;
    case 'watermark':
      Object.assign(base, { text: '样张', opacity: 0.08, angle: -30 });
      break;
    case 'page_break':
      break;
    case 'barcode':
      Object.assign(base, { content: '{{document.doc_no}}', barcode_type: 'CODE128', width: 50, height: 15, show_text: true });
      break;
    case 'qrcode':
      Object.assign(base, { content: '{{document.doc_no}}', width: 25, height: 25 });
      break;
    case 'conditional':
      Object.assign(base, {
        condition: 'document.remark',
        then: [{ type: 'text', content: '备注：{{document.remark}}', _id: newBlockId() }],
        else: [],
      });
      break;
    case 'loop':
      Object.assign(base, {
        source: 'document.lines',
        item_name: 'item',
        blocks: [{ type: 'text', content: '{{item.line_no}}. {{item.product_name}} × {{item.quantity}}', _id: newBlockId() }],
      });
      break;
    default:
      break;
  }
  return { ...(base as unknown as TemplateBlock), _id: newBlockId() };
}

/** Recursively stamps transient _id properties onto every block. */
export function assignIds(blocks: TemplateBlock[]): EditableBlock[] {
  for (const b of blocks) {
    const editable = b as EditableBlock;
    if (!editable._id) editable._id = newBlockId();
    if (Array.isArray(b.blocks)) assignIds(b.blocks);
    if (Array.isArray(b.then)) assignIds(b.then);
    if (Array.isArray(b.else)) assignIds(b.else);
    if (Array.isArray(b.columns)) {
      for (const col of b.columns) {
        if (Array.isArray(col.blocks)) assignIds(col.blocks);
      }
    }
  }
  return blocks as EditableBlock[];
}

/** Serializes the model for saving, dropping transient _id keys. */
export function serializeModel(model: TemplateModel): TemplateModel {
  return JSON.parse(JSON.stringify(model, (key, value) => (key === '_id' ? undefined : value))) as TemplateModel;
}

export interface NodeRef {
  block: EditableBlock;
  list: EditableBlock[];
  index: number;
  parent: EditableBlock | null;
  parentList: EditableBlock[] | null;
  parentIndex: number;
}

interface WalkState {
  parent: EditableBlock | null;
  parentList: EditableBlock[] | null;
  parentIndex: number;
}

export function childLists(block: TemplateBlock): TemplateBlock[][] {
  const lists: TemplateBlock[][] = [];
  if (block.type === 'row') {
    for (const col of block.columns || []) {
      if (!Array.isArray(col.blocks)) col.blocks = [];
      lists.push(col.blocks);
    }
    return lists;
  }
  if (block.type === 'conditional') {
    if (!Array.isArray(block.then)) block.then = [];
    if (!Array.isArray(block.else)) block.else = [];
    lists.push(block.then, block.else);
    return lists;
  }
  if (block.type === 'loop' || block.type === 'header' || block.type === 'body' || block.type === 'footer' || block.type === 'column') {
    if (!Array.isArray(block.blocks)) block.blocks = [];
    lists.push(block.blocks);
  }
  return lists;
}

export function findNode(model: TemplateModel, id: string): NodeRef | null {
  let found: NodeRef | null = null;
  const walk = (list: EditableBlock[], state: WalkState): void => {
    for (let i = 0; i < list.length && !found; i += 1) {
      const block = list[i];
      if (block._id === id) {
        found = { block, list, index: i, parent: state.parent, parentList: state.parentList, parentIndex: state.parentIndex };
        return;
      }
      const nextState: WalkState = { parent: block, parentList: list, parentIndex: i };
      if (block.type === 'row') {
        for (const col of block.columns || []) {
          if (col.blocks) walk(col.blocks as EditableBlock[], nextState);
          if (found) return;
        }
      } else if (block.type === 'conditional') {
        if (block.then) walk(block.then as EditableBlock[], nextState);
        if (block.else) walk(block.else as EditableBlock[], nextState);
      } else if (block.blocks) {
        walk(block.blocks as EditableBlock[], nextState);
      }
    }
  };
  walk(model.blocks as EditableBlock[], { parent: null, parentList: null, parentIndex: -1 });
  return found;
}

/** Returns the list where a new block should be appended for the current selection. */
export function appendTarget(model: TemplateModel, selectedId: string | null): EditableBlock[] | null {
  if (!selectedId) {
    const body = (model.blocks as EditableBlock[]).find((b) => b.type === 'body');
    if (!body) return null;
    if (!Array.isArray(body.blocks)) body.blocks = [];
    return body.blocks as EditableBlock[];
  }
  const node = findNode(model, selectedId);
  if (!node) return appendTarget(model, null);
  const lists = childLists(node.block);
  if (lists.length > 0) {
    const target = lists[0] as EditableBlock[];
    return target;
  }
  return node.list;
}

export function insertAfterSelection(model: TemplateModel, selectedId: string | null, block: EditableBlock): void {
  const target = appendTarget(model, selectedId);
  if (target) {
    target.push(block);
  }
}

export function removeNode(model: TemplateModel, id: string): void {
  const node = findNode(model, id);
  if (!node) return;
  node.list.splice(node.index, 1);
}

export function moveNode(model: TemplateModel, id: string, delta: number): void {
  const node = findNode(model, id);
  if (!node) return;
  const target = node.index + delta;
  if (target < 0 || target >= node.list.length) return;
  const [item] = node.list.splice(node.index, 1);
  node.list.splice(target, 0, item);
}

export function duplicateNode(model: TemplateModel, id: string): EditableBlock | null {
  const node = findNode(model, id);
  if (!node) return null;
  const clone = JSON.parse(JSON.stringify(node.block, (k, v) => (k === '_id' ? undefined : v))) as TemplateBlock;
  const editable = assignIds([clone])[0];
  node.list.splice(node.index + 1, 0, editable);
  return editable;
}

export function defaultColumn(): TemplateColumn {
  return { width: '50%', blocks: [createBlock('text')] };
}

export function paperDimsMM(model: TemplateModel): { w: number; h: number } {
  const base = PAGE_SIZES[model.page.size] || PAGE_SIZES.A4;
  let w = base.width;
  let h = base.height;
  const form = model.page.size.startsWith('241X') || model.page.size.startsWith('381X');
  if (model.page.orientation === 'LANDSCAPE' && !form) {
    [w, h] = [h, w];
  }
  return { w, h };
}


// ---- schema-driven default template ----

const PARTNER_FIELD_TEXT: Record<string, { label: string; varPath: string }> = {
  name: { label: '客户名称', varPath: 'partner.name' },
  short_name: { label: '客户简称', varPath: 'partner.short_name' },
  code: { label: '客户编码', varPath: 'partner.code' },
  contact: { label: '联系人', varPath: 'partner.contact' },
  phone: { label: '联系电话', varPath: 'partner.phone' },
  email: { label: '邮箱', varPath: 'partner.email' },
  address: { label: '地址', varPath: 'partner.address' },
  tax_no: { label: '税号', varPath: 'partner.tax_no' },
  bank_name: { label: '开户行', varPath: 'partner.bank_name' },
  bank_account: { label: '银行账号', varPath: 'partner.bank_account' },
};

const LINE_COLUMN_DEFS: Record<string, { title: string; width: string; align?: string; format?: string }> = {
  line_no: { title: '序号', width: '6%', align: 'center' },
  product_code: { title: '商品编码', width: '12%' },
  product_name: { title: '商品名称', width: '24%' },
  spec: { title: '规格', width: '14%' },
  unit_name: { title: '单位', width: '7%', align: 'center' },
  quantity: { title: '数量', width: '9%', align: 'right' },
  unit_price: { title: '单价', width: '11%', align: 'right', format: 'money' },
  amount: { title: '金额', width: '13%', align: 'right', format: 'money' },
  remark: { title: '备注', width: '14%' },
};

function schemaText(content: string, fontSize = 0, bold = false, align = ''): TemplateBlock {
  return { type: 'text', content, style: { font_size: fontSize || undefined, bold: bold || undefined, align: align || undefined } };
}

/**
 * Generates a default A4 template that only references the variables declared
 * by the document type's information schema (the unified "create → choose
 * information → template design" workflow).
 */
export function generateTemplateFromSchema(schema: InfoSchema, _docTypeName = ''): TemplateModel {
  const model = blankModel();
  model.page.margin = { top: 16, right: 14, bottom: 16, left: 14 };
  model.page.footer_height = 10;
  model.page.printer_type = 'STANDARD';

  const header: TemplateBlock = {
    type: 'header',
    blocks: [
      schemaText('{{company.name}}', 15, true),
      schemaText('地址：{{company.address}}　电话：{{company.phone}}　税号：{{company.tax_no}}', 9),
      { type: 'divider', thickness: 1, color: '#1f2328' },
    ],
  };

  const body: TemplateBlock[] = [
    schemaText('{{document.title}}', 18, true, 'center'),
    schemaText('编号：{{document.doc_no}}　　日期：{{document.doc_date | date}}', 10),
  ];

  // 客户信息（按勾选字段成对输出）
  const pairs: { label: string; varPath: string }[] = [];
  for (const key of schema.customer_fields) {
    const def = PARTNER_FIELD_TEXT[key];
    if (def) pairs.push(def);
  }
  if (schema.customer_employee) {
    pairs.push({ label: '对方联系人', varPath: 'partner.contact' });
    pairs.push({ label: '联系人角色', varPath: 'partner.contact_role' });
    pairs.push({ label: '联系电话', varPath: 'partner.phone' });
  }
  if (pairs.length > 0) {
    body.push({ type: 'spacer', height: 4 });
    body.push(schemaText('客户信息', 11, true));
    const seen = new Set<string>();
    const unique = pairs.filter((p) => {
      if (seen.has(p.varPath)) return false;
      seen.add(p.varPath);
      return true;
    });
    for (let i = 0; i < unique.length; i += 2) {
      const left = unique[i];
      const right = unique[i + 1];
      const content = right
        ? `${left.label}：{{${left.varPath} | default("-")}}　　${right.label}：{{${right.varPath} | default("-")}}`
        : `${left.label}：{{${left.varPath} | default("-")}}`;
      body.push(schemaText(content, 10));
    }
  }

  if (schema.employee) {
    body.push({ type: 'spacer', height: 2 });
    body.push(schemaText('经手员工：{{employee.name | default("-")}}（{{employee.role | default("-")}}）　电话：{{employee.phone | default("-")}}', 10));
  }

  if (schema.items && schema.item_columns.length > 0) {
    const columns: TemplateColumn[] = [];
    for (const key of schema.item_columns) {
      const def = LINE_COLUMN_DEFS[key];
      if (!def) continue;
      columns.push({ field: key, title: def.title, width: def.width, align: def.align, format: def.format });
    }
    if (columns.length > 0) {
      body.push({ type: 'spacer', height: 4 });
      body.push({ type: 'table', source: 'document.lines', header_repeat: true, columns });
      body.push({ type: 'spacer', height: 2 });
      body.push({
        type: 'row',
        columns: [
          { width: '70%', blocks: [schemaText('合计金额（大写）：{{document.total_amount | amount_cn}}', 10.5, true)] },
          { width: '30%', blocks: [schemaText('￥{{document.total_amount | money}}', 11, true, 'right')] },
        ],
      });
      body.push(schemaText('合计数量：{{document.total_qty}}', 10));
    }
  }

  if (schema.remark) {
    body.push({ type: 'conditional', condition: 'document.remark', then: [schemaText('备注：{{document.remark}}', 10)] });
  }
  if (schema.clauses) {
    body.push({ type: 'spacer', height: 6 });
    body.push({ type: 'clauses', title: '条款', numbered: true, bullet: 'cn', font_size: 9.5, line_height: 1.5 });
  }
  body.push({ type: 'spacer', height: 10 });
  body.push({
    type: 'signature',
    height: 60,
    left: { label: '甲方（盖章）：' },
    right: { label: '乙方（盖章）：{{company.name}}' },
  });

  const footer: TemplateBlock = {
    type: 'footer',
    blocks: [{ type: 'page_number', format: '第 {{page.current}} / {{page.total}} 页' }],
  };
  model.blocks = [header, { type: 'body', blocks: body }, footer];
  return model;
}
