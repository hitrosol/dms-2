import { STATUS_LABELS, type DocumentStatus } from './types';

const COLORS: Record<DocumentStatus, string> = {
  draft:            'bg-gray-100 text-gray-700 border-gray-200',
  in_review:        'bg-blue-100 text-blue-700 border-blue-200',
  pending_approval: 'bg-amber-100 text-amber-800 border-amber-200',
  approved:         'bg-green-100 text-green-700 border-green-200',
  archived:         'bg-slate-200 text-slate-600 border-slate-300',
};

interface Props {
  status: DocumentStatus;
  size?: 'sm' | 'md';
}

export function WorkflowStatusBadge({ status, size = 'md' }: Props) {
  const colorClass = COLORS[status];
  const sizeClass = size === 'sm'
    ? 'text-[10px] px-1.5 py-0.5'
    : 'text-xs px-2 py-0.5';
  return (
    <span
      className={`inline-flex items-center rounded-full border font-medium ${colorClass} ${sizeClass}`}
      title={STATUS_LABELS[status]}
    >
      {STATUS_LABELS[status]}
    </span>
  );
}
