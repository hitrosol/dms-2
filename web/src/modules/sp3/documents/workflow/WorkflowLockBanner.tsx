import { Lock, CheckCircle } from 'lucide-react';
import type { DocumentStatus } from './types';

interface Props {
  status: DocumentStatus;
}

export function WorkflowLockBanner({ status }: Props) {
  if (status === 'approved') {
    return (
      <div className="flex items-start gap-2 px-4 py-2 bg-green-50 border-b border-green-200 text-sm text-green-900">
        <CheckCircle className="w-4 h-4 mt-0.5 shrink-0" />
        <div className="flex-1">
          <strong>Disetujui</strong> · Versi terbaru ini sudah dipublish dan dapat dilihat user.
          Klik <em>Revisi</em> di header untuk memulai siklus baru.
        </div>
      </div>
    );
  }
  if (status === 'archived') {
    return (
      <div className="flex items-start gap-2 px-4 py-2 bg-slate-100 border-b border-slate-300 text-sm text-slate-700">
        <Lock className="w-4 h-4 mt-0.5 shrink-0" />
        <div className="flex-1">
          <strong>Diarsipkan</strong> · Dokumen ini tidak dapat diedit. Admin dapat memilih
          <em> Buka Kembali</em> di header.
        </div>
      </div>
    );
  }
  return null;
}
