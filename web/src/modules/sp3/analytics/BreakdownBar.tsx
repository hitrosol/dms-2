import { BarChart, Bar, XAxis, YAxis, Tooltip, ResponsiveContainer, Cell } from 'recharts';
import { Card } from '@/ui/card';

interface Props {
  title: string;
  /** Map of label → count. Renders sorted desc. */
  data: Record<string, number>;
  /** Optional preferred order of keys; missing keys fall back to count-desc. */
  order?: string[];
  height?: number;
}

const PALETTE = ['#6366f1', '#8b5cf6', '#ec4899', '#f59e0b', '#10b981', '#06b6d4', '#94a3b8'];

export function BreakdownBar({ title, data, order, height = 220 }: Props) {
  const entries = Object.entries(data ?? {});
  const sorted = order
    ? [...entries].sort(([a], [b]) => {
        const ai = order.indexOf(a); const bi = order.indexOf(b);
        if (ai === -1 && bi === -1) return 0;
        if (ai === -1) return 1;
        if (bi === -1) return -1;
        return ai - bi;
      })
    : entries.sort((a, b) => b[1] - a[1]);
  const chart = sorted.map(([name, value]) => ({ name, value }));

  return (
    <Card className="p-4">
      <div className="text-sm font-medium mb-2">{title}</div>
      {chart.length === 0 ? (
        <div className="text-sm text-muted-foreground py-8 text-center">Belum ada data</div>
      ) : (
        <ResponsiveContainer width="100%" height={height}>
          <BarChart data={chart} layout="vertical" margin={{ left: 30 }}>
            <XAxis type="number" hide />
            <YAxis type="category" dataKey="name" tick={{ fontSize: 12 }} width={100} />
            <Tooltip />
            <Bar dataKey="value">
              {chart.map((_, i) => (
                <Cell key={i} fill={PALETTE[i % PALETTE.length]} />
              ))}
            </Bar>
          </BarChart>
        </ResponsiveContainer>
      )}
    </Card>
  );
}
