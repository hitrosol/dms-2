import { useState, useMemo } from 'react';
import { Check, ChevronsUpDown } from 'lucide-react';
import { useUsers, type User } from '@/modules/core/users/api';
import {
  Command, CommandEmpty, CommandGroup,
  CommandInput, CommandItem, CommandList,
} from '@/ui/command';
import { Popover, PopoverContent, PopoverTrigger } from '@/ui/popover';
import { Button } from '@/ui/button';
import { Badge } from '@/ui/badge';
import { cn } from '@/lib/utils';

interface Props {
  value: number | null;
  onChange: (userId: number | null) => void;
  excludeUserIds?: number[];
  placeholder?: string;
  disabled?: boolean;
}

export function UserPicker({
  value, onChange, excludeUserIds = [],
  placeholder = 'Pilih user...', disabled = false,
}: Props) {
  const [open, setOpen] = useState(false);
  // Use existing list endpoint with large page size for client-side filter.
  // Safe for dev/internal with user count < 100. See spec "Decisions Locked".
  const { data, isLoading } = useUsers(1, 100);
  const allUsers = data?.items ?? [];

  const exclude = useMemo(() => new Set(excludeUserIds), [excludeUserIds]);
  const visible = useMemo(
    () => allUsers.filter((u) => !exclude.has(u.id)),
    [allUsers, exclude],
  );
  const selected = allUsers.find((u) => u.id === value);

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          role="combobox"
          aria-expanded={open}
          disabled={disabled || isLoading}
          className="w-full justify-between font-normal"
        >
          {selected ? (
            <span className="flex items-center gap-2">
              <UserInitial username={selected.username} />
              <span className="font-medium">{selected.username}</span>
              <span className="text-muted-foreground text-xs">#{selected.id}</span>
            </span>
          ) : (
            <span className="text-muted-foreground">
              {isLoading ? 'Memuat...' : placeholder}
            </span>
          )}
          <ChevronsUpDown className="ml-2 h-4 w-4 shrink-0 opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-[--radix-popover-trigger-width] p-0" align="start">
        <Command>
          <CommandInput placeholder="Cari username..." />
          <CommandList>
            <CommandEmpty>Tidak ada user cocok.</CommandEmpty>
            <CommandGroup>
              {visible.map((u) => (
                <CommandItem
                  key={u.id}
                  value={`${u.username} ${u.id}`}
                  onSelect={() => {
                    onChange(u.id);
                    setOpen(false);
                  }}
                  className="flex items-center gap-2"
                >
                  <Check
                    className={cn(
                      'h-4 w-4',
                      value === u.id ? 'opacity-100' : 'opacity-0',
                    )}
                  />
                  <UserInitial username={u.username} />
                  <div className="flex-1 min-w-0">
                    <div className="text-sm font-medium truncate">{u.username}</div>
                    <div className="text-xs text-muted-foreground">ID #{u.id}</div>
                  </div>
                  {!u.active && (
                    <Badge variant="outline" className="text-xs">nonaktif</Badge>
                  )}
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}

function UserInitial({ username }: { username: string }) {
  return (
    <div className="w-6 h-6 rounded-full bg-primary text-primary-foreground flex items-center justify-center text-[10px] font-semibold">
      {username.slice(0, 2).toUpperCase()}
    </div>
  );
}

export type { User };
