import { useState } from 'react';
import { Skeleton } from '@/ui/skeleton';
import { useAnalyticsQuery } from './useAnalyticsQuery';
import type { AnalyticsFilter } from '@/api/sp3-analytics';
import { DateRangePicker } from './DateRangePicker';
import { MetricCard } from './MetricCard';
import { BreakdownBar } from './BreakdownBar';
import { TrendLine } from './TrendLine';
import { TopList } from './TopList';
import { WorkspaceAcksTable } from './WorkspaceAcksTable';

interface Props {
  /** Locks workspace_id filter to a single workspace (per-workspace surface). */
  workspaceId?: number;
}

const TYPE_ORDER = ['kebijakan', 'sop', 'juknis'];
const STATUS_ORDER = ['draft', 'in_review', 'pending_approval', 'approved', 'archived'];
const CATEGORY_ORDER = ['doc', 'workflow', 'comment', 'ack', 'template', 'workspace'];

function defaultRange(): { from: string; to: string } {
  const now = new Date();
  const from = new Date(now);
  from.setDate(now.getDate() - 30);
  const iso = (d: Date) =>
    `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  return { from: `${iso(from)}T00:00:00Z`, to: `${iso(now)}T23:59:59Z` };
}

export function AnalyticsDashboard({ workspaceId }: Props) {
  const [range, setRange] = useState(defaultRange);
  const filter: AnalyticsFilter = {
    workspace_id: workspaceId,
    from: range.from,
    to: range.to,
  };
  const q = useAnalyticsQuery(filter);

  if (q.isLoading) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-10 w-1/2" />
        <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
          {Array.from({ length: 4 }).map((_, i) => <Skeleton key={i} className="h-24" />)}
        </div>
        <Skeleton className="h-56" />
      </div>
    );
  }

  if (q.isError || !q.data) {
    return (
      <div className="rounded-md border bg-destructive/5 border-destructive p-4 text-sm text-destructive">
        Gagal memuat analytics. Pastikan Anda punya akses (drafter+ untuk workspace, atau admin_sp3 untuk global).
      </div>
    );
  }

  const { counts, workflow, ack, activity } = q.data;
  const isGlobal = workspaceId == null;

  return (
    <div className="space-y-6">
      <DateRangePicker from={range.from} to={range.to} onChange={setRange} />

      {/* Count cards */}
      <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
        <MetricCard label="Total Aktif" value={counts.total_active} />
        <MetricCard label="Approved" value={counts.by_status['approved'] ?? 0} />
        <MetricCard
          label="Avg Ack Rate"
          value={`${(ack.workspace_avg_rate * 100).toFixed(0)}%`}
        />
        <MetricCard label="Ack Pending" value={counts.ack_pending_total} />
      </div>

      {/* Trends */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        <TrendLine
          title="Approved per hari"
          data={workflow.approved_per_day}
          from={range.from}
          to={range.to}
        />
        <TrendLine
          title="Aktivitas per hari"
          data={activity.per_day}
          from={range.from}
          to={range.to}
        />
      </div>

      {/* Breakdowns */}
      <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
        <BreakdownBar title="Per Tipe" data={counts.by_type} order={TYPE_ORDER} />
        <BreakdownBar title="Per Status" data={counts.by_status} order={STATUS_ORDER} />
        <BreakdownBar title="Aktivitas per Kategori" data={activity.by_category} order={CATEGORY_ORDER} />
      </div>

      {/* Top lists */}
      <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
        <TopList
          title="Top Approver"
          rows={workflow.top_approvers.map((x) => ({ key: x.user_id, label: x.username, count: x.count }))}
        />
        <TopList
          title="Top Kontributor"
          rows={activity.top_contributors.map((x) => ({ key: x.user_id, label: x.username, count: x.count }))}
        />
        <TopList
          title="Top Pending Ack"
          rows={ack.top_pending_docs.map((d) => ({
            key: d.doc_id,
            label: `${d.title} (${d.eligible} eligible)`,
            count: d.pending,
          }))}
        />
      </div>

      {/* Per-workspace table (global only) */}
      {isGlobal && (
        <WorkspaceAcksTable rows={ack.per_workspace} />
      )}

      {workflow.avg_days_to_approval != null && (
        <div className="text-sm text-muted-foreground text-center">
          Rata-rata waktu approval: <strong>{workflow.avg_days_to_approval.toFixed(1)}</strong> hari
        </div>
      )}
    </div>
  );
}
