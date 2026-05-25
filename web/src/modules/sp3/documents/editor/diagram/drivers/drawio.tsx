import { AlertTriangle } from 'lucide-react';
import DOMPurify from 'dompurify';
import type { DiagramDriver, DriverEditorProps, DriverViewProps } from '../types';

const DEFAULT_DRAWIO_XML =
  '<mxfile><diagram id="default" name="Page-1"><mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/></root></mxGraphModel></diagram></mxfile>';

function DrawioView({ preview }: DriverViewProps) {
  if (!preview || preview.trim().length === 0) {
    return (
      <div className="text-sm text-muted-foreground italic">
        Diagram belum di-render. Klik Edit + Save untuk regenerate.
      </div>
    );
  }
  const sanitized = DOMPurify.sanitize(preview, {
    USE_PROFILES: { svg: true, svgFilters: true },
  });
  return (
    <div
      className="sp3-drawio-svg flex justify-center"
      dangerouslySetInnerHTML={{ __html: sanitized }}
    />
  );
}

// Stub Editor; Task 4 implements iframe + postMessage protocol.
function DrawioEditorStub({ onClose }: DriverEditorProps) {
  return (
    <div className="fixed inset-0 z-50 flex flex-col bg-background p-8">
      <div className="flex items-start gap-2 text-destructive max-w-md">
        <AlertTriangle className="w-5 h-5 mt-0.5 shrink-0" />
        <div className="flex-1">
          Editor Drawio belum diimplementasi (Task 4).
          <button type="button" onClick={onClose} className="ml-2 underline">
            Tutup
          </button>
        </div>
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
  Editor: DrawioEditorStub,
  maxSourceBytes: 512 * 1024,
};

export default driver;
