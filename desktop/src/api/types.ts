export interface UserDTO {
  id: string;
  username: string;
  display_name: string;
  role: 'ADMIN' | 'CLERK' | 'VIEWER' | string;
  enabled: boolean;
  must_change_password: boolean;
  last_login_at?: string;
  created_at: string;
}

export interface MeDTO {
  user: UserDTO;
  permissions: string[];
  server_version: string;
}

export interface CustomerDTO {
  id: string;
  code: string;
  name: string;
  short_name: string;
  contact: string;
  phone: string;
  email: string;
  address: string;
  tax_no: string;
  bank_name: string;
  bank_account: string;
  remark: string;
  enabled: boolean;
  doc_count: number;
  created_at: string;
  updated_at: string;
}

export interface ProductDTO {
  id: string;
  code: string;
  name: string;
  spec: string;
  unit: string;
  barcode: string;
  category: string;
  remark: string;
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface PriceMemoryDTO {
  id: string;
  customer_id: string;
  customer_code: string;
  customer_name: string;
  product_id: string;
  product_code: string;
  product_name: string;
  product_spec: string;
  product_unit: string;
  last_unit_price: string;
  last_remark: string;
  last_doc_id: string;
  last_doc_no: string;
  last_used_at: string;
  updated_by_name: string;
}

export interface MemoryResolve {
  found: boolean;
  price?: string;
  remark?: string;
  last_used_at?: string;
  last_doc_id?: string;
}

export interface MemoryBatchItem {
  product_id: string;
  found: boolean;
  price?: string;
  remark?: string;
  last_used_at?: string;
}

export interface NumberRule {
  prefix: string;
  date_format: string;
  width: number;
  reset: 'NEVER' | 'YEAR' | 'MONTH' | string;
}

export interface CustomFieldDef {
  key: string;
  label: string;
  type: 'text' | 'textarea' | 'number' | 'date' | 'select' | 'checkbox' | string;
  required?: boolean;
  default?: string;
  options?: string[];
}

export interface InfoSchema {
  customer_fields: string[];
  employee: boolean;
  customer_employee: boolean;
  items: boolean;
  item_columns: string[];
  clauses: boolean;
  remark: boolean;
}

export interface FieldOption {
  key: string;
  label: string;
}

export interface EmployeeDTO {
  id: string;
  code: string;
  name: string;
  role: string;
  phone: string;
  remark: string;
  enabled: boolean;
  sort_no: number;
  created_at: string;
  updated_at: string;
}

export interface CustomerEmployeeDTO {
  id: string;
  customer_id: string;
  name: string;
  role: string;
  phone: string;
  email: string;
  remark: string;
  is_primary: boolean;
  enabled: boolean;
  sort_no: number;
  created_at: string;
  updated_at: string;
}

export interface DocTypeDTO {
  id: string;
  code: string;
  name: string;
  builtin: boolean;
  enabled: boolean;
  number_rule: NumberRule;
  custom_fields: CustomFieldDef[];
  schema: InfoSchema;
  sort_no: number;
  created_at: string;
  updated_at: string;
}

export interface DocumentLineDTO {
  line_no: number;
  product_id?: string;
  product_code: string;
  product_name: string;
  spec: string;
  unit_name: string;
  quantity: string;
  unit_price: string;
  amount: string;
  remark: string;
}

export interface DocumentClauseDTO {
  clause_id?: string;
  seq_no: number;
  title: string;
  content: string;
}

export interface DocumentDTO {
  id: string;
  doc_no: string;
  doc_type_id: string;
  doc_type_code: string;
  doc_type_name: string;
  customer_id: string;
  template_id: string;
  template_version: number;
  status: 'DRAFT' | 'CONFIRMED' | 'VOID' | string;
  title: string;
  doc_date: string;
  customer_code: string;
  customer_name: string;
  customer_short_name: string;
  customer_contact: string;
  customer_phone: string;
  customer_email: string;
  customer_address: string;
  customer_tax_no: string;
  customer_bank_name: string;
  customer_bank_account: string;
  customer_contact_role: string;
  customer_employee_id: string;
  employee_id: string;
  employee_name: string;
  employee_role: string;
  employee_phone: string;
  total_qty: string;
  total_amount: string;
  total_amount_cn: string;
  remark: string;
  custom_fields: Record<string, string>;
  lines?: DocumentLineDTO[];
  clauses?: DocumentClauseDTO[];
  confirmed_at?: string;
  confirmed_by?: string;
  confirmed_by_name?: string;
  voided_at?: string;
  voided_by?: string;
  voided_by_name?: string;
  void_reason?: string;
  created_by?: string;
  created_by_name?: string;
  created_at: string;
  updated_at: string;
  row_version: number;
  editable: boolean;
}

export interface CustomerSnapshot {
  code: string;
  name: string;
  short_name: string;
  contact: string;
  phone: string;
  email: string;
  address: string;
  tax_no: string;
  bank_name: string;
  bank_account: string;
}

export interface CustomerDefaults {
  template_id: string;
  template_version: number;
  clauses: DocumentClauseDTO[];
  customer_snapshot: CustomerSnapshot;
  customer_employees: CustomerEmployeeDTO[];
}

export interface ClauseDTO {
  id: string;
  code: string;
  category: string;
  title: string;
  content: string;
  enabled: boolean;
  sort_no: number;
  created_at: string;
  updated_at: string;
}

export interface ClauseBindingItem {
  clause_id: string;
  code: string;
  category: string;
  title: string;
  content: string;
  enabled: boolean;
  seq_no: number;
}

export interface ClauseBindingDTO {
  doc_type_id: string;
  customer_id: string;
  items: ClauseBindingItem[];
  inherited: boolean;
  effective_items: ClauseBindingItem[];
}

export interface TemplateLayer {
  id?: string;
  type: 'seal' | 'image' | 'barcode' | 'qrcode' | string;
  page?: string;
  x: number;
  y: number;
  width?: number;
  height?: number;
  content?: string;
  source?: string;
  barcode_type?: string;
  show_text?: boolean;
  opacity?: number;
  rotation?: number;
}

export interface TextStyle {
  font_size?: number;
  bold?: boolean;
  italic?: boolean;
  align?: string;
  color?: string;
}

export interface TemplateColumn {
  width?: string;
  blocks?: TemplateBlock[];
  field?: string;
  title?: string;
  align?: string;
  format?: string;
}

export interface TemplateBlock {
  type: string;
  content?: string;
  style?: TextStyle;
  text?: string;
  format?: string;
  source?: string;
  width?: number | string;
  height?: number;
  fit?: string;
  columns?: TemplateColumn[];
  gap?: number;
  align?: string;
  blocks?: TemplateBlock[];
  color?: string;
  thickness?: number;
  header_repeat?: boolean;
  row_height?: number;
  left?: { label?: string; image?: string };
  right?: { label?: string; image?: string };
  opacity?: number;
  angle?: number;
  barcode_type?: string;
  show_text?: boolean;
  title?: string;
  numbered?: boolean;
  bullet?: string;
  font_size?: number;
  line_height?: number;
  condition?: string;
  then?: TemplateBlock[];
  else?: TemplateBlock[];
  item_name?: string;
}

export interface TemplateModel {
  schema_version: number;
  page: {
    size: string;
    orientation?: string;
    margin: { top: number; right: number; bottom: number; left: number };
    header_height?: number;
    footer_height?: number;
    printer_type?: string;
    paper_name?: string;
    print_scale?: number;
    print_offset_x?: number;
    print_offset_y?: number;
  };
  theme: { font_family: string; font_size: number; line_height: number; color: string; accent_color: string };
  blocks: TemplateBlock[];
  seal?: unknown;
  layers?: TemplateLayer[];
}

export interface TemplateDTO {
  id: string;
  code: string;
  name: string;
  doc_type_id: string;
  doc_type_code: string;
  doc_type_name: string;
  status: 'DRAFT' | 'ACTIVE' | 'INACTIVE' | string;
  current_version: number;
  is_default: boolean;
  page_size: string;
  orientation: string;
  default_printer: string;
  model: TemplateModel;
  created_by: string;
  created_by_name: string;
  created_at: string;
  updated_at: string;
}

export interface TemplateVersionDTO {
  template_id: string;
  version_no: number;
  change_note: string;
  created_by: string;
  created_by_name: string;
  created_at: string;
  model?: TemplateModel;
}

export interface TemplateBindingDTO {
  id: string;
  template_id: string;
  template_code: string;
  template_name: string;
  template_status: string;
  doc_type_id: string;
  customer_id: string;
  customer_name: string;
  priority: number;
  is_default: boolean;
  created_at: string;
}

export interface VariableInfo {
  path: string;
  label: string;
  group: string;
  sample?: string;
  dynamic?: boolean;
}

export interface RenderResult {
  file_id: string;
  file_name: string;
  mime: string;
  page_count: number;
  sha256: string;
  size_bytes: number;
  pdf_base64: string;
  template_id: string;
  template_version: number;
  cached: boolean;
  copies: number;
}

export interface PrintLogDTO {
  id: string;
  document_id: string;
  doc_no: string;
  doc_type_name: string;
  customer_name: string;
  template_id: string;
  template_name: string;
  template_version: number;
  user_id: string;
  user_name: string;
  copies: number;
  page_count: number;
  result: string;
  error_message: string;
  file_id: string;
  pdf_sha256: string;
  created_at: string;
}

export interface AuditLogDTO {
  id: string;
  user_id: string;
  username: string;
  action: string;
  resource: string;
  resource_id: string;
  detail: unknown;
  ip: string;
  trace_id: string;
  created_at: string;
}

export interface CompanyDTO {
  name: string;
  short_name: string;
  address: string;
  phone: string;
  email: string;
  tax_no: string;
  bank_name: string;
  bank_account: string;
  logo_file_id: string;
  seal_file_id: string;
  signature_file_id: string;
  updated_at: string;
}

export interface BackupInfo {
  name: string;
  size_bytes: number;
  created_at: string;
}
