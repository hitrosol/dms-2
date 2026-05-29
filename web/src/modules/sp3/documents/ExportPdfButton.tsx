import { useState } from 'react';
import { FileDown, Loader2 } from 'lucide-react';
import { Button } from '@/ui/button';
import { toast } from 'sonner';
import { exportDocumentPdf } from '@/api/sp3-document';

export function ExportPdfButton({ docId }: { docId: number }) {
  const [busy, setBusy] = useState(false);
  async function onClick() {
    setBusy(true);
    try {
      await exportDocumentPdf(docId);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Gagal membuat PDF, coba lagi');
    } finally {
      setBusy(false);
    }
  }
  return (
    <Button variant="ghost" size="icon" onClick={onClick} disabled={busy}
      title="Export PDF" aria-label="Export PDF">
      {busy ? <Loader2 className="h-4 w-4 animate-spin" /> : <FileDown className="h-4 w-4" />}
    </Button>
  );
}
