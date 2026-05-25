import { useEffect, useRef, useState } from 'react';
import type { DiagramDriver, DriverViewProps, ValidateResult } from '../types';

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
      <div className="text-sm text-destructive">
        ⚠️ Diagram tidak valid — klik Edit untuk perbaiki.
        <details className="mt-1 text-xs">
          <summary className="cursor-pointer">Detail kesalahan</summary>
          <span className="font-mono">{error}</span>
        </details>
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
  Editor: () => null,
};

export const validateMermaid = validate;
export default driver;
