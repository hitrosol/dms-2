import { type Editor } from '@tiptap/core';
import { toast } from 'sonner';
import { uploadImage, ALLOWED_IMAGE_TYPES, MAX_IMAGE_BYTES } from '@/api/sp3-image';
import { ApiError } from '@/api/types';

/**
 * Upload a single file, insert it at the current editor selection, and
 * trigger an immediate save via editor.storage.imageContext.afterInsert
 * (populated by EditorChrome). The save is awaited so the toast accurately
 * reflects whether the upload is fully persisted; if save fails, the toast
 * turns into an error and the user knows to retry.
 */
export async function uploadAndInsert(editor: Editor, file: File): Promise<void> {
  const t = toast.loading(`Mengunggah ${file.name}...`);
  let url: string;
  try {
    ({ url } = await uploadImage(file));
  } catch (err) {
    const msg = err instanceof ApiError ? err.body.message : 'Gagal upload';
    toast.error(msg, { id: t });
    return;
  }
  editor.chain().focus().setImage({ src: url, alt: file.name }).run();
  // Persist immediately — don't wait for React state propagation + 5s autosave
  // debounce, otherwise refreshing the page can drop the upload.
  const ctx = editor.storage.imageContext as
    | { afterInsert?: (json: unknown) => Promise<void> | void }
    | undefined;
  if (ctx?.afterInsert) {
    toast.loading('Menyimpan...', { id: t });
    try {
      await ctx.afterInsert(editor.getJSON());
      toast.success('Gambar tersimpan', { id: t });
    } catch (err) {
      const msg = err instanceof ApiError ? err.body.message : 'Gambar terunggah tapi save gagal';
      toast.error(msg, { id: t });
    }
  } else {
    toast.success('Gambar diunggah', { id: t });
  }
}

/** Open a file picker that accepts only allowed image types. */
export function pickImageFile(): Promise<File | null> {
  return new Promise((resolve) => {
    const input = document.createElement('input');
    input.type = 'file';
    input.accept = ALLOWED_IMAGE_TYPES.join(',');
    input.style.display = 'none';
    input.onchange = () => {
      const f = input.files?.[0] ?? null;
      input.remove();
      resolve(f);
    };
    const cleanup = () => {
      window.removeEventListener('focus', cleanup);
      setTimeout(() => { if (input.isConnected && !input.files?.length) input.remove(); }, 200);
    };
    window.addEventListener('focus', cleanup);
    document.body.appendChild(input);
    input.click();
  });
}

/** True if the file is an image type we accept and under the size limit. */
export function isAcceptableImage(file: File): boolean {
  return ALLOWED_IMAGE_TYPES.includes(file.type) && file.size <= MAX_IMAGE_BYTES;
}
