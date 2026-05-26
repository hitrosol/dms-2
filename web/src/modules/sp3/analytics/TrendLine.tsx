import { LineChart, Line, XAxis, YAxis, Tooltip, ResponsiveContainer, CartesianGrid } from 'recharts';
import { Card } from '@/ui/card';
import type { DayCount } from '@/api/sp3-analytics';

interface Props {
  title: string;
  data: DayCount[];
  /** Day window — used to pad missing days with zero so the chart is continuous. */
  from: string;
  to: string;
  height?: number;
}

/** Pad sparse `data` (only days with activity) to one entry per day in [from, to). */
function densify(data: DayCount[], from: string, to: string): DayCount[] {
  const byDate = new Map(data.map((d) => [d.date, d.count]));
  const result: DayCount[] = [];
  const start = new Date(from);
  const end = new Date(to);
  const cur = new Date(start.getFullYear(), start.getMonth(), start.getDate());
  while (cur < end) {
    const iso = `${cur.getFullYear()}-${String(cur.getMonth() + 1).padStart(2, '0')}-${String(cur.getDate()).padStart(2, '0')}`;
    result.push({ date: iso, count: byDate.get(iso) ?? 0 });
    cur.setDate(cur.getDate() + 1);
  }
  return result;
}

export function TrendLine({ title, data, from, to, height = 220 }: Props) {
  const series = densify(data, from, to);
  const hasAny = series.some((d) => d.count > 0);
  return (
    <Card className="p-4">
      <div className="text-sm font-medium mb-2">{title}</div>
      {!hasAny ? (
        <div className="text-sm text-muted-foreground py-8 text-center">Belum ada data</div>
      ) : (
        <ResponsiveContainer width="100%" height={height}>
          <LineChart data={series}>
            <CartesianGrid strokeDasharray="3 3" opacity={0.3} />
            <XAxis dataKey="date" tick={{ fontSize: 11 }} />
            <YAxis allowDecimals={false} tick={{ fontSize: 11 }} />
            <Tooltip />
            <Line type="monotone" dataKey="count" stroke="#6366f1" strokeWidth={2} dot={false} />
          </LineChart>
        </ResponsiveContainer>
      )}
    </Card>
  );
}
