import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate } from 'react-router-dom';
import { ChevronLeft } from 'lucide-react';
import { toast } from 'sonner';
import { createWorkspace } from '@/api/sp3-workspace';
import { ApiError } from '@/api/types';
import { PageContainer } from '@/components/PageContainer';
import { PageHeader } from '@/components/PageHeader';
import { Card } from '@/ui/card';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Textarea } from '@/ui/textarea';
import { Button } from '@/ui/button';

export function WorkspaceNew() {
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [description, setDescription] = useState('');
  const [pattern, setPattern] = useState('{TYPE}/{DEPT}/{YYYY}/{NNN}');

  const mut = useMutation({
    mutationFn: () =>
      createWorkspace({
        name, slug,
        description: description || undefined,
        numbering_pattern: pattern || undefined,
      }),
    onSuccess: (ws) => {
      qc.invalidateQueries({ queryKey: ['sp3-workspaces'] });
      toast.success(`Workspace "${ws.name}" berhasil dibuat`);
      navigate(`/sp3/workspaces/${ws.id}`);
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal menyimpan';
      toast.error(msg);
    },
  });

  const onNameChange = (v: string) => {
    setName(v);
    if (!slug || slug === toSlug(name)) {
      setSlug(toSlug(v));
    }
  };

  return (
    <PageContainer>
      <Link to="/sp3/workspaces" className="text-sm text-muted-foreground hover:text-foreground inline-flex items-center gap-1">
        <ChevronLeft className="w-4 h-4" /> Workspace
      </Link>
      <PageHeader
        title="Workspace Baru"
        subtitle="Setiap workspace adalah satu set panduan yang dikelola tim tertentu."
      />
      <Card className="p-6 max-w-xl">
        <form
          onSubmit={(e) => { e.preventDefault(); mut.mutate(); }}
          className="space-y-4"
        >
          <div className="space-y-1.5">
            <Label htmlFor="name">Nama <span className="text-destructive">*</span></Label>
            <Input
              id="name" value={name}
              onChange={(e) => onNameChange(e.target.value)} required
              placeholder="HRD Pusat"
            />
            <p className="text-xs text-muted-foreground">Nama yang ditampilkan di list.</p>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="slug">Slug <span className="text-destructive">*</span></Label>
            <Input
              id="slug" value={slug}
              onChange={(e) => setSlug(e.target.value)} required
              pattern="^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$"
              className="font-mono"
              placeholder="hrd-pusat"
            />
            <p className="text-xs text-muted-foreground">
              Otomatis dari nama. Hanya huruf kecil, angka, dan tanda hubung.
            </p>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="description">Deskripsi</Label>
            <Textarea
              id="description" rows={3}
              value={description} onChange={(e) => setDescription(e.target.value)}
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="pattern">Pola Penomoran Dokumen</Label>
            <Input
              id="pattern" value={pattern}
              onChange={(e) => setPattern(e.target.value)}
              className="font-mono"
            />
            <p className="text-xs text-muted-foreground">
              Token: <code>{'{TYPE}'}</code>, <code>{'{DEPT}'}</code>, <code>{'{YYYY}'}</code>, <code>{'{NNN}'}</code>.
            </p>
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <Button type="button" variant="outline" onClick={() => navigate('/sp3/workspaces')}>
              Batal
            </Button>
            <Button type="submit" disabled={mut.isPending}>
              {mut.isPending ? 'Menyimpan...' : 'Simpan'}
            </Button>
          </div>
        </form>
      </Card>
    </PageContainer>
  );
}

function toSlug(s: string): string {
  return s.toLowerCase()
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .replace(/-{2,}/g, '-');
}
