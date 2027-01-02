import { api, downloadBinary, uploadImage, type PageResult } from './client';
import type {
  AuditLogDTO,
  BackupInfo,
  ClauseBindingDTO,
  ClauseDTO,
  CompanyDTO,
  CustomerDefaults,
  CustomerDTO,
  CustomerEmployeeDTO,
  DocTypeDTO,
  DocumentDTO,
  EmployeeDTO,
  MemoryBatchItem,
  MemoryResolve,
  PriceMemoryDTO,
  PrintLogDTO,
  ProductDTO,
  RenderResult,
  TemplateBindingDTO,
  TemplateDTO,
  TemplateModel,
  TemplateVersionDTO,
  UserDTO,
  VariableInfo,
} from './types';

export type { PageResult };

export const customersApi = {
  list(query: Record<string, string | number | undefined>): Promise<PageResult<CustomerDTO>> {
    return api.get('/api/v1/customers', query);
  },
  get(id: string): Promise<CustomerDTO> {
    return api.get(`/api/v1/customers/${id}`);
  },
  create(input: Partial<CustomerDTO>): Promise<CustomerDTO> {
    return api.post('/api/v1/customers', input);
  },
  update(id: string, input: Partial<CustomerDTO>): Promise<CustomerDTO> {
    return api.put(`/api/v1/customers/${id}`, input);
  },
  remove(id: string): Promise<{ ok: boolean }> {
    return api.del(`/api/v1/customers/${id}`);
  },
};

export const productsApi = {
  list(query: Record<string, string | number | undefined>): Promise<PageResult<ProductDTO>> {
    return api.get('/api/v1/products', query);
  },
  get(id: string): Promise<ProductDTO> {
    return api.get(`/api/v1/products/${id}`);
  },
  create(input: Partial<ProductDTO>): Promise<ProductDTO> {
    return api.post('/api/v1/products', input);
  },
  update(id: string, input: Partial<ProductDTO>): Promise<ProductDTO> {
    return api.put(`/api/v1/products/${id}`, input);
  },
  remove(id: string): Promise<{ ok: boolean }> {
    return api.del(`/api/v1/products/${id}`);
  },
};

export const employeesApi = {
  list(query: Record<string, string | number | undefined>): Promise<PageResult<EmployeeDTO>> {
    return api.get('/api/v1/employees', query);
  },
  get(id: string): Promise<EmployeeDTO> {
    return api.get(`/api/v1/employees/${id}`);
  },
  create(input: Partial<EmployeeDTO>): Promise<EmployeeDTO> {
    return api.post('/api/v1/employees', input);
  },
  update(id: string, input: Partial<EmployeeDTO>): Promise<EmployeeDTO> {
    return api.put(`/api/v1/employees/${id}`, input);
  },
  remove(id: string): Promise<{ ok: boolean }> {
    return api.del(`/api/v1/employees/${id}`);
  },
};

export const customerEmployeesApi = {
  list(customerId: string): Promise<CustomerEmployeeDTO[]> {
    return api.get(`/api/v1/customers/${customerId}/employees`);
  },
  create(customerId: string, input: Partial<CustomerEmployeeDTO>): Promise<CustomerEmployeeDTO> {
    return api.post(`/api/v1/customers/${customerId}/employees`, input);
  },
  update(id: string, input: Partial<CustomerEmployeeDTO>): Promise<CustomerEmployeeDTO> {
    return api.put(`/api/v1/customer-employees/${id}`, input);
  },
  remove(id: string): Promise<{ ok: boolean }> {
    return api.del(`/api/v1/customer-employees/${id}`);
  },
};

export const priceMemoryApi = {
  list(query: Record<string, string | number | undefined>): Promise<PageResult<PriceMemoryDTO>> {
    return api.get('/api/v1/price-memory', query);
  },
  resolve(customerId: string, productId: string): Promise<MemoryResolve> {
    return api.get('/api/v1/price-memory/resolve', { customer_id: customerId, product_id: productId });
  },
  resolveBatch(customerId: string, productIds: string[]): Promise<{ items: MemoryBatchItem[] }> {
    return api.post('/api/v1/price-memory/resolve-batch', { customer_id: customerId, product_ids: productIds });
  },
  update(id: string, price: string, remark: string): Promise<PriceMemoryDTO> {
    return api.put(`/api/v1/price-memory/${id}`, { price, remark });
  },
  remove(id: string): Promise<{ ok: boolean }> {
    return api.del(`/api/v1/price-memory/${id}`);
  },
  clear(customerId: string, productId?: string): Promise<{ ok: boolean; deleted: number }> {
    return api.del('/api/v1/price-memory', { customer_id: customerId, product_id: productId });
  },
};

export const docTypesApi = {
  list(enabled?: boolean): Promise<DocTypeDTO[]> {
    return api.get('/api/v1/doc-types', { enabled: enabled === undefined ? undefined : String(enabled) });
  },
  get(id: string): Promise<DocTypeDTO> {
    return api.get(`/api/v1/doc-types/${id}`);
  },
  create(input: Partial<DocTypeDTO>): Promise<DocTypeDTO> {
    return api.post('/api/v1/doc-types', input);
  },
  update(id: string, input: Partial<DocTypeDTO>): Promise<DocTypeDTO> {
    return api.put(`/api/v1/doc-types/${id}`, input);
  },
  remove(id: string): Promise<{ ok: boolean }> {
    return api.del(`/api/v1/doc-types/${id}`);
  },
  nextNumberPreview(id: string): Promise<{ doc_no: string }> {
    return api.get(`/api/v1/doc-types/${id}/next-number-preview`);
  },
  customerDefaults(docTypeId: string, customerId: string): Promise<CustomerDefaults> {
    return api.get(`/api/v1/doc-types/${docTypeId}/customers/${customerId}/defaults`);
  },
};

export const clausesApi = {
  list(query: Record<string, string | number | undefined>): Promise<PageResult<ClauseDTO>> {
    return api.get('/api/v1/clauses', query);
  },
  categories(): Promise<{ categories: string[] }> {
    return api.get('/api/v1/clauses/categories');
  },
  create(input: Partial<ClauseDTO>): Promise<ClauseDTO> {
    return api.post('/api/v1/clauses', input);
  },
  update(id: string, input: Partial<ClauseDTO>): Promise<ClauseDTO> {
    return api.put(`/api/v1/clauses/${id}`, input);
  },
  remove(id: string): Promise<{ ok: boolean }> {
    return api.del(`/api/v1/clauses/${id}`);
  },
  getBinding(docTypeId: string, customerId?: string): Promise<ClauseBindingDTO> {
    return api.get('/api/v1/clause-bindings', { doc_type_id: docTypeId, customer_id: customerId });
  },
  setBinding(docTypeId: string, customerId: string | undefined, clauseIds: string[]): Promise<ClauseBindingDTO> {
    return api.put('/api/v1/clause-bindings', {
      doc_type_id: docTypeId,
      customer_id: customerId ?? '',
      clause_ids: clauseIds,
    });
  },
  copyDefault(docTypeId: string, customerId: string): Promise<ClauseBindingDTO> {
    return api.post('/api/v1/clause-bindings/copy-default', { doc_type_id: docTypeId, customer_id: customerId });
  },
};

export interface DocumentLinePayload {
  product_id?: string;
  product_code?: string;
  product_name?: string;
  spec?: string;
  unit_name?: string;
  quantity?: string;
  unit_price?: string;
  remark?: string;
}

export interface DocumentClausePayload {
  clause_id?: string;
  title?: string;
  content?: string;
}

export interface DocumentUpdatePayload {
  title?: string;
  doc_date?: string;
  customer_id?: string;
  employee_id?: string;
  customer_employee_id?: string;
  template_id?: string;
  remark?: string;
  custom_fields?: Record<string, string>;
  lines?: DocumentLinePayload[];
  clauses?: DocumentClausePayload[];
  row_version?: number;
}

export const documentsApi = {
  list(query: Record<string, string | number | undefined>): Promise<PageResult<DocumentDTO>> {
    return api.get('/api/v1/documents', query);
  },
  get(id: string): Promise<DocumentDTO> {
    return api.get(`/api/v1/documents/${id}`);
  },
  create(input: Record<string, unknown>): Promise<DocumentDTO> {
    return api.post('/api/v1/documents', input);
  },
  update(id: string, input: DocumentUpdatePayload): Promise<DocumentDTO> {
    return api.put(`/api/v1/documents/${id}`, input);
  },
  remove(id: string): Promise<{ ok: boolean }> {
    return api.del(`/api/v1/documents/${id}`);
  },
  confirm(id: string): Promise<DocumentDTO> {
    return api.post(`/api/v1/documents/${id}/confirm`, {});
  },
  void(id: string, reason: string): Promise<DocumentDTO> {
    return api.post(`/api/v1/documents/${id}/void`, { reason });
  },
  duplicate(id: string): Promise<DocumentDTO> {
    return api.post(`/api/v1/documents/${id}/duplicate`, {});
  },
  archive(id: string): Promise<{ ok: boolean }> {
    return api.post(`/api/v1/documents/${id}/archive`, {});
  },
  render(id: string, templateId?: string, copies = 1): Promise<RenderResult> {
    return api.post(`/api/v1/documents/${id}/render`, { template_id: templateId ?? '', copies });
  },
  pdf(id: string, templateId?: string): Promise<{ base64: string; contentType: string }> {
    const q = templateId ? `?template_id=${encodeURIComponent(templateId)}` : '';
    return downloadBinary(`/api/v1/documents/${id}/pdf${q}`);
  },
};

export const templatesApi = {
  list(docTypeId?: string, status?: string): Promise<TemplateDTO[]> {
    return api.get('/api/v1/templates', { doc_type_id: docTypeId, status });
  },
  get(id: string): Promise<TemplateDTO> {
    return api.get(`/api/v1/templates/${id}`);
  },
  create(input: Record<string, unknown>): Promise<TemplateDTO> {
    return api.post('/api/v1/templates', input);
  },
  update(id: string, input: Record<string, unknown>): Promise<TemplateDTO> {
    return api.put(`/api/v1/templates/${id}`, input);
  },
  remove(id: string): Promise<{ ok: boolean }> {
    return api.del(`/api/v1/templates/${id}`);
  },
  saveVersion(id: string, model: TemplateModel, changeNote: string): Promise<TemplateDTO> {
    return api.post(`/api/v1/templates/${id}/versions`, { model, change_note: changeNote });
  },
  activate(id: string): Promise<TemplateDTO> {
    return api.post(`/api/v1/templates/${id}/activate`, {});
  },
  versions(id: string): Promise<TemplateVersionDTO[]> {
    return api.get(`/api/v1/templates/${id}/versions`);
  },
  version(id: string, no: number): Promise<TemplateVersionDTO> {
    return api.get(`/api/v1/templates/${id}/versions/${no}`);
  },
  restore(id: string, no: number): Promise<TemplateDTO> {
    return api.post(`/api/v1/templates/${id}/versions/${no}/restore`, {});
  },
  variables(docTypeId?: string): Promise<{ items: VariableInfo[] }> {
    return api.get('/api/v1/templates/variables', { doc_type_id: docTypeId });
  },
  bindings(docTypeId?: string): Promise<TemplateBindingDTO[]> {
    return api.get('/api/v1/template-bindings', { doc_type_id: docTypeId });
  },
  setBinding(docTypeId: string, customerId: string | undefined, templateId: string): Promise<TemplateBindingDTO[]> {
    return api.put('/api/v1/template-bindings', {
      doc_type_id: docTypeId,
      customer_id: customerId ?? '',
      template_id: templateId,
    });
  },
  preview(id: string, opts?: { sample?: string; document_id?: string }): Promise<{ base64: string; contentType: string }> {
    return downloadBinary(`/api/v1/templates/${id}/preview`, opts ?? { sample: 'SAMPLE' });
  },
};

export const companyApi = {
  get(): Promise<CompanyDTO> {
    return api.get('/api/v1/company');
  },
  update(input: Partial<CompanyDTO>): Promise<CompanyDTO> {
    return api.put('/api/v1/company', input);
  },
  upload(file: File, kind: 'LOGO' | 'SEAL' | 'SIGNATURE' | 'ASSET'): Promise<{ id: string; file_name: string }> {
    return uploadImage(file, kind);
  },
  fileBinary(fileId: string): Promise<{ base64: string; contentType: string }> {
    return downloadBinary(`/api/v1/files/${fileId}`);
  },
};

export const usersApi = {
  list(query: Record<string, string | number | undefined>): Promise<PageResult<UserDTO>> {
    return api.get('/api/v1/users', query);
  },
  create(input: Record<string, unknown>): Promise<UserDTO> {
    return api.post('/api/v1/users', input);
  },
  update(id: string, input: Record<string, unknown>): Promise<UserDTO> {
    return api.put(`/api/v1/users/${id}`, input);
  },
  resetPassword(id: string, password: string): Promise<{ ok: boolean }> {
    return api.post(`/api/v1/users/${id}/reset-password`, { password });
  },
};

export const printLogsApi = {
  list(query: Record<string, string | number | undefined>): Promise<PageResult<PrintLogDTO>> {
    return api.get('/api/v1/print-logs', query);
  },
  file(id: string): Promise<{ base64: string; contentType: string }> {
    return downloadBinary(`/api/v1/print-logs/${id}/file`);
  },
};

export const auditApi = {
  list(query: Record<string, string | number | undefined>): Promise<PageResult<AuditLogDTO>> {
    return api.get('/api/v1/audit-logs', query);
  },
};

export const backupsApi = {
  list(): Promise<BackupInfo[]> {
    return api.get('/api/v1/backups');
  },
  create(): Promise<BackupInfo> {
    return api.post('/api/v1/backups', {});
  },
  restore(name: string): Promise<{ ok: boolean; message: string }> {
    return api.post(`/api/v1/backups/${encodeURIComponent(name)}/restore`, { confirm: 'RESTORE' });
  },
  download(name: string): Promise<{ base64: string; contentType: string }> {
    return downloadBinary(`/api/v1/backups/${encodeURIComponent(name)}/download`);
  },
};
