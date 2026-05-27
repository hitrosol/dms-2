import { useEffect, useMemo, useRef, useState } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { Search, Folder, FileType2, CircleDot, ArrowRight } from 'lucide-react';
import { Input } from '@/ui/input';
import { Popover, PopoverContent, PopoverTrigger } from '@/ui/popover';
import { fetchWorkspaces } from '@/api/sp3-workspace';

const TYPE_OPTIONS: { value: string; label: string }[] = [
  { value: 'kebijakan', label: 'Kebijakan' },
  { value: 'sop',       label: 'SOP' },
  { value: 'juknis',    label: 'Juknis' },
];

const STATUS_OPTIONS: { value: string; label: string }[] = [
  { value: 'draft',     label: 'Draft' },
  { value: 'in_review', label: 'Review' },
  { value: 'approved',  label: 'Approved' },
  { value: 'published', label: 'Published' },
  { value: 'rejected',  label: 'Rejected' },
];

type Suggestion =
  | { kind: 'text';      label: string; query: string }
  | { kind: 'type';      label: string; value: string }
  | { kind: 'status';    label: string; value: string }
  | { kind: 'workspace'; label: string; value: number };

function fuzzyMatch(haystack: string, needle: string): boolean {
  if (!needle) return true;
  return haystack.toLowerCase().includes(needle.toLowerCase());
}

export function TopbarSearch() {
  const nav = useNavigate();
  const loc = useLocation();
  const [params] = useSearchParams();
  const inputRef = useRef<HTMLInputElement>(null);
  const [q, setQ] = useState(loc.pathname === '/sp3/search' ? (params.get('q') ?? '') : '');
  const [open, setOpen] = useState(false);
  const [activeIdx, setActiveIdx] = useState(0);

  const wsQuery = useQuery({ queryKey: ['sp3-workspaces'], queryFn: fetchWorkspaces, staleTime: 5 * 60_000 });

  useEffect(() => {
    if (loc.pathname === '/sp3/search') setQ(params.get('q') ?? '');
  }, [loc.pathname, params]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        inputRef.current?.focus();
        inputRef.current?.select();
        setOpen(true);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  const suggestions: Suggestion[] = useMemo(() => {
    const out: Suggestion[] = [];
    const term = q.trim();
    if (term.length > 0) {
      out.push({ kind: 'text', label: term, query: term });
    }
    // Tipe + Status: always show every option so users can layer a filter
    // onto any search text. The popover is the user's filter palette, not
    // a fuzzy autocomplete of filter names.
    for (const t of TYPE_OPTIONS)   out.push({ kind: 'type',   label: t.label, value: t.value });
    for (const s of STATUS_OPTIONS) out.push({ kind: 'status', label: s.label, value: s.value });
    // Workspace: filter by typed term when present so a large workspace
    // list doesn't drown out the other groups.
    const wsList = wsQuery.data ?? [];
    const wsFiltered = term ? wsList.filter((w) => fuzzyMatch(w.name, term)) : wsList;
    for (const w of wsFiltered) out.push({ kind: 'workspace', label: w.name, value: w.id });
    return out;
  }, [q, wsQuery.data]);

  // Reset cursor when suggestion list changes shape
  useEffect(() => { setActiveIdx(0); }, [suggestions.length]);

  const pick = (sug: Suggestion) => {
    const url = new URL('/sp3/search', window.location.origin);
    if (sug.kind === 'text')      url.searchParams.set('q', sug.query);
    if (sug.kind === 'type')      { url.searchParams.set('q', q.trim() || sug.label); url.searchParams.set('type', sug.value); }
    if (sug.kind === 'status')    { url.searchParams.set('q', q.trim() || sug.label); url.searchParams.set('status', sug.value); }
    if (sug.kind === 'workspace') { url.searchParams.set('q', q.trim() || sug.label); url.searchParams.set('workspace', String(sug.value)); }
    setOpen(false);
    nav(`${url.pathname}${url.search}`);
  };

  const onKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (!open) {
      if (e.key === 'Enter' && q.trim().length >= 2) {
        e.preventDefault();
        nav(`/sp3/search?q=${encodeURIComponent(q.trim())}`);
      }
      return;
    }
    if (e.key === 'ArrowDown') { e.preventDefault(); setActiveIdx((i) => Math.min(suggestions.length - 1, i + 1)); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); setActiveIdx((i) => Math.max(0, i - 1)); }
    else if (e.key === 'Enter') {
      e.preventDefault();
      const pickIdx = Math.max(0, Math.min(suggestions.length - 1, activeIdx));
      const sug = suggestions[pickIdx];
      if (sug) pick(sug);
    } else if (e.key === 'Escape') {
      setOpen(false);
    }
  };

  return (
    <Popover open={open && suggestions.length > 0} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (q.trim().length >= 2) nav(`/sp3/search?q=${encodeURIComponent(q.trim())}`);
          }}
          className="relative"
        >
          <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-muted-foreground pointer-events-none" />
          <Input
            ref={inputRef}
            type="search"
            value={q}
            onFocus={() => setOpen(true)}
            onChange={(e) => { setQ(e.target.value); setOpen(true); }}
            onKeyDown={onKeyDown}
            placeholder="Cari semua dokumen…"
            className="h-8 pl-8 pr-12 w-56 md:w-72 text-sm"
            aria-label="Cari dokumen"
            autoComplete="off"
          />
          <kbd className="absolute right-2 top-1/2 -translate-y-1/2 text-[10px] text-muted-foreground border border-border rounded px-1 py-0.5 font-mono pointer-events-none">
            ⌘K
          </kbd>
        </form>
      </PopoverTrigger>
      <PopoverContent
        align="end"
        sideOffset={4}
        className="w-[22rem] p-0"
        onOpenAutoFocus={(e) => e.preventDefault()}
      >
        <SuggestionList
          items={suggestions}
          activeIdx={activeIdx}
          onHover={setActiveIdx}
          onPick={pick}
        />
        <div className="border-t px-3 py-1.5 text-[10px] text-muted-foreground flex justify-between">
          <span>↑↓ pilih · ↵ jalankan · esc tutup</span>
          <span>Filter mempersempit hasil</span>
        </div>
      </PopoverContent>
    </Popover>
  );
}

function SuggestionList({
  items, activeIdx, onHover, onPick,
}: {
  items: Suggestion[];
  activeIdx: number;
  onHover: (i: number) => void;
  onPick: (s: Suggestion) => void;
}) {
  if (items.length === 0) {
    return <div className="p-4 text-sm text-muted-foreground text-center">Tidak ada saran.</div>;
  }

  const groups: { heading: string; items: { sug: Suggestion; idx: number }[] }[] = [];
  const push = (heading: string, sug: Suggestion, idx: number) => {
    const g = groups.find((x) => x.heading === heading);
    if (g) g.items.push({ sug, idx });
    else groups.push({ heading, items: [{ sug, idx }] });
  };
  items.forEach((s, i) => {
    if (s.kind === 'text')      push('Cari teks', s, i);
    if (s.kind === 'type')      push('Filter tipe', s, i);
    if (s.kind === 'status')    push('Filter status', s, i);
    if (s.kind === 'workspace') push('Filter workspace', s, i);
  });

  return (
    <div className="max-h-[360px] overflow-y-auto py-1">
      {groups.map((g) => (
        <div key={g.heading} className="px-1 py-1">
          <div className="px-2 py-1 text-[10px] uppercase tracking-wide text-muted-foreground font-medium">
            {g.heading}
          </div>
          {g.items.map(({ sug, idx }) => (
            <button
              type="button"
              key={`${sug.kind}-${'value' in sug ? sug.value : sug.label}-${idx}`}
              onMouseDown={(e) => { e.preventDefault(); onPick(sug); }}
              onMouseEnter={() => onHover(idx)}
              className={`w-full flex items-center gap-2 px-2 py-1.5 rounded text-sm text-left ${
                idx === activeIdx ? 'bg-accent text-accent-foreground' : ''
              }`}
            >
              <SuggestionIcon kind={sug.kind} />
              <span className="flex-1 truncate">
                {sug.kind === 'text' ? `Cari teks: "${sug.label}"` : sug.label}
              </span>
              <ArrowRight className="h-3 w-3 text-muted-foreground opacity-60" />
            </button>
          ))}
        </div>
      ))}
    </div>
  );
}

function SuggestionIcon({ kind }: { kind: Suggestion['kind'] }) {
  if (kind === 'text')      return <Search className="h-3.5 w-3.5 text-muted-foreground" />;
  if (kind === 'type')      return <FileType2 className="h-3.5 w-3.5 text-muted-foreground" />;
  if (kind === 'status')    return <CircleDot className="h-3.5 w-3.5 text-muted-foreground" />;
  if (kind === 'workspace') return <Folder className="h-3.5 w-3.5 text-muted-foreground" />;
  return null;
}
