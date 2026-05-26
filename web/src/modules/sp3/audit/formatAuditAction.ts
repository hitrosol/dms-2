import type { AuditEntry } from '@/api/sp3-audit';

/**
 * Map an audit action + metadata to a friendly Indonesian sentence.
 * Returns a React-friendly array of segments — { text } | { bold } — so
 * the caller can render bold spans without dangerouslySetInnerHTML.
 */
export type FormatSegment = { text: string } | { bold: string };

interface MetaShape {
  old?: string;
  new?: string;
  from?: string;
  to?: string;
  note?: string;
  title?: string;
  type?: string;
  name?: string;
  slug?: string;
  user_id?: number;
  username?: string;
  role?: string;
  principal_type?: string;
  principal_id?: number;
  emoji?: string;
  snapshot_id?: number;
  anchor_quote?: string;
  changed?: string[];
  hard?: boolean;
}

export function formatAuditAction(entry: AuditEntry): FormatSegment[] {
  const m = (entry.metadata ?? {}) as MetaShape;
  switch (entry.action) {
    case 'doc.create':
      return [{ text: 'membuat dokumen ' }, { bold: m.title ?? '(tanpa judul)' }];
    case 'doc.rename':
      return [
        { text: 'mengubah judul: ' }, { bold: m.old ?? '?' },
        { text: ' → ' }, { bold: m.new ?? '?' },
      ];
    case 'doc.retype':
      return [
        { text: 'mengubah tipe: ' }, { bold: m.old ?? '?' },
        { text: ' → ' }, { bold: m.new ?? '?' },
      ];
    case 'doc.archive':
      return [{ text: 'mengarsipkan dokumen' }];
    case 'doc.restore':
      return [{ text: 'memulihkan dokumen' }];
    case 'workflow.transition': {
      const note = m.note ? ` — "${m.note}"` : '';
      return [
        { text: 'memindahkan ke ' }, { bold: m.to ?? '?' },
        { text: ` (dari ${m.from ?? '?'})${note}` },
      ];
    }
    case 'workspace.create':
      return [{ text: 'membuat workspace ' }, { bold: m.name ?? '(tanpa nama)' }];
    case 'workspace.update':
      return [
        { text: 'mengubah workspace (' },
        { bold: (m.changed ?? []).join(', ') },
        { text: ')' },
      ];
    case 'workspace.delete':
      return [{ text: 'menghapus workspace' }];
    case 'workspace.member.add':
      return [
        { text: 'menambah anggota ' },
        { bold: m.username ?? `#${m.user_id ?? '?'}` },
      ];
    case 'workspace.member.remove':
      return [
        { text: 'menghapus anggota ' },
        { bold: m.username ?? `#${m.user_id ?? '?'}` },
      ];
    case 'workspace.role.grant':
      return [
        { text: 'memberi peran ' }, { bold: m.role ?? '?' },
        { text: ' ke ' }, { bold: m.username ?? `${m.principal_type ?? '?'}#${m.principal_id ?? '?'}` },
      ];
    case 'workspace.role.revoke':
      return [
        { text: 'mencabut peran ' }, { bold: m.role ?? '?' },
        { text: ' dari ' }, { bold: m.username ?? `${m.principal_type ?? '?'}#${m.principal_id ?? '?'}` },
      ];
    case 'comment.create':
      return [{ text: 'membuat komentar' }];
    case 'comment.update':
      return [{ text: 'mengubah komentar' }];
    case 'comment.delete':
      return [{ text: m.hard ? 'menghapus komentar (hard)' : 'menghapus komentar' }];
    case 'comment.resolve':
      return [{ text: 'menyelesaikan komentar' }];
    case 'comment.unresolve':
      return [{ text: 'membuka kembali komentar' }];
    case 'comment.react':
      return [{ text: 'memberi reaksi ' }, { bold: m.emoji ?? '?' }];
    case 'comment.unreact':
      return [{ text: 'mencabut reaksi ' }, { bold: m.emoji ?? '?' }];
    case 'ack.ack':
      return [
        { text: 'ack versi ' },
        { bold: m.snapshot_id ? `#${m.snapshot_id}` : '?' },
      ];
    case 'ack.unack':
      return [
        { text: 'batal ack versi ' },
        { bold: m.snapshot_id ? `#${m.snapshot_id}` : '?' },
      ];
    case 'template.create':
      return [{ text: 'membuat template ' }, { bold: m.name ?? '(tanpa nama)' }];
    case 'template.update':
      return [
        { text: 'mengubah template (' },
        { bold: (m.changed ?? []).join(', ') },
        { text: ')' },
      ];
    case 'template.delete':
      return [{ text: 'menghapus template' }];
    default:
      return [{ text: entry.action }];
  }
}

/**
 * Lightweight relative time formatter in Bahasa Indonesia. Avoids the
 * date-fns dependency which this project doesn't ship with.
 */
export function formatRelativeID(occurredAt: string): string {
  const then = new Date(occurredAt);
  if (isNaN(then.getTime())) return occurredAt;
  const now = new Date();
  const diffSec = Math.floor((now.getTime() - then.getTime()) / 1000);
  if (diffSec < 30) return 'baru saja';
  if (diffSec < 60) return `${diffSec} detik lalu`;
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)} menit lalu`;
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)} jam lalu`;
  if (diffSec < 86400 * 7) return `${Math.floor(diffSec / 86400)} hari lalu`;
  // Beyond a week — show YYYY-MM-DD HH:mm.
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${then.getFullYear()}-${pad(then.getMonth() + 1)}-${pad(then.getDate())} ${pad(then.getHours())}:${pad(then.getMinutes())}`;
}
