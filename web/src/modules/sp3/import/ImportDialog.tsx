import { useState, useRef } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { ChevronLeft, Upload, X } from 'lucide-react';
import {
  Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle,
} from '@/ui/dialog';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Button } from '@/ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/ui/select';
import { uploadImports, type UploadMetadataItem } from '@/api/sp3-import';

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  workspaceId: number;
}

type FileEntry = {
  file: File;
  title: string;
  type: 'kebijakan' | 'sop' | 'juknis';
  requested_final_status: 'draft' | 'approved';
};

function defaultTitle(filename: string): string {
  return filename.replace(/\.pdf$/i, '').trim() || filename;
}

export function ImportDialog({ open, onOpenChange, workspaceId }: Props) {
  const [step, setStep] = useState<'pick' | 'meta'>('pick');
  const [entries, setEntries] = useState<FileEntry[]>([]);
  const [batchType, setBatchType] = useState<'kebijakan' | 'sop' | 'juknis'>('sop');
  const [batchStatus, setBatchStatus] = useState<'draft' | 'approved'>('draft');
  const fileRef = useRef<HTMLInputElement | null>(null);
  const qc = useQueryClient();

  const reset = () => {
    setStep('pick');
    setEntries([]);
    setBatchType('sop');
    setBatchStatus('draft');
  };

  const addFiles = (files: FileList | null) => {
    if (!files) return;
    const added: FileEntry[] = [];
    Array.from(files).forEach((f) => {
      if (!f.name.toLowerCase().endsWith('.pdf')) return;
      if (f.size > 50 * 1024 * 1024) {
        toast.error(`${f.name}: terlalu besar (max 50MB)`);
        return;
      }
      added.push({
        file: f,
        title: defaultTitle(f.name),
        type: batchType,
        requested_final_status: batchStatus,
      });
    });
    setEntries((prev) => [...prev, ...added]);
  };

  const applyBatchDefaults = () => {
    setEntries((prev) =>
      prev.map((e) => ({ ...e, type: batchType, requested_final_status: batchStatus }))
    );
  };

  const mut = useMutation({
    mutationFn: async () => {
      const meta: UploadMetadataItem[] = entries.map((e) => ({
        filename: e.file.name,
        title: e.title,
        type: e.type,
        requested_final_status: e.requested_final_status,
      }));
      const files = entries.map((e) => e.file);
      return uploadImports(workspaceId, files, meta);
    },
    onSuccess: (results) => {
      const ok = results.filter((r) => !r.error).length;
      const failed = results.filter((r) => r.error);
      qc.invalidateQueries({ queryKey: ['sp3-imports', workspaceId] });
      qc.invalidateQueries({ queryKey: ['sp3-documents'] });
      if (failed.length === 0) {
        toast.success(`${ok} PDF di-import. Memproses OCR di background.`);
      } else {
        toast.warning(`${ok} berhasil, ${failed.length} gagal: ${failed.map((f) => f.filename).join(', ')}`);
      }
      onOpenChange(false);
      reset();
    },
    onError: (err: Error) => {
      toast.error(`Gagal upload: ${err.message}`);
    },
  });

  return (
    <Dialog open={open} onOpenChange={(o) => { if (!o) reset(); onOpenChange(o); }}>
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{step === 'pick' ? 'Import PDF' : 'Import PDF (2/2)'}</DialogTitle>
          <DialogDescription>
            {step === 'pick'
              ? 'Pilih satu atau lebih PDF perusahaan untuk di-import. Maks. 50MB per file.'
              : 'Atur tipe & status default; klik tiap file untuk override.'}
          </DialogDescription>
        </DialogHeader>

        {step === 'pick' ? (
          <div className="space-y-3">
            <div
              className="border-2 border-dashed rounded-lg p-8 text-center cursor-pointer hover:bg-muted/30 transition"
              onClick={() => fileRef.current?.click()}
              onDragOver={(e) => { e.preventDefault(); }}
              onDrop={(e) => { e.preventDefault(); addFiles(e.dataTransfer.files); }}
            >
              <Upload className="h-6 w-6 mx-auto mb-2 text-muted-foreground" />
              <div className="text-sm text-muted-foreground">
                Drag-drop PDF, atau klik untuk pilih file
              </div>
              <input
                ref={fileRef}
                type="file"
                accept="application/pdf,.pdf"
                multiple
                hidden
                onChange={(e) => addFiles(e.target.files)}
              />
            </div>

            {entries.length > 0 && (
              <div className="border rounded max-h-64 overflow-y-auto">
                {entries.map((e, i) => (
                  <div key={i} className="flex items-center gap-2 px-3 py-2 border-b last:border-0 text-sm">
                    <div className="flex-1 truncate">{e.file.name}</div>
                    <div className="text-xs text-muted-foreground">{Math.round(e.file.size / 1024)} KB</div>
                    <button
                      onClick={() => setEntries((prev) => prev.filter((_, idx) => idx !== i))}
                      className="text-muted-foreground hover:text-destructive"
                      aria-label="hapus"
                    >
                      <X className="h-4 w-4" />
                    </button>
                  </div>
                ))}
              </div>
            )}

            <DialogFooter>
              <Button variant="outline" onClick={() => onOpenChange(false)}>Batal</Button>
              <Button disabled={entries.length === 0} onClick={() => setStep('meta')}>
                Lanjut ({entries.length} file)
              </Button>
            </DialogFooter>
          </div>
        ) : (
          <div className="space-y-3">
            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <Label>Tipe default</Label>
                <Select value={batchType} onValueChange={(v) => setBatchType(v as typeof batchType)}>
                  <SelectTrigger><SelectValue /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="kebijakan">Kebijakan</SelectItem>
                    <SelectItem value="sop">SOP</SelectItem>
                    <SelectItem value="juknis">Juknis</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1.5">
                <Label>Status awal default</Label>
                <Select value={batchStatus} onValueChange={(v) => setBatchStatus(v as typeof batchStatus)}>
                  <SelectTrigger><SelectValue /></SelectTrigger>
                  <SelectContent>
                    <SelectItem value="draft">Draft</SelectItem>
                    <SelectItem value="approved">Approved (skip review)</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>
            <Button variant="outline" size="sm" onClick={applyBatchDefaults}>
              Terapkan ke semua
            </Button>

            <div className="border rounded max-h-72 overflow-y-auto divide-y">
              {entries.map((e, i) => (
                <div key={i} className="p-3 space-y-2">
                  <Input
                    value={e.title}
                    onChange={(ev) => {
                      const v = ev.target.value;
                      setEntries((prev) => prev.map((x, idx) => idx === i ? { ...x, title: v } : x));
                    }}
                    className="text-sm"
                    maxLength={500}
                  />
                  <div className="flex gap-2">
                    <Select
                      value={e.type}
                      onValueChange={(v) =>
                        setEntries((prev) => prev.map((x, idx) => idx === i ? { ...x, type: v as typeof e.type } : x))
                      }
                    >
                      <SelectTrigger className="w-32 h-8"><SelectValue /></SelectTrigger>
                      <SelectContent>
                        <SelectItem value="kebijakan">Kebijakan</SelectItem>
                        <SelectItem value="sop">SOP</SelectItem>
                        <SelectItem value="juknis">Juknis</SelectItem>
                      </SelectContent>
                    </Select>
                    <Select
                      value={e.requested_final_status}
                      onValueChange={(v) =>
                        setEntries((prev) => prev.map((x, idx) => idx === i ? { ...x, requested_final_status: v as 'draft' | 'approved' } : x))
                      }
                    >
                      <SelectTrigger className="w-36 h-8"><SelectValue /></SelectTrigger>
                      <SelectContent>
                        <SelectItem value="draft">Draft</SelectItem>
                        <SelectItem value="approved">Approved</SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                </div>
              ))}
            </div>

            <DialogFooter className="flex justify-between sm:justify-between gap-2">
              <Button variant="ghost" onClick={() => setStep('pick')}>
                <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
              </Button>
              <div className="flex gap-2">
                <Button variant="outline" onClick={() => onOpenChange(false)}>Batal</Button>
                <Button disabled={mut.isPending} onClick={() => mut.mutate()}>
                  {mut.isPending ? 'Mengupload…' : `Import (${entries.length})`}
                </Button>
              </div>
            </DialogFooter>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
