import { useCallback, useEffect, useRef, useState } from 'react';
import { AlertTriangle, Save, LogOut, X, Check } from 'lucide-react';
import type { DiagramDriver, DriverEditorProps, DriverViewProps } from '../types';

const DEFAULT_DRAWIO_XML =
  '<mxfile><diagram id="default" name="Page-1"><mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/></root></mxGraphModel></diagram></mxfile>';

const EMBED_URL = 'https://embed.diagrams.net/?embed=1&proto=json&spin=1&modified=unsavedChanges';
const INIT_TIMEOUT_MS = 15_000;

interface DrawioMessage {
  event?: string;
  xml?: string;
  data?: string;
}

function DrawioView({ preview }: DriverViewProps) {
  if (!preview || preview.trim().length === 0) {
    return (
      <div className="text-sm text-muted-foreground italic">
        Diagram belum di-render. Klik Edit + Save untuk regenerate.
      </div>
    );
  }
  // Drawio export returns a data URL (e.g., data:image/svg+xml;base64,...).
  // Defense: only render if it's actually a data URL or http(s) URL.
  const isSafeSrc = /^(data:image\/(svg\+xml|png);|https?:\/\/)/.test(preview);
  if (!isSafeSrc) {
    return (
      <div className="text-sm text-destructive italic">
        Format preview tidak dikenali. Klik Edit + Save untuk regenerate.
      </div>
    );
  }
  return (
    <div className="sp3-drawio-svg flex justify-center">
      <img
        src={preview}
        alt="Drawio diagram"
        className="max-w-full h-auto"
      />
    </div>
  );
}

function DrawioEditor({ source, version, onChange, onClose }: DriverEditorProps) {
  void version;
  const wrapperRef = useRef<HTMLDivElement | null>(null);
  const iframeRef = useRef<HTMLIFrameElement | null>(null);
  const onChangeRef = useRef(onChange);
  const previewRef = useRef<string>('');
  const xmlRef = useRef<string>(source);
  const dirtyRef = useRef(false);
  const pendingExitAfterExportRef = useRef(false);
  const [iframeError, setIframeError] = useState<string | null>(null);
  const [iframeReady, setIframeReady] = useState(false);
  const [savedIndicator, setSavedIndicator] = useState(false);
  const [iframeKey, setIframeKey] = useState(0);

  useEffect(() => { onChangeRef.current = onChange; }, [onChange]);

  // Init timeout — if no 'init' event arrives, show error.
  useEffect(() => {
    if (iframeReady) return;
    const t = window.setTimeout(() => {
      if (!iframeReady) setIframeError('Editor drawio gagal dimuat. Cek koneksi internet.');
    }, INIT_TIMEOUT_MS);
    return () => window.clearTimeout(t);
  }, [iframeReady]);

  // postMessage handler.
  useEffect(() => {
    function onMessage(e: MessageEvent) {
      if (e.origin !== 'https://embed.diagrams.net') return;
      if (e.source !== iframeRef.current?.contentWindow) return;
      let msg: DrawioMessage | null = null;
      try {
        msg = typeof e.data === 'string' ? JSON.parse(e.data) as DrawioMessage : (e.data as DrawioMessage);
      } catch {
        return;
      }
      if (!msg || typeof msg !== 'object' || !msg.event) return;

      if (msg.event === 'init') {
        setIframeReady(true);
        iframeRef.current?.contentWindow?.postMessage(
          JSON.stringify({ action: 'load', xml: source }),
          '*',
        );
      } else if (msg.event === 'save' || msg.event === 'autosave') {
        // Drawio's internal save signal — treat as dirty marker, do NOT auto-persist.
        dirtyRef.current = true;
      } else if (msg.event === 'export') {
        // Response to our explicit 'export' request — contains XML and SVG.
        const xml = msg.xml ?? '';
        const svg = msg.data ?? '';
        if (!xml && !svg) {
          // eslint-disable-next-line no-console
          console.warn('[drawio] export response missing both xml and svg, skipping persist');
          return;
        }
        if (xml) xmlRef.current = xml;
        if (svg) previewRef.current = svg;
        onChangeRef.current(xml || source, { preview: svg });
        dirtyRef.current = false;
        setSavedIndicator(true);
        window.setTimeout(() => setSavedIndicator(false), 1500);
        if (pendingExitAfterExportRef.current) {
          pendingExitAfterExportRef.current = false;
          onClose();
        }
      }
    }
    window.addEventListener('message', onMessage);
    return () => window.removeEventListener('message', onMessage);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [source]);

  // Auto-focus wrapper for Esc.
  useEffect(() => { wrapperRef.current?.focus(); }, []);

  const requestExport = useCallback(() => {
    iframeRef.current?.contentWindow?.postMessage(
      JSON.stringify({ action: 'export', format: 'xmlsvg', xml: 1 }),
      '*',
    );
  }, []);

  const handleSave = useCallback(() => {
    if (!iframeReady) return;
    pendingExitAfterExportRef.current = false;
    requestExport();
  }, [iframeReady, requestExport]);

  const handleSaveExit = useCallback(() => {
    if (!iframeReady) {
      onClose();
      return;
    }
    if (!dirtyRef.current && xmlRef.current === source) {
      onClose();
      return;
    }
    pendingExitAfterExportRef.current = true;
    requestExport();
    // Watchdog: if export response never arrives in 10s, exit anyway so user isn't stuck.
    window.setTimeout(() => {
      if (pendingExitAfterExportRef.current) {
        pendingExitAfterExportRef.current = false;
        // eslint-disable-next-line no-console
        console.warn('[drawio] export response timeout, exiting anyway');
        onClose();
      }
    }, 10_000);
  }, [iframeReady, onClose, requestExport, source]);

  const handleClose = useCallback(() => {
    if (dirtyRef.current) {
      const proceed = window.confirm('Ada perubahan yang belum disimpan. Tutup tanpa simpan?');
      if (!proceed) return;
    }
    onClose();
  }, [onClose]);

  const handleRetry = useCallback(() => {
    setIframeError(null);
    setIframeReady(false);
    setIframeKey((k) => k + 1);  // forces React to remount the <iframe>
  }, []);

  if (iframeError) {
    return (
      <div className="fixed inset-0 z-[10000] flex flex-col items-center justify-center bg-background p-8">
        <div className="flex items-start gap-2 text-destructive max-w-md">
          <AlertTriangle className="w-5 h-5 mt-0.5 shrink-0" />
          <div className="flex-1">
            {iframeError}
            <div className="mt-3 flex gap-2">
              <button
                type="button"
                onClick={handleRetry}
                className="text-xs px-3 py-1.5 rounded border border-border bg-background hover:bg-muted"
              >
                Coba lagi
              </button>
              <button
                type="button"
                onClick={onClose}
                className="text-xs px-3 py-1.5 rounded border border-border bg-background hover:bg-muted"
              >
                Tutup
              </button>
            </div>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div
      ref={wrapperRef}
      tabIndex={-1}
      onKeyDown={(e) => {
        if (e.key === 'Escape') {
          e.preventDefault();
          handleClose();
        }
      }}
      role="dialog"
      aria-modal="true"
      className="fixed inset-0 z-[10000] flex flex-col bg-background outline-none"
    >
      <div className="flex items-center justify-between border-b border-border px-3 py-2 bg-muted/40 shrink-0">
        <span className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
          Drawio diagram
        </span>
        <div className="flex items-center gap-2">
          {savedIndicator && (
            <span className="text-xs text-green-700 flex items-center gap-1">
              <Check className="w-3.5 h-3.5" />
              Tersimpan
            </span>
          )}
          <button
            type="button"
            onClick={handleSave}
            disabled={!iframeReady}
            className="text-xs px-3 py-1.5 rounded border border-border bg-background hover:bg-muted disabled:opacity-50 flex items-center gap-1.5"
            title="Simpan tanpa keluar"
          >
            <Save className="w-3.5 h-3.5" />
            Save
          </button>
          <button
            type="button"
            onClick={handleSaveExit}
            disabled={!iframeReady}
            className="text-xs px-3 py-1.5 rounded bg-primary text-primary-foreground hover:opacity-90 disabled:opacity-50 flex items-center gap-1.5"
            title="Simpan dan tutup"
          >
            <LogOut className="w-3.5 h-3.5" />
            Save &amp; Exit
          </button>
          <button
            type="button"
            onClick={handleClose}
            className="text-xs px-3 py-1.5 rounded border border-border bg-background hover:bg-muted text-destructive flex items-center gap-1.5"
            title="Tutup tanpa menyimpan"
          >
            <X className="w-3.5 h-3.5" />
            Close
          </button>
        </div>
      </div>
      <div className="flex-1 min-h-0 relative">
        {!iframeReady && (
          <div className="absolute inset-0 flex items-center justify-center text-sm text-muted-foreground bg-background/80 z-10">
            Memuat editor drawio…
          </div>
        )}
        <iframe
          key={iframeKey}
          ref={iframeRef}
          src={EMBED_URL}
          title="Drawio editor"
          className="w-full h-full border-0"
          allow="clipboard-read; clipboard-write"
        />
      </div>
    </div>
  );
}

const driver: DiagramDriver = {
  kind: 'drawio',
  label: 'Drawio',
  iconName: 'Network',
  defaultSource: DEFAULT_DRAWIO_XML,
  validate: undefined,
  View: DrawioView,
  Editor: DrawioEditor,
  maxSourceBytes: 512 * 1024,
};

export default driver;
