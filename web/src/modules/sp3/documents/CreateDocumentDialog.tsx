import { ReactNode, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { ChevronLeft } from 'lucide-react';
import { createDocument } from '@/api/sp3-document';
import { ApiError } from '@/api/types';
import type { DocumentType } from './types';
import type { Template } from '@/api/sp3-template';
import { TemplatePicker } from './templates/TemplatePicker';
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

type Step = 'meta' | 'template';

export function CreateDocumentDialog({ trigger, workspaceId }: Props) {
  const [open, setOpen] = useState(false);
  const [step, setStep] = useState<Step>('meta');
  const [title, setTitle] = useState('');
  const [type, setType] = useState<DocumentType>('sop');
  const [template, setTemplate] = useState<Template | null>(null);
  const nav = useNavigate();
  const qc = useQueryClient();

  const reset = () => {
    setStep('meta');
    setTitle('');
    setType('sop');
    setTemplate(null);
  };

  const mut = useMutation({
    mutationFn: () => createDocument(workspaceId, { title, type }),
    onSuccess: (doc) => {
      qc.invalidateQueries({ queryKey: ['sp3-documents', workspaceId] });
      toast.success('Dokumen dibuat');
      setOpen(false);
      const applyTemplateBody = template?.body_json ?? null;
      reset();
      nav(`/sp3/workspaces/${workspaceId}/doc/${doc.id}`, {
        state: applyTemplateBody ? { applyTemplateBody } : undefined,
      });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal membuat dokumen';
      toast.error(msg);
    },
  });

  const titleOk = title.trim().length > 0;

  return (
    <Dialog open={open} onOpenChange={(o) => { setOpen(o); if (!o) reset(); }}>
      <DialogTrigger asChild>{trigger}</DialogTrigger>
      <DialogContent className={step === 'template' ? 'sm:max-w-3xl' : undefined}>
        <DialogHeader>
          <DialogTitle>
            {step === 'meta' ? 'Dokumen Baru' : 'Pilih Template'}
          </DialogTitle>
          <DialogDescription>
            {step === 'meta'
              ? 'Tipe + judul. Setelah ini pilih template (atau dokumen kosong).'
              : 'Pilih template untuk mengisi konten awal. Bisa juga mulai dari dokumen kosong.'}
          </DialogDescription>
        </DialogHeader>

        {step === 'meta' ? (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (titleOk) setStep('template');
            }}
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
              <Button type="submit" disabled={!titleOk}>Lanjut</Button>
            </DialogFooter>
          </form>
        ) : (
          <div className="space-y-4">
            <TemplatePicker
              workspaceId={workspaceId}
              type={type}
              selectedId={template?.id ?? null}
              onSelect={setTemplate}
              includeBlank
            />
            <DialogFooter className="flex justify-between sm:justify-between gap-2">
              <Button type="button" variant="ghost" onClick={() => setStep('meta')}>
                <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
              </Button>
              <div className="flex gap-2">
                <Button type="button" variant="outline" onClick={() => setOpen(false)}>Batal</Button>
                <Button
                  type="button"
                  disabled={mut.isPending}
                  onClick={() => mut.mutate()}
                >
                  {mut.isPending ? 'Menyimpan…' : 'Buat'}
                </Button>
              </div>
            </DialogFooter>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
