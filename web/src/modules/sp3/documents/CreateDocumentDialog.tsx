import { ReactNode, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { createDocument } from '@/api/sp3-document';
import { ApiError } from '@/api/types';
import type { DocumentType } from './types';
import {
  Dialog, DialogContent, DialogDescription, DialogFooter,
  DialogHeader, DialogTitle, DialogTrigger,
} from '@/ui/dialog';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Button } from '@/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/ui/select';

interface Props {
  trigger: ReactNode;
  workspaceId: number;
}

export function CreateDocumentDialog({ trigger, workspaceId }: Props) {
  const [open, setOpen] = useState(false);
  const [title, setTitle] = useState('');
  const [type, setType] = useState<DocumentType>('sop');
  const nav = useNavigate();
  const qc = useQueryClient();

  const reset = () => { setTitle(''); setType('sop'); };

  const mut = useMutation({
    mutationFn: () => createDocument(workspaceId, { title, type }),
    onSuccess: (doc) => {
      qc.invalidateQueries({ queryKey: ['sp3-documents', workspaceId] });
      toast.success('Dokumen dibuat');
      setOpen(false);
      reset();
      nav(`/sp3/workspaces/${workspaceId}/doc/${doc.id}`);
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal membuat dokumen';
      toast.error(msg);
    },
  });

  return (
    <Dialog open={open} onOpenChange={(o) => { setOpen(o); if (!o) reset(); }}>
      <DialogTrigger asChild>{trigger}</DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Dokumen Baru</DialogTitle>
          <DialogDescription>Pilih tipe + judul awal. Bisa diubah nanti.</DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => { e.preventDefault(); if (title.trim()) mut.mutate(); }}
          className="space-y-4"
        >
          <div className="space-y-1.5">
            <Label htmlFor="doc-type">Tipe <span className="text-destructive">*</span></Label>
            <Select value={type} onValueChange={(v) => setType(v as DocumentType)}>
              <SelectTrigger id="doc-type"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="kebijakan">Kebijakan</SelectItem>
                <SelectItem value="sop">SOP</SelectItem>
                <SelectItem value="juknis">Juknis</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="doc-title">Judul <span className="text-destructive">*</span></Label>
            <Input
              id="doc-title" value={title}
              onChange={(e) => setTitle(e.target.value)}
              required maxLength={500}
              placeholder="Misal: SOP Penerimaan Karyawan Baru"
              autoFocus
            />
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setOpen(false)}>Batal</Button>
            <Button type="submit" disabled={mut.isPending || !title.trim()}>
              {mut.isPending ? 'Menyimpan...' : 'Buat'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
