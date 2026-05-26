import { NodeViewWrapper, NodeViewContent, type NodeViewProps } from '@tiptap/react';
import { useCallback, useRef, useEffect, useState } from 'react';

const MIN_PCT = 10;

interface ChildInfo {
  pos: number; // ProseMirror position of this column child
  width: number | null;
}

/**
 * NodeView for the `columns` container. Renders children via NodeViewContent
 * (TipTap-managed contentDOM) and overlays absolute-positioned drag handles
 * between adjacent columns. Pointer drag updates both flanking columns'
 * `width` attrs via a single ProseMirror transaction → Yjs syncs atomically.
 */
export function ColumnsNodeView({ node, editor, getPos }: NodeViewProps) {
  const wrapperRef = useRef<HTMLDivElement | null>(null);
  const [dragging, setDragging] = useState<{
    leftIdx: number;
    startX: number;
    leftStart: number;
    rightStart: number;
    totalPct: number;
  } | null>(null);

  // Collect child column info from the live node.
  const children: ChildInfo[] = [];
  let pos = (getPos() ?? 0) + 1; // +1 to step inside parent
  node.forEach((child) => {
    if (child.type.name === 'column') {
      children.push({ pos, width: (child.attrs as { width: number | null }).width });
    }
    pos += child.nodeSize;
  });

  // Compute effective % widths: explicit widths use their attr value;
  // implicit columns share the leftover equally.
  const total = 100;
  const explicit = children.map((c) => c.width).filter((w): w is number => w != null);
  const explicitSum = explicit.reduce((a, b) => a + b, 0);
  const implicitCount = children.length - explicit.length;
  const implicitShare = implicitCount > 0 ? Math.max(0, (total - explicitSum) / implicitCount) : 0;
  const effective = children.map((c) => (c.width != null ? c.width : implicitShare));

  const onPointerDown = useCallback(
    (leftIdx: number) => (e: React.PointerEvent) => {
      e.preventDefault();
      (e.target as HTMLElement).setPointerCapture(e.pointerId);
      setDragging({
        leftIdx,
        startX: e.clientX,
        leftStart: effective[leftIdx],
        rightStart: effective[leftIdx + 1],
        totalPct: effective[leftIdx] + effective[leftIdx + 1],
      });
    },
    [effective],
  );

  useEffect(() => {
    if (!dragging) return;
    const wrapper = wrapperRef.current;
    if (!wrapper) return;
    const containerPx = wrapper.getBoundingClientRect().width;

    function onMove(e: PointerEvent) {
      if (!dragging) return;
      const deltaPx = e.clientX - dragging.startX;
      const deltaPct = (deltaPx / containerPx) * 100;
      let nextLeft = dragging.leftStart + deltaPct;
      let nextRight = dragging.rightStart - deltaPct;
      if (nextLeft < MIN_PCT) {
        nextLeft = MIN_PCT;
        nextRight = dragging.totalPct - MIN_PCT;
      } else if (nextRight < MIN_PCT) {
        nextRight = MIN_PCT;
        nextLeft = dragging.totalPct - MIN_PCT;
      }
      const tr = editor.state.tr;
      const leftPos = children[dragging.leftIdx].pos;
      const rightPos = children[dragging.leftIdx + 1].pos;
      tr.setNodeAttribute(leftPos, 'width', Math.round(nextLeft * 100) / 100);
      tr.setNodeAttribute(rightPos, 'width', Math.round(nextRight * 100) / 100);
      editor.view.dispatch(tr);
    }
    function onUp() {
      setDragging(null);
    }
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
    return () => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
    };
  }, [dragging, editor, children]);

  return (
    <NodeViewWrapper
      as="div"
      className="sp3-columns"
      ref={wrapperRef}
      data-sp3-columns=""
    >
      {/* ProseMirror children rendered through NodeViewContent — the column
          DOMs come from each ColumnNode's renderHTML which sets flex style. */}
      <NodeViewContent />
      {/* Overlay drag handles, positioned based on cumulative width percentage. */}
      {effective.slice(0, -1).map((_, leftIdx) => {
        const leftCumulative = effective.slice(0, leftIdx + 1).reduce((a, b) => a + b, 0);
        return (
          <div
            key={leftIdx}
            className="sp3-column-handle"
            data-dragging={dragging?.leftIdx === leftIdx ? 'true' : undefined}
            onPointerDown={onPointerDown(leftIdx)}
            contentEditable={false}
            style={{
              position: 'absolute',
              top: 0,
              bottom: 0,
              left: `calc(${leftCumulative}% - 3px)`,
              width: 6,
              zIndex: 2,
            }}
          />
        );
      })}
    </NodeViewWrapper>
  );
}
