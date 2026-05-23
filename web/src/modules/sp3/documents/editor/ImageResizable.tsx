import { useCallback, useEffect, useRef, useState, type CSSProperties } from 'react';
import Image from '@tiptap/extension-image';
import { ReactNodeViewRenderer, NodeViewWrapper, type NodeViewProps } from '@tiptap/react';
import {
  AlignLeft, AlignCenter, AlignRight, Trash2,
} from 'lucide-react';
import { cn } from '@/lib/utils';

const MIN_WIDTH = 80;

type Align = 'left' | 'center' | 'right';

const ALIGN_JUSTIFY: Record<Align, CSSProperties['justifyContent']> = {
  left: 'flex-start',
  center: 'center',
  right: 'flex-end',
};

/**
 * Image extension with:
 *   - `width` (px) — drag-handle resize
 *   - `align` ('left' | 'center' | 'right') — block-level alignment
 *   - `caption` (string) — figcaption-style text below image
 *
 * NodeView renders a floating toolbar (Notion-style) above the selected
 * image with alignment + delete actions, plus a caption input below.
 */
export const ResizableImage = Image.extend({
  addAttributes() {
    return {
      ...this.parent?.(),
      width: {
        default: null,
        parseHTML: (el) => {
          const v = el.getAttribute('width') || (el as HTMLImageElement).style.width;
          if (!v) return null;
          const n = parseInt(v, 10);
          return Number.isFinite(n) ? n : null;
        },
        renderHTML: (attrs) => {
          if (attrs.width == null) return {};
          return { width: String(attrs.width), style: `width: ${attrs.width}px; height: auto;` };
        },
      },
      align: {
        default: 'center',
        parseHTML: (el) => el.getAttribute('data-align') || 'center',
        renderHTML: (attrs) => (attrs.align ? { 'data-align': attrs.align } : {}),
      },
      caption: {
        default: '',
        parseHTML: (el) => el.getAttribute('data-caption') || '',
        renderHTML: (attrs) => (attrs.caption ? { 'data-caption': attrs.caption } : {}),
      },
    };
  },

  addNodeView() {
    return ReactNodeViewRenderer(ImageNodeView);
  },
});

function ImageNodeView({ node, updateAttributes, deleteNode, selected, editor }: NodeViewProps) {
  const imgRef = useRef<HTMLImageElement | null>(null);
  const initialWidth = (node.attrs.width as number | null) ?? null;
  const [width, setWidth] = useState<number | null>(initialWidth);
  const draggingRef = useRef<{ startX: number; startWidth: number } | null>(null);
  const editable = editor.isEditable;

  const align = ((node.attrs.align as string) || 'center') as Align;
  const caption = (node.attrs.caption as string) || '';
  const src = node.attrs.src as string;
  const alt = (node.attrs.alt as string) || '';

  // Caption local edit state — committed to attrs on blur.
  const [captionEditing, setCaptionEditing] = useState(false);
  const [captionDraft, setCaptionDraft] = useState(caption);
  useEffect(() => { setCaptionDraft(caption); }, [caption]);

  useEffect(() => {
    setWidth((node.attrs.width as number | null) ?? null);
  }, [node.attrs.width]);

  const onPointerDown = useCallback((e: React.PointerEvent<HTMLDivElement>) => {
    if (!editable) return;
    e.preventDefault();
    e.stopPropagation();
    const img = imgRef.current;
    const startWidth = width ?? img?.getBoundingClientRect().width ?? 0;
    draggingRef.current = { startX: e.clientX, startWidth };
    (e.target as HTMLElement).setPointerCapture(e.pointerId);
  }, [editable, width]);

  const onPointerMove = useCallback((e: React.PointerEvent<HTMLDivElement>) => {
    const drag = draggingRef.current;
    if (!drag) return;
    const next = Math.max(MIN_WIDTH, Math.round(drag.startWidth + (e.clientX - drag.startX)));
    setWidth(next);
  }, []);

  const onPointerUp = useCallback((e: React.PointerEvent<HTMLDivElement>) => {
    const drag = draggingRef.current;
    if (!drag) return;
    draggingRef.current = null;
    try { (e.target as HTMLElement).releasePointerCapture(e.pointerId); } catch { /* ignore */ }
    if (width !== null && width !== drag.startWidth) {
      updateAttributes({ width });
    }
  }, [updateAttributes, width]);

  const setAlign = (a: Align) => updateAttributes({ align: a });
  const commitCaption = () => {
    setCaptionEditing(false);
    if (captionDraft !== caption) updateAttributes({ caption: captionDraft });
  };

  const showToolbar = editable && selected;
  const showHandle = editable && (selected || width !== null);
  const showCaption = caption !== '' || captionEditing || selected;

  return (
    <NodeViewWrapper
      as="div"
      className="my-3 flex"
      style={{ justifyContent: ALIGN_JUSTIFY[align] }}
    >
      <figure
        className={cn(
          'relative inline-block max-w-full m-0',
          selected && editable && 'outline outline-2 outline-primary rounded-md',
        )}
        style={width ? { width: `${width}px` } : undefined}
      >
        {showToolbar && (
          <div className="absolute -top-9 left-1/2 -translate-x-1/2 flex items-center gap-0.5 bg-popover border border-border rounded-md shadow-md p-1 z-10">
            <ToolbarButton active={align === 'left'} onClick={() => setAlign('left')} title="Rata kiri">
              <AlignLeft className="w-3.5 h-3.5" />
            </ToolbarButton>
            <ToolbarButton active={align === 'center'} onClick={() => setAlign('center')} title="Rata tengah">
              <AlignCenter className="w-3.5 h-3.5" />
            </ToolbarButton>
            <ToolbarButton active={align === 'right'} onClick={() => setAlign('right')} title="Rata kanan">
              <AlignRight className="w-3.5 h-3.5" />
            </ToolbarButton>
            <div className="w-px h-5 bg-border mx-0.5" />
            <ToolbarButton onClick={() => deleteNode()} title="Hapus gambar" destructive>
              <Trash2 className="w-3.5 h-3.5" />
            </ToolbarButton>
          </div>
        )}

        <img
          ref={imgRef}
          src={src}
          alt={alt}
          draggable={false}
          className="rounded-md max-w-full h-auto block"
          style={width ? { width: `${width}px`, height: 'auto' } : undefined}
        />

        {showHandle && (
          <div
            role="slider"
            aria-label="Resize gambar"
            aria-valuenow={width ?? 0}
            aria-valuemin={MIN_WIDTH}
            onPointerDown={onPointerDown}
            onPointerMove={onPointerMove}
            onPointerUp={onPointerUp}
            onPointerCancel={onPointerUp}
            className="absolute -right-1 -bottom-1 w-3 h-3 rounded-sm bg-primary border-2 border-background cursor-se-resize shadow-sm z-10"
          />
        )}

        {showCaption && (
          captionEditing && editable ? (
            <input
              autoFocus
              value={captionDraft}
              onChange={(e) => setCaptionDraft(e.target.value)}
              onBlur={commitCaption}
              onKeyDown={(e) => {
                if (e.key === 'Enter') { e.preventDefault(); (e.target as HTMLInputElement).blur(); }
                if (e.key === 'Escape') { setCaptionDraft(caption); setCaptionEditing(false); }
              }}
              placeholder="Tulis caption gambar..."
              className="mt-2 w-full text-center text-xs text-muted-foreground italic bg-transparent border-0 focus:outline-none focus:ring-0 focus:border-b focus:border-border"
            />
          ) : (
            <figcaption
              onClick={() => editable && setCaptionEditing(true)}
              className={cn(
                'mt-2 text-center text-xs italic',
                caption ? 'text-foreground/70' : 'text-muted-foreground/60',
                editable && 'cursor-text hover:text-foreground/80',
              )}
            >
              {caption || (editable ? 'Klik untuk tambah caption' : '')}
            </figcaption>
          )
        )}
      </figure>
    </NodeViewWrapper>
  );
}

function ToolbarButton({
  active, onClick, title, destructive, children,
}: {
  active?: boolean;
  onClick: () => void;
  title: string;
  destructive?: boolean;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      title={title}
      aria-label={title}
      className={cn(
        'h-7 w-7 flex items-center justify-center rounded-sm transition-colors',
        active ? 'bg-accent text-accent-foreground' : 'hover:bg-muted',
        destructive && 'text-destructive hover:text-destructive',
      )}
    >
      {children}
    </button>
  );
}
