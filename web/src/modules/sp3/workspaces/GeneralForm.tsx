import { useMemo, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { AlertTriangle } from 'lucide-react';
import { updateWorkspace } from '@/api/sp3-workspace';
import { ApiError } from '@/api/types';
import type { Workspace } from './types';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Textarea } from '@/ui/textarea';
import { Button } from '@/ui/button';
import { renderNumber, validatePattern } from './renderNumber';

interface Props {
  workspace: Workspace;
}

export function GeneralForm({ workspace }: Props) {
  const qc = useQueryClient();
  const [name, setName] = useState(workspace.name);
  const [description, setDescription] = useState(workspace.description ?? '');
  const [pattern, setPattern] = useState(workspace.numbering_pattern);
  const [deptCode, setDeptCode] = useState(workspace.dept_code ?? '');

  const mut = useMutation({
    mutationFn: () =>
      updateWorkspace(workspace.id, {
        name,
        description: description || undefined,
        numbering_pattern: pattern,
        dept_code: deptCode,
      }),
    onSuccess: (ws) => {
      qc.invalidateQueries({ queryKey: ['sp3-workspace', ws.id] });
      qc.invalidateQueries({ queryKey: ['sp3-workspaces'] });
      toast.success('Pengaturan disimpan');
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal menyimpan';
      toast.error(msg);
    },
  });

  const dirty =
    name !== workspace.name ||
    description !== (workspace.description ?? '') ||
    pattern !== workspace.numbering_pattern ||
    deptCode !== (workspace.dept_code ?? '');

  // Live preview of how the pattern renders for the next SOP this year.
  // Counter is shown as 1; dept_code falls back to a hint if blank.
  const patternError = useMemo(() => validatePattern(pattern), [pattern]);
  const preview = useMemo(() => {
    if (patternError) return null;
    const now = new Date();
    return renderNumber(pattern, 'sop', deptCode, now.getFullYear(), now.getMonth() + 1, 1);
  }, [pattern, deptCode, patternError]);

  const patternChanged = pattern !== workspace.numbering_pattern;
  const showNumberingWarning = workspace.numbering_used && patternChanged;

  return (
    <form
      onSubmit={(e) => { e.preventDefault(); mut.mutate(); }}
      className="space-y-4 max-w-xl"
    >
      <div className="space-y-1.5">
        <Label htmlFor="name">Nama</Label>
        <Input
          id="name"
          value={name}
          onChange={(e) => setName(e.target.value)}
          required
        />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor="slug">Slug</Label>
        <Input
          id="slug"
          value={workspace.slug}
          disabled
          className="font-mono bg-muted text-muted-foreground"
        />
        <p className="text-xs text-muted-foreground">
          Slug tidak dapat diubah setelah workspace dibuat.
        </p>
      </div>
      <div className="space-y-1.5">
        <Label htmlFor="description">Deskripsi</Label>
        <Textarea
          id="description"
          rows={3}
          value={description}
          onChange={(e) => setDescription(e.target.value)}
        />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor="dept-code">Kode Departemen</Label>
        <Input
          id="dept-code"
          value={deptCode}
          onChange={(e) => setDeptCode(e.target.value)}
          maxLength={32}
          placeholder="contoh: HRD"
          className="font-mono"
        />
        <p className="text-xs text-muted-foreground">
          Akan menggantikan token <code>{'{DEPT}'}</code> di pola penomoran.
          Kosongkan jika tidak digunakan.
        </p>
      </div>
      <div className="space-y-1.5">
        <Label htmlFor="pattern">Pola Penomoran Dokumen</Label>
        <Input
          id="pattern"
          value={pattern}
          onChange={(e) => setPattern(e.target.value)}
          className="font-mono"
          aria-invalid={patternError !== null}
        />
        {preview && (
          <p className="text-xs text-muted-foreground">
            Contoh:{' '}
            <span className="font-mono font-medium text-foreground">{preview}</span>
            <span className="ml-2 text-muted-foreground/70">
              (SOP berikutnya tahun ini)
            </span>
          </p>
        )}
        {patternError && (
          <p className="text-xs text-destructive">{patternError}</p>
        )}
        <p className="text-xs text-muted-foreground">
          Token tersedia: <code>{'{TYPE}'}</code>, <code>{'{DEPT}'}</code>,{' '}
          <code>{'{YYYY}'}</code>, <code>{'{MM}'}</code>, <code>{'{N}'}</code>/
          <code>{'{NN}'}</code>/<code>{'{NNN}'}</code>/<code>{'{NNNN}'}</code>{' '}
          (counter, padding sesuai jumlah N). Counter reset tiap tahun per (workspace, tipe).
        </p>
        {showNumberingWarning && (
          <div className="mt-2 flex items-start gap-2 rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900">
            <AlertTriangle className="h-4 w-4 shrink-0 mt-0.5" />
            <span>
              Workspace ini sudah punya dokumen bernomor. Mengubah pola sekarang akan
              membuat nomor dokumen baru berbeda format dari dokumen lama. Counter
              tidak ter-reset oleh perubahan ini.
            </span>
          </div>
        )}
      </div>
      <div className="flex justify-end gap-2 pt-2">
        <Button
          type="submit"
          disabled={mut.isPending || !dirty || patternError !== null}
        >
          {mut.isPending ? 'Menyimpan...' : 'Simpan'}
        </Button>
      </div>
    </form>
  );
}
