import { Card } from '@/ui/card';
import type { WorkspaceAckRow } from '@/api/sp3-analytics';

interface Props { rows: WorkspaceAckRow[] }

export function WorkspaceAcksTable({ rows }: Props) {
  return (
    <Card className="p-4">
      <div className="text-sm font-medium mb-2">Ack rate per workspace</div>
      {rows.length === 0 ? (
        <div className="text-sm text-muted-foreground py-6 text-center">Belum ada workspace</div>
      ) : (
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b text-left">
              <th className="py-2 font-medium">Workspace</th>
              <th className="py-2 font-medium text-right">Dokumen</th>
              <th className="py-2 font-medium text-right">Rate</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => (
              <tr key={r.workspace_id} className="border-b last:border-0">
                <td className="py-2 truncate">{r.name}</td>
                <td className="py-2 text-right tabular-nums">{r.doc_count}</td>
                <td className="py-2 text-right tabular-nums">{(r.rate * 100).toFixed(0)}%</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Card>
  );
}
