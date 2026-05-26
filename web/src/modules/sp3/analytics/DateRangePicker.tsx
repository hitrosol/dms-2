import { Input } from '@/ui/input';
import { Button } from '@/ui/button';

interface Props {
  from: string;        // ISO8601
  to: string;
  onChange: (next: { from: string; to: string }) => void;
}

function isoDay(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

function preset(days: number): { from: string; to: string } {
  const now = new Date();
  const from = new Date(now);
  from.setDate(now.getDate() - days);
  return {
    from: `${isoDay(from)}T00:00:00Z`,
    to:   `${isoDay(now)}T23:59:59Z`,
  };
}

export function DateRangePicker({ from, to, onChange }: Props) {
  return (
    <div className="flex flex-wrap items-end gap-3">
      <div className="space-y-1">
        <label className="text-xs text-muted-foreground">Dari</label>
        <Input
          type="date"
          value={from.slice(0, 10)}
          onChange={(e) => onChange({ from: `${e.target.value}T00:00:00Z`, to })}
        />
      </div>
      <div className="space-y-1">
        <label className="text-xs text-muted-foreground">Sampai</label>
        <Input
          type="date"
          value={to.slice(0, 10)}
          onChange={(e) => onChange({ from, to: `${e.target.value}T23:59:59Z` })}
        />
      </div>
      <div className="flex gap-1">
        <Button variant="outline" size="sm" onClick={() => onChange(preset(7))}>7d</Button>
        <Button variant="outline" size="sm" onClick={() => onChange(preset(30))}>30d</Button>
        <Button variant="outline" size="sm" onClick={() => onChange(preset(90))}>90d</Button>
      </div>
    </div>
  );
}
