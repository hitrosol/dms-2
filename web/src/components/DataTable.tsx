import { ReactNode } from 'react';
import {
  Table, TableBody, TableCell, TableHead, TableHeader, TableRow,
} from '@/ui/table';
import { Input } from '@/ui/input';
import { Search } from 'lucide-react';

export interface DataTableColumn<T> {
  key: string;
  header: ReactNode;
  cell: (row: T) => ReactNode;
  className?: string;
}

interface Props<T> {
  columns: DataTableColumn<T>[];
  data: T[];
  rowKey: (row: T) => string | number;
  searchValue?: string;
  onSearchChange?: (v: string) => void;
  searchPlaceholder?: string;
  empty?: ReactNode;
  footer?: ReactNode;
}

export function DataTable<T>(props: Props<T>) {
  const {
    columns, data, rowKey,
    searchValue, onSearchChange, searchPlaceholder = 'Cari...',
    empty, footer,
  } = props;
  const hasSearch = onSearchChange !== undefined;

  return (
    <div>
      {hasSearch && (
        <div className="px-4 py-3 border-b border-border flex items-center gap-2">
          <div className="relative flex-1 max-w-sm">
            <Search className="absolute left-2.5 top-2.5 w-4 h-4 text-muted-foreground" />
            <Input
              value={searchValue ?? ''}
              onChange={(e) => onSearchChange(e.target.value)}
              placeholder={searchPlaceholder}
              className="pl-8"
            />
          </div>
        </div>
      )}
      <Table>
        <TableHeader>
          <TableRow>
            {columns.map((c) => (
              <TableHead key={c.key} className={c.className}>
                {c.header}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {data.length === 0 ? (
            <TableRow>
              <TableCell colSpan={columns.length}>
                {empty ?? (
                  <div className="text-center py-6 text-muted-foreground text-sm">
                    Tidak ada data.
                  </div>
                )}
              </TableCell>
            </TableRow>
          ) : (
            data.map((row) => (
              <TableRow key={rowKey(row)}>
                {columns.map((c) => (
                  <TableCell key={c.key} className={c.className}>
                    {c.cell(row)}
                  </TableCell>
                ))}
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>
      {footer && (
        <div className="px-4 py-2 border-t border-border bg-muted/30">
          {footer}
        </div>
      )}
    </div>
  );
}
