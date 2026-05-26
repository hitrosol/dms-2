import { NodeViewWrapper, NodeViewContent } from '@tiptap/react';

/**
 * NodeView for the `columns` container. Renders all child `column` nodes
 * via NodeViewContent — the ProseMirror DOM serializer handles flex sizing
 * because each `column` carries its own width attr via renderHTML.
 *
 * Drag handles will be added in a follow-up task (see Task 6).
 */
export function ColumnsNodeView() {
  return (
    <NodeViewWrapper
      as="div"
      className="sp3-columns"
      data-sp3-columns=""
    >
      <NodeViewContent />
    </NodeViewWrapper>
  );
}
