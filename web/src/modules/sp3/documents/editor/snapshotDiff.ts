// Lightweight helpers for the workflow audit diff: turn a TipTap content_json
// document into block-level lines, then run a Myers diff between two such
// lists. The audit view shows what changed between two approved snapshots —
// paragraph granularity is the right unit for human review (line-by-line
// inside a paragraph is too noisy for prose; word-level would need a richer
// renderer than this UI warrants).

import { diffArrays, type ArrayChange } from 'diff';

interface ProseNode {
  type?: string;
  text?: string;
  attrs?: Record<string, unknown>;
  content?: ProseNode[];
}

// Block node types that we surface as their own line in the diff. Inline
// nodes (text, hardBreak, mention, ...) are folded into their parent block.
const BLOCK_TYPES = new Set([
  'paragraph',
  'heading',
  'blockquote',
  'codeBlock',
  'listItem',
  'taskItem',
  'tableRow',
  'horizontalRule',
  'image',
  'diagram',
]);

function textOf(node: ProseNode): string {
  if (node.type === 'text') return node.text ?? '';
  if (node.type === 'hardBreak') return ' ';
  if (!node.content) return '';
  return node.content.map(textOf).join('');
}

function prefixFor(node: ProseNode): string {
  if (node.type === 'heading') {
    const level = Number((node.attrs as { level?: number } | undefined)?.level ?? 1);
    return '#'.repeat(Math.max(1, Math.min(6, level))) + ' ';
  }
  if (node.type === 'listItem' || node.type === 'taskItem') return '• ';
  if (node.type === 'blockquote') return '> ';
  if (node.type === 'codeBlock') return '```\n';
  if (node.type === 'horizontalRule') return '— — —';
  if (node.type === 'image') return '🖼  ';
  if (node.type === 'diagram') return '📈  ';
  return '';
}

function walk(node: ProseNode, out: string[]): void {
  if (node.type && BLOCK_TYPES.has(node.type)) {
    const body = textOf(node).trim();
    const prefix = prefixFor(node);
    if (node.type === 'horizontalRule') {
      out.push(prefix);
    } else if (body || prefix) {
      out.push((prefix + body).trim());
    }
    // For container blocks (listItem holds paragraphs), recurse into nested
    // blocks so siblings still appear as separate diff lines.
    if (node.content) {
      for (const child of node.content) {
        if (child.type && BLOCK_TYPES.has(child.type) && child.type !== node.type) {
          walk(child, out);
        }
      }
    }
    return;
  }
  if (node.content) {
    for (const child of node.content) walk(child, out);
  }
}

/** Flatten a TipTap content_json document to an ordered list of block-level
 *  text lines suitable for diffing. Empty blocks are dropped. */
export function extractBlockLines(content: unknown): string[] {
  if (!content || typeof content !== 'object') return [];
  const out: string[] = [];
  walk(content as ProseNode, out);
  return out;
}

export type DiffSegment = ArrayChange<string>;

/** Run Myers diff on two block-line lists. Each returned segment is a run of
 *  consecutive unchanged / added / removed lines. */
export function diffBlockLines(prev: string[], next: string[]): DiffSegment[] {
  return diffArrays(prev, next);
}
