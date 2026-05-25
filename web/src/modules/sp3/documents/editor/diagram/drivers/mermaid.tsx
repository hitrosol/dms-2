import { useEffect, useRef, useState } from 'react';
import { AlertTriangle } from 'lucide-react';
import type { DiagramDriver, DriverEditorProps, DriverViewProps, ValidateResult } from '../types';
import { clampSource, DIAGRAM_MAX_SOURCE_BYTES } from '../DiagramNode';

let mermaidPromise: Promise<typeof import('mermaid').default> | null = null;
function getMermaid() {
  if (!mermaidPromise) {
    mermaidPromise = import('mermaid').then((m) => {
      m.default.initialize({ startOnLoad: false, securityLevel: 'strict', theme: 'default' });
      return m.default;
    });
  }
  return mermaidPromise;
}

async function validate(source: string): Promise<ValidateResult> {
  const trimmed = source.trim();
  if (trimmed.length === 0) return { ok: true };
  try {
    const m = await getMermaid();
    await m.parse(trimmed);
    return { ok: true };
  } catch (e: unknown) {
    const msg = e instanceof Error ? e.message : String(e);
    return { ok: false, error: msg };
  }
}

function MermaidEditor({ source, version, onChange, onClose }: DriverEditorProps) {
  void version;
  // TODO(post-task-8): useState snapshots source at mount; remote Y.js edits
  // during this editor's session do NOT re-sync local. Task 8 awareness lock
  // makes this rare (only one editor per node at a time), but on lock recovery
  // or race, local can clobber remote. Consider mount-time baseline guard.
  const [local, setLocal] = useState(source);
  const [error, setError] = useState<string | null>(null);
  const previewRef = useRef<HTMLDivElement | null>(null);
  const idRef = useRef<string>(`mmd-edit-${Math.random().toString(36).slice(2, 10)}`);
  const wrapperRef = useRef<HTMLDivElement | null>(null);
  const onChangeRef = useRef(onChange);
  useEffect(() => { onChangeRef.current = onChange; }, [onChange]);

  useEffect(() => {
    wrapperRef.current?.focus();
  }, []);

  // Debounce 300ms: push ke parent + re-render preview.
  useEffect(() => {
    let cancelled = false;
    const t = setTimeout(async () => {
      if (cancelled) return;
      onChangeRef.current(local);
      const trimmed = local.trim();
      if (trimmed.length === 0) {
        setError(null);
        return;
      }
      try {
        const m = await getMermaid();
        if (cancelled) return;
        await m.parse(trimmed);
        if (cancelled) return;
        const { svg } = await m.render(idRef.current, trimmed);
        if (cancelled || !previewRef.current) return;
        previewRef.current.innerHTML = svg;
        setError(null);
      } catch (e: unknown) {
        if (cancelled) return;
        setError(e instanceof Error ? e.message : String(e));
      }
    }, 300);
    return () => { cancelled = true; clearTimeout(t); };
  }, [local]);

  return (
    <div
      ref={wrapperRef}
      tabIndex={-1}
      onKeyDown={(e) => {
        if (e.key === 'Escape') {
          e.preventDefault();
          onChange(local);
          onClose();
        }
      }}
      className="border border-border rounded-md overflow-hidden outline-none"
    >
      <div className="flex items-center justify-between border-b border-border px-3 py-2 bg-muted/40">
        <span className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
          Mermaid diagram
        </span>
        <button
          type="button"
          onClick={() => { onChange(local); onClose(); }}
          className="text-xs px-2 py-1 rounded bg-primary text-primary-foreground hover:opacity-90"
        >
          Selesai
        </button>
      </div>
      <div className="grid grid-cols-1 md:grid-cols-2 gap-0">
        <div className="border-r border-border">
          <textarea
            value={local}
            onChange={(e) => setLocal(clampSource(e.target.value, DIAGRAM_MAX_SOURCE_BYTES))}
            spellCheck={false}
            className="w-full h-72 p-3 font-mono text-xs bg-background outline-none resize-none"
            placeholder="flowchart TD&#10;  A --> B"
          />
        </div>
        <div className="p-3 min-h-72 overflow-auto bg-muted/10">
          {error ? (
            <div className="text-xs text-destructive flex items-start gap-2">
              <AlertTriangle className="w-3.5 h-3.5 mt-0.5 shrink-0" />
              <div className="whitespace-pre-wrap flex-1">Sintaks Mermaid tidak valid{'\n'}{error}</div>
            </div>
          ) : local.trim().length === 0 ? (
            <div className="text-xs text-muted-foreground italic">
              Tulis kode Mermaid di kiri…
            </div>
          ) : (
            <div ref={previewRef} className="sp3-mermaid-svg flex justify-center" />
          )}
        </div>
      </div>
    </div>
  );
}

function MermaidView({ source, version }: DriverViewProps) {
  void version;
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [error, setError] = useState<string | null>(null);
  const idRef = useRef<string>(
    `mmd-${Math.random().toString(36).slice(2, 10)}`,
  );

  useEffect(() => {
    let cancelled = false;
    const trimmed = source.trim();
    if (trimmed.length === 0) {
      setError(null);
      return;
    }
    (async () => {
      try {
        const m = await getMermaid();
        const { svg } = await m.render(idRef.current, trimmed);
        if (cancelled || !containerRef.current) return;
        containerRef.current.innerHTML = svg;
        setError(null);
      } catch (e: unknown) {
        if (cancelled) return;
        setError(e instanceof Error ? e.message : String(e));
      }
    })();
    return () => { cancelled = true; };
  }, [source]);

  if (source.trim().length === 0) {
    return (
      <div className="text-sm text-muted-foreground italic">
        Diagram kosong. Klik Edit untuk menambah kode Mermaid.
      </div>
    );
  }

  if (error) {
    return (
      <div className="text-sm text-destructive flex items-start gap-2">
        <AlertTriangle className="w-4 h-4 mt-0.5 shrink-0" />
        <div className="flex-1">
          Diagram tidak valid — klik Edit untuk perbaiki.
          <details className="mt-1 text-xs">
            <summary className="cursor-pointer">Detail kesalahan</summary>
            <span className="font-mono">{error}</span>
          </details>
        </div>
      </div>
    );
  }

  return (
    <div
      ref={containerRef}
      role="img"
      aria-label="Diagram Mermaid"
      className="sp3-mermaid-svg flex justify-center"
    />
  );
}

const driver: DiagramDriver = {
  kind: 'mermaid',
  label: 'Mermaid',
  iconName: 'Workflow',
  defaultSource: 'flowchart TD\n  A[Mulai] --> B[Selesai]\n',
  validate: undefined,
  View: MermaidView,
  Editor: MermaidEditor,
};

export const validateMermaid = validate;
export default driver;
