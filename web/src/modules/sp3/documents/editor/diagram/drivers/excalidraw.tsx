import { useEffect, useRef, useState } from 'react';
import { AlertTriangle } from 'lucide-react';
import type { DiagramDriver, DriverEditorProps, DriverViewProps } from '../types';

// Lazy load Excalidraw module. Cached promise so multiple Excalidraw nodes share the chunk.
let excalidrawPromise: Promise<typeof import('@excalidraw/excalidraw')> | null = null;
function getExcalidraw() {
  if (!excalidrawPromise) {
    excalidrawPromise = import('@excalidraw/excalidraw');
  }
  return excalidrawPromise;
}

interface SceneData {
  elements: readonly unknown[];
  appState: {
    viewBackgroundColor: string;
    gridSize: number | null;
  };
}

function parseSource(source: string): SceneData | { error: string } {
  const trimmed = source.trim();
  if (trimmed.length === 0) {
    return { elements: [], appState: { viewBackgroundColor: '#ffffff', gridSize: null } };
  }
  try {
    const obj = JSON.parse(trimmed);
    if (typeof obj !== 'object' || obj === null) return { error: 'Source bukan objek JSON' };
    const elements = Array.isArray(obj.elements) ? obj.elements : [];
    const appState = (obj.appState && typeof obj.appState === 'object') ? obj.appState : {};
    return {
      elements,
      appState: {
        viewBackgroundColor: typeof appState.viewBackgroundColor === 'string' ? appState.viewBackgroundColor : '#ffffff',
        gridSize: typeof appState.gridSize === 'number' ? appState.gridSize : null,
      },
    };
  } catch (e: unknown) {
    return { error: e instanceof Error ? e.message : String(e) };
  }
}

function ExcalidrawView({ source, version }: DriverViewProps) {
  void version;
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    const parsed = parseSource(source);
    if ('error' in parsed) {
      setError(parsed.error);
      return;
    }
    if (parsed.elements.length === 0) {
      setError(null);
      return;
    }
    (async () => {
      try {
        const mod = await getExcalidraw();
        if (cancelled) return;
        const svg = await mod.exportToSvg({
          elements: parsed.elements as Parameters<typeof mod.exportToSvg>[0]['elements'],
          appState: {
            ...parsed.appState,
            exportBackground: true,
            exportWithDarkMode: false,
          } as Parameters<typeof mod.exportToSvg>[0]['appState'],
          files: {},
        });
        if (cancelled || !containerRef.current) return;
        // exportToSvg returns an SVGSVGElement. Force max-width + auto-height for resize fit.
        svg.setAttribute('style', 'max-width: 100%; height: auto;');
        containerRef.current.innerHTML = '';
        containerRef.current.appendChild(svg);
        setError(null);
      } catch (e: unknown) {
        if (cancelled) return;
        setError(e instanceof Error ? e.message : String(e));
      }
    })();
    return () => { cancelled = true; };
  }, [source]);

  const parsed = parseSource(source);
  if ('error' in parsed) {
    return (
      <div className="text-sm text-destructive flex items-start gap-2">
        <AlertTriangle className="w-4 h-4 mt-0.5 shrink-0" />
        <div className="flex-1">
          Data diagram tidak valid.
          <details className="mt-1 text-xs">
            <summary className="cursor-pointer">Detail kesalahan</summary>
            <span className="font-mono">{parsed.error}</span>
          </details>
        </div>
      </div>
    );
  }

  if (parsed.elements.length === 0) {
    return (
      <div className="text-sm text-muted-foreground italic">
        Diagram kosong. Klik Edit untuk menggambar.
      </div>
    );
  }

  if (error) {
    return (
      <div className="text-sm text-destructive flex items-start gap-2">
        <AlertTriangle className="w-4 h-4 mt-0.5 shrink-0" />
        <div className="flex-1">
          Diagram gagal di-render.
          <details className="mt-1 text-xs">
            <summary className="cursor-pointer">Detail kesalahan</summary>
            <span className="font-mono">{error}</span>
          </details>
        </div>
      </div>
    );
  }

  return <div ref={containerRef} className="sp3-excalidraw-svg flex justify-center" />;
}

// Editor stub for now; Task 3 implements real one.
function ExcalidrawEditorStub({ onClose }: DriverEditorProps) {
  return (
    <div className="p-4 text-sm text-muted-foreground">
      Editor Excalidraw belum diimplementasi (Task 3).
      <button type="button" className="ml-2 underline" onClick={onClose}>Tutup</button>
    </div>
  );
}

const driver: DiagramDriver = {
  kind: 'excalidraw',
  label: 'Excalidraw',
  iconName: 'Pencil',
  defaultSource: JSON.stringify({
    elements: [],
    appState: { viewBackgroundColor: '#ffffff', gridSize: null },
  }),
  validate: undefined,
  View: ExcalidrawView,
  Editor: ExcalidrawEditorStub,
  maxSourceBytes: 256 * 1024,
};

export default driver;
