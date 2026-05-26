import { Card } from '@/ui/card';

interface Row {
  key: string | number;
  label: string;
  count: number;
}

interface Props {
  title: string;
  rows: Row[];
  emptyMessage?: string;
}

export function TopList({ title, rows, emptyMessage = 'Belum ada data' }: Props) {
  return (
    <Card className="p-4">
      <div className="text-sm font-medium mb-2">{title}</div>
      {rows.length === 0 ? (
        <div className="text-sm text-muted-foreground py-6 text-center">{emptyMessage}</div>
      ) : (
        <table className="w-full text-sm">
          <tbody>
            {rows.map((r, i) => (
              <tr key={r.key} className="border-b last:border-0">
                <td className="py-1.5 w-6 text-muted-foreground">{i + 1}.</td>
                <td className="py-1.5 truncate">{r.label}</td>
                <td className="py-1.5 w-12 text-right tabular-nums font-medium">{r.count}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Card>
  );
}
