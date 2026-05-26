import { Card } from '@/ui/card';

interface Props {
  label: string;
  value: number | string;
  sublabel?: string;
}

export function MetricCard({ label, value, sublabel }: Props) {
  return (
    <Card className="p-4">
      <div className="text-xs uppercase tracking-wide text-muted-foreground">{label}</div>
      <div className="text-3xl font-semibold tabular-nums mt-1">{value}</div>
      {sublabel && (
        <div className="text-xs text-muted-foreground mt-1">{sublabel}</div>
      )}
    </Card>
  );
}
