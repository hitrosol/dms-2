import { useEffect, useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { ChevronLeft, ShieldCheck } from 'lucide-react';
import type { JSONContent } from '@tiptap/react';
import {
  getTemplate, updateTemplate,
  type Template, type TemplateType,
} from '@/api/sp3-template';
import { ApiError } from '@/api/types';
import { PageContainer } from '@/components/PageContainer';
import { Card } from '@/ui/card';
import { Button } from '@/ui/button';
import { Input } from '@/ui/input';
import { Skeleton } from '@/ui/skeleton';
import { Badge } from '@/ui/badge';
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from '@/ui/select';
import { EditorChrome } from '../editor/EditorChrome';

export function TemplateEditorPage() {
  const { id, tplId } = useParams<{ id: string; tplId: string }>();
  const workspaceId = Number(id);
  const templateId = Number(tplId);
  const qc = useQueryClient();

  const query = useQuery({
    queryKey: ['sp3-template', workspaceId, templateId],
    queryFn: () => getTemplate(workspaceId, templateId),
    enabled: Number.isFinite(workspaceId) && Number.isFinite(templateId),
  });

  // Local edit state (initialized from the fetched template).
  const [name, setName] = useState<string>('');
  const [type, setType] = useState<TemplateType>('sop');
  const [body, setBody] = useState<JSONContent | null>(null);
  const [dirty, setDirty] = useState(false);

  // Seed state once when the template arrives (or after a navigate).
  useEffect(() => {
    if (!query.data) return;
    setName(query.data.name);
    setType(query.data.type);
    setBody(query.data.body_json as JSONContent);
    setDirty(false);
  }, [query.data?.id]);

  const save = useMutation({
    mutationFn: () => updateTemplate(workspaceId, templateId, {
      name,
      type,
      body_json: body ?? { type: 'doc', content: [{ type: 'paragraph' }] },
    }),
    onSuccess: (t) => {
      qc.setQueryData(['sp3-template', workspaceId, templateId], t);
      qc.invalidateQueries({ queryKey: ['sp3-templates', workspaceId] });
      setDirty(false);
      toast.success('Tersimpan');
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.body.message : 'Gagal menyimpan';
      toast.error(msg);
    },
  });

  if (query.isLoading) {
    return (
      <PageContainer>
        <Skeleton className="h-8 w-1/3 mb-4" />
        <Skeleton className="h-96 w-full" />
      </PageContainer>
    );
  }

  if (query.isError) {
    return (
      <PageContainer>
        <div className="p-12 text-center">
          <h2 className="text-lg font-semibold">Tidak bisa memuat template</h2>
          <Button asChild variant="link" className="mt-4">
            <Link to={`/sp3/workspaces/${workspaceId}/templates`}>Kembali</Link>
          </Button>
        </div>
      </PageContainer>
    );
  }

  const tpl = query.data as Template;
  const isSystem = tpl.workspace_id == null;

  return (
    <PageContainer>
      <header className="sticky top-0 z-30 -mx-8 px-8 py-3 bg-background/95 backdrop-blur border-b flex items-center justify-between gap-2 mb-4">
        <Link to={`/sp3/workspaces/${workspaceId}/templates`} className="inline-flex items-center text-sm text-muted-foreground hover:text-foreground">
          <ChevronLeft className="h-4 w-4 mr-1" /> Template
        </Link>
        {!isSystem && (
          <div className="flex items-center gap-2">
            <span className="text-xs text-muted-foreground">
              {save.isPending ? 'Menyimpan…' : dirty ? 'Belum disimpan' : 'Tersimpan'}
            </span>
            <Button size="sm" onClick={() => save.mutate()} disabled={!dirty || save.isPending}>
              Simpan
            </Button>
          </div>
        )}
      </header>

      <Card className="p-6">
        {isSystem && (
          <div className="mb-4 flex items-center gap-2 rounded-md border bg-muted px-3 py-2 text-sm">
            <ShieldCheck className="h-4 w-4" />
            <span>Template bawaan — hanya bisa dilihat.</span>
          </div>
        )}

        <div className="mb-6 space-y-3">
          {isSystem ? (
            <h1 className="text-3xl font-semibold tracking-tight leading-tight">{tpl.name}</h1>
          ) : (
            <Input
              value={name}
              onChange={(e) => { setName(e.target.value); setDirty(true); }}
              className="text-2xl font-semibold border-0 px-0 focus-visible:ring-0 shadow-none"
              placeholder="Nama template…"
              maxLength={200}
            />
          )}
          <div className="flex items-center gap-2">
            {isSystem ? (
              <Badge variant="outline" className="uppercase tracking-wide">{tpl.type}</Badge>
            ) : (
              <Select
                value={type}
                onValueChange={(v) => { setType(v as TemplateType); setDirty(true); }}
              >
                <SelectTrigger className="w-44"><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="kebijakan">Kebijakan</SelectItem>
                  <SelectItem value="sop">SOP</SelectItem>
                  <SelectItem value="juknis">Juknis</SelectItem>
                </SelectContent>
              </Select>
            )}
          </div>
        </div>

        <EditorChrome
          content={(body ?? tpl.body_json) as JSONContent}
          editable={!isSystem}
          onChange={(json) => {
            setBody(json);
            setDirty(true);
          }}
        />
      </Card>
    </PageContainer>
  );
}
