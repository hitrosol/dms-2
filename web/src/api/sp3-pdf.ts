import { ApiError, ApiErrorBody, ApiResponse } from './types';

export interface UploadedPDF {
  filename: string;
  original_name: string;
  url: string;
  size: number;
}

export const MAX_PDF_BYTES = 20 * 1024 * 1024;
export const PDF_MIME = 'application/pdf';

/** Upload an inline PDF. Returns the content-addressed filename + URL the
 *  PDFNode stores as `src`, plus the original filename used for the
 *  download-as suggestion. */
export async function uploadPDF(file: File): Promise<UploadedPDF> {
  if (file.size > MAX_PDF_BYTES) {
    throw new ApiError(413, {
      code: 'TOO_LARGE',
      message: `PDF melebihi ${MAX_PDF_BYTES >> 20} MiB`,
    });
  }
  if (file.type && file.type !== PDF_MIME) {
    throw new ApiError(400, {
      code: 'BAD_TYPE',
      message: 'Hanya file PDF yang diizinkan',
    });
  }
  const form = new FormData();
  form.append('file', file);
  const res = await fetch('/api/v1/sp3/pdf', {
    method: 'POST',
    credentials: 'same-origin',
    body: form,
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const body = (json as { error: ApiErrorBody }).error ?? { code: 'UNKNOWN', message: 'unknown error' };
    throw new ApiError(res.status, body);
  }
  return (json as ApiResponse<UploadedPDF>).data;
}

/** URL to view the PDF inline (browser-native viewer). */
export function pdfViewURL(filename: string): string {
  return `/api/v1/sp3/pdf/${encodeURIComponent(filename)}`;
}

/** URL that triggers a download with the original filename as the suggested
 *  save-as. */
export function pdfDownloadURL(filename: string, originalName?: string): string {
  const params = new URLSearchParams({ download: '1' });
  if (originalName) params.set('name', originalName);
  return `/api/v1/sp3/pdf/${encodeURIComponent(filename)}?${params.toString()}`;
}
