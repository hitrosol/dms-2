import { ApiError, ApiErrorBody, ApiResponse } from './types';

export interface UploadedImage {
  filename: string;
  url: string;
  size: number;
}

export const MAX_IMAGE_BYTES = 5 * 1024 * 1024;
export const ALLOWED_IMAGE_TYPES = [
  'image/png', 'image/jpeg', 'image/gif', 'image/webp', 'image/svg+xml',
];

/** Upload an inline image. The browser sets the multipart boundary header
 *  automatically; do NOT set Content-Type manually. */
export async function uploadImage(file: File): Promise<UploadedImage> {
  if (file.size > MAX_IMAGE_BYTES) {
    throw new ApiError(413, { code: 'TOO_LARGE', message: `Gambar melebihi ${MAX_IMAGE_BYTES >> 20} MiB` });
  }
  if (!ALLOWED_IMAGE_TYPES.includes(file.type)) {
    throw new ApiError(400, { code: 'BAD_TYPE', message: 'Format gambar tidak didukung (png/jpeg/gif/webp/svg)' });
  }
  const form = new FormData();
  form.append('file', file);
  const res = await fetch('/api/v1/sp3/image', {
    method: 'POST',
    credentials: 'same-origin',
    body: form,
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const body = (json as { error: ApiErrorBody }).error ?? { code: 'UNKNOWN', message: 'unknown error' };
    throw new ApiError(res.status, body);
  }
  return (json as ApiResponse<UploadedImage>).data;
}
