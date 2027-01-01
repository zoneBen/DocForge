import { documentsApi } from '@/api';

export interface LoadedPdf {
  base64: string;
  fileName: string;
  pageCount: number;
}

export function base64ToBytes(base64: string): Uint8Array {
  const binary = atob(base64);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
  return bytes;
}

/** Renders the document through POST /documents/{id}/render and returns the PDF bytes. */
export async function renderDocumentPdf(documentId: string, templateId?: string): Promise<LoadedPdf> {
  const res = await documentsApi.render(documentId, templateId, 1);
  return { base64: res.pdf_base64, fileName: res.file_name, pageCount: res.page_count };
}

/** Downloads the archived PDF when available, otherwise renders the document. */
export async function fetchDocumentPdf(documentId: string, templateId?: string): Promise<{ base64: string }> {
  return documentsApi.pdf(documentId, templateId);
}
