import { useState } from 'react';
import { useParams, useNavigate, Link } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { ChevronLeft, Plus, MoreVertical, Pencil, Trash2 } from 'lucide-react';
import {
  listTemplates, createTemplate, deleteTemplate,
  type Template, type TemplateType,
} from '@/api/sp3-template';
import { ApiError } from '@/api/types';
import { PageContainer } from '@/components/PageContainer';
import { Button } from '@/ui/button';
import { Input } from '@/ui/input';
import { Label } from '@/ui/label';
import { Skeleton } from '@/ui/skeleton';
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from '@/ui/select';
import {
  Dialog, DialogContent, DialogDescription, DialogFooter,
  DialogHeader, DialogTitle,
} from '@/ui/dialog';
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger,
} from '@/ui/dropdown-menu';
import { ConfirmDialog } from '@/components/ConfirmDialog';
import { TemplateCard } from './TemplateCard';

type TypeFilter = 'all' | TemplateType;

const TYPES: { label: string; value: TypeFilter }[] = [
  { label: 'Semua', value: 'all' },
  { label: 'Kebijakan', value: 'kebijakan' },
  { label: 'SOP', value: 'sop' },
  { label: 'Juknis', value: 'juknis' },
];

const EMPTY_BODY = { type: 'doc', content: [{ type: 'paragraph' }] };

export function TemplateGalleryPage() {
  const { id } = useParams<{ id: string }>();
  const workspaceId = Number(id);
  const nav = useNavigate();
  const qc = useQueryClient();

  const [filter, setFilter] = useState<TypeFilter>('all');
  const [createOpen, setCreateOpen] = useState(false);
  const [pendingDelete, setPendingDelete] = useState<Template | null>(null);
  const [previewing, setPreviewing] = useState<Template | null>(null);

  const query = useQuery({
    queryKey: ['sp3-templates', workspaceId, filter === 'all' ? null : filter],
    queryFn: () => listTemplates(workspaceId, filter === 'all' ? undefined : filter),
    enabled: Number.isFinite(workspaceId) && workspaceId > 0,
  });

  const del = useMutation({
    mutationFn: (tpl: Template) => deleteTemplate(workspaceId, tpl.id),
    onSuccess: () => {
      toast.success('Template dihapus');
      qc.invalidateQueries({ queryKey: ['sp3-templates', workspaceId] });
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal menghapus';
      toast.error(msg);
    },
  });

  const handleCardClick = (t: Template) => {
    if (t.workspace_id == null) {
      setPreviewing(t);
      return;
    }
    nav(`/sp3/workspaces/${workspaceId}/templates/${t.id}`);
  };

  return (
    <PageContainer>
      <header className="sticky top-0 z-30 -mx-8 px-8 py-3 bg-background/95 backdrop-blur border-b flex items-center justify-between gap-2 mb-4">
        <Link to={`/sp3/workspaces/${workspaceId}`} className="inline-flex items-center text-sm text-muted-foreground hover:text-foreground">
          <ChevronLeft className="h-4 w-4 mr-1" /> Kembali
        </Link>
        <Button onClick={() => setCreateOpen(true)} size="sm">
          <Plus className="h-4 w-4 mr-1" /> Template Baru
        </Button>
      </header>

      <h1 className="text-2xl font-semibold mb-4">Template Dokumen</h1>

      <div className="flex flex-wrap gap-2 mb-6">
        {TYPES.map((t) => (
          <Button
            key={t.value}
            variant={filter === t.value ? 'default' : 'outline'}
            size="sm"
            onClick={() => setFilter(t.value)}
          >
            {t.label}
          </Button>
        ))}
      </div>

      {query.isLoading && (
        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-3">
          {Array.from({ length: 8 }).map((_, i) => <Skeleton key={i} className="h-24" />)}
        </div>
      )}

      {query.isError && (
        <div className="text-sm text-destructive p-4 text-center">Gagal memuat template</div>
      )}

      {query.data && query.data.length === 0 && (
        <div className="text-center text-sm text-muted-foreground p-12">
          Belum ada template. Klik "Template Baru" untuk membuat satu.
        </div>
      )}

      {query.data && query.data.length > 0 && (
        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-3">
          {query.data.map((t) => (
            <TemplateCardWithActions
              key={t.id}
              template={t}
              onClick={() => handleCardClick(t)}
              onDelete={() => setPendingDelete(t)}
              onEdit={() => nav(`/sp3/workspaces/${workspaceId}/templates/${t.id}`)}
            />
          ))}
        </div>
      )}

      <CreateTemplateDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        workspaceId={workspaceId}
      />
      <ConfirmDialog
        open={pendingDelete != null}
        onOpenChange={(o) => { if (!o) setPendingDelete(null); }}
        title="Hapus template?"
        description={pendingDelete ? `Hapus template "${pendingDelete.name}"? Tindakan tidak bisa dibatalkan.` : ''}
        confirmLabel="Hapus"
        destructive
        onConfirm={() => {
          if (pendingDelete) {
            del.mutate(pendingDelete);
            setPendingDelete(null);
          }
        }}
      />
      <PreviewDialog
        template={previewing}
        onOpenChange={(o) => { if (!o) setPreviewing(null); }}
      />
    </PageContainer>
  );
}

function TemplateCardWithActions({
  template, onClick, onEdit, onDelete,
}: {
  template: Template;
  onClick: () => void;
  onEdit: () => void;
  onDelete: () => void;
}) {
  const isSystem = template.workspace_id == null;
  return (
    <div className="relative group">
      <TemplateCard template={template} onClick={onClick} />
      {!isSystem && (
        <div className="absolute top-2 right-2 opacity-0 group-hover:opacity-100 transition-opacity">
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon" className="h-7 w-7" onClick={(e) => e.stopPropagation()}>
                <MoreVertical className="h-4 w-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onSelect={onEdit}>
                <Pencil className="h-4 w-4 mr-2" /> Edit
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={onDelete} className="text-destructive">
                <Trash2 className="h-4 w-4 mr-2" /> Hapus
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      )}
    </div>
  );
}

function CreateTemplateDialog({
  open, onOpenChange, workspaceId,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  workspaceId: number;
}) {
  const [name, setName] = useState('');
  const [type, setType] = useState<TemplateType>('sop');
  const nav = useNavigate();
  const qc = useQueryClient();

  const mut = useMutation({
    mutationFn: () => createTemplate(workspaceId, { name, type, body_json: EMPTY_BODY }),
    onSuccess: (t) => {
      qc.invalidateQueries({ queryKey: ['sp3-templates', workspaceId] });
      onOpenChange(false);
      setName('');
      setType('sop');
      nav(`/sp3/workspaces/${workspaceId}/templates/${t.id}`);
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal membuat template';
      toast.error(msg);
    },
  });

  return (
    <Dialog open={open} onOpenChange={(o) => {
      onOpenChange(o);
      if (!o) { setName(''); setType('sop'); }
    }}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Template Baru</DialogTitle>
          <DialogDescription>Mulai dari halaman kosong. Edit konten setelah dibuat.</DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(e) => { e.preventDefault(); if (name.trim()) mut.mutate(); }}
          className="space-y-4"
        >
          <div className="space-y-1.5">
            <Label htmlFor="tpl-type">Tipe</Label>
            <Select value={type} onValueChange={(v) => setType(v as TemplateType)}>
              <SelectTrigger id="tpl-type"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value="kebijakan">Kebijakan</SelectItem>
                <SelectItem value="sop">SOP</SelectItem>
                <SelectItem value="juknis">Juknis</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="tpl-name">Nama</Label>
            <Input
              id="tpl-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              required maxLength={200}
              placeholder="Misal: SOP Internal Departemen"
              autoFocus
            />
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>Batal</Button>
            <Button type="submit" disabled={mut.isPending || !name.trim()}>
              {mut.isPending ? 'Menyimpan…' : 'Buat'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function PreviewDialog({
  template, onOpenChange,
}: {
  template: Template | null;
  onOpenChange: (o: boolean) => void;
}) {
  return (
    <Dialog open={template != null} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{template?.name}</DialogTitle>
          <DialogDescription>Template bawaan (read-only)</DialogDescription>
        </DialogHeader>
        <pre className="text-xs bg-muted p-3 rounded max-h-96 overflow-auto">
          {template ? JSON.stringify(template.body_json, null, 2) : ''}
        </pre>
        <DialogFooter>
          <Button type="button" onClick={() => onOpenChange(false)}>Tutup</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
