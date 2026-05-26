import StarterKit from '@tiptap/starter-kit';
import Link from '@tiptap/extension-link';
import { DiffNew } from './DiffNewMark';
import TaskList from '@tiptap/extension-task-list';
import { ResizableImage } from './ImageResizable';
import TaskItem from '@tiptap/extension-task-item';
import Table from '@tiptap/extension-table';
import TableRow from '@tiptap/extension-table-row';
import TableCell from '@tiptap/extension-table-cell';
import TableHeader from '@tiptap/extension-table-header';
import Placeholder from '@tiptap/extension-placeholder';
import { SlashCommand } from './SlashCommand';
import { CommentMark } from '../comments/CommentMark';
import { configureSP3Mention } from '../comments/MentionExtension';
import { ColumnsNode } from './layout/ColumnsNode';
import { ColumnNode } from './layout/ColumnNode';
import { DiagramNode } from './diagram/DiagramNode';
import { CollabBridge } from './diagram/collabBridge';
import { PDFNode } from './pdf/PDFNode';
import Collaboration from '@tiptap/extension-collaboration';
import CollaborationCursor from '@tiptap/extension-collaboration-cursor';
import type { Doc as YDoc } from 'yjs';
import type { HocuspocusProvider } from '@hocuspocus/provider';

export const editorExtensions = [
  StarterKit.configure({
    heading: { levels: [1, 2, 3] },
  }),
  Link.configure({
    openOnClick: false,
    autolink: true,
    HTMLAttributes: { rel: 'noopener noreferrer' },
  }),
  ResizableImage.configure({
    inline: false,
    allowBase64: false,
    HTMLAttributes: { class: 'rounded-md max-w-full h-auto' },
  }),
  TaskList,
  TaskItem.configure({ nested: true }),
  Table.configure({ resizable: true }),
  TableRow,
  TableCell,
  TableHeader,
  Placeholder.configure({
    placeholder: ({ node }) => {
      if (node.type.name === 'heading') return 'Heading';
      return 'Tulis "/" untuk perintah, atau mulai mengetik...';
    },
  }),
  SlashCommand,
  DiagramNode,
  PDFNode,
  CommentMark,
  DiffNew,
  ColumnsNode,
  ColumnNode,
  configureSP3Mention(() => 0),
];

// For collab mode, History must be disabled — Yjs owns undo/redo through
// its own UndoManager (provided by the Collaboration extension).
//
// The factory returns the same set of extensions as editorExtensions but with
// StarterKit configured to disable history, plus Collaboration + Cursor.
export function collabExtensions(opts: {
  doc: YDoc;
  provider: HocuspocusProvider;
  user: { id: number; name: string; color: string };
  workspaceId: number;
}) {
  return [
    StarterKit.configure({
      heading: { levels: [1, 2, 3] },
      history: false,
    }),
    Link.configure({
      openOnClick: false,
      autolink: true,
      HTMLAttributes: { rel: 'noopener noreferrer' },
    }),
    ResizableImage.configure({
      inline: false,
      allowBase64: false,
      HTMLAttributes: { class: 'rounded-md max-w-full h-auto' },
    }),
    TaskList,
    TaskItem.configure({ nested: true }),
    Table.configure({ resizable: true }),
    TableRow,
    TableCell,
    TableHeader,
    Placeholder.configure({
      placeholder: ({ node }) => {
        if (node.type.name === 'heading') return 'Heading';
        return 'Tulis "/" untuk perintah, atau mulai mengetik...';
      },
    }),
    SlashCommand,
    DiagramNode,
    PDFNode,
    CommentMark,
    DiffNew,
    ColumnsNode,
    ColumnNode,
    Collaboration.configure({ document: opts.doc }),
    CollaborationCursor.configure({ provider: opts.provider, user: opts.user }),
    CollabBridge.configure({ provider: opts.provider }),
    configureSP3Mention(() => opts.workspaceId),
  ];
}

// publishedExtensions = editorExtensions minus CommentMark (user-biasa never
// sees comment styling in PublishedView).
export const publishedExtensions = editorExtensions.filter((e) => e.name !== 'comment');
