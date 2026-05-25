// Client-side mirror of internal/modules/sp3/numbering.Render — used by the
// settings form to preview how a pattern will render before saving.
//
// Keep behaviour in lockstep with the Go implementation: same placeholders,
// same separator-collapse rule, same uppercase TYPE.

const knownPlaceholders = ['{TYPE}', '{DEPT}', '{YYYY}', '{MM}', '{N}', '{NN}', '{NNN}', '{NNNN}'] as const;

export function renderNumber(
  pattern: string,
  docType: string,
  deptCode: string,
  year: number,
  month: number,
  counter: number,
): string {
  const pad = (n: number, w: number) => n.toString().padStart(w, '0');
  const all = (s: string, needle: string, replacement: string) =>
    s.split(needle).join(replacement);
  // Order matters: replace {NNNN} before {NNN} before {NN} before {N}.
  let out = pattern;
  out = all(out, '{TYPE}', docType.toUpperCase());
  out = all(out, '{DEPT}', deptCode);
  out = all(out, '{YYYY}', pad(year, 4));
  out = all(out, '{MM}', pad(month, 2));
  out = all(out, '{NNNN}', pad(counter, 4));
  out = all(out, '{NNN}', pad(counter, 3));
  out = all(out, '{NN}', pad(counter, 2));
  out = all(out, '{N}', counter.toString());
  // Collapse adjacent separators that arise from empty {DEPT}, and strip
  // leading/trailing — matches Go's collapseSep + Trim behaviour.
  out = out.replace(/\/{2,}/g, '/').replace(/-{2,}/g, '-').replace(/^[/-]+|[/-]+$/g, '');
  return out;
}

export function validatePattern(pattern: string): string | null {
  if (!pattern.trim()) return 'Pola tidak boleh kosong';
  const tokens = pattern.match(/\{[A-Z]+\}/g) ?? [];
  for (const t of tokens) {
    if (!knownPlaceholders.includes(t as (typeof knownPlaceholders)[number])) {
      return `Token tidak dikenal: ${t}`;
    }
  }
  const hasCounter = ['{N}', '{NN}', '{NNN}', '{NNNN}'].some((c) => pattern.includes(c));
  if (!hasCounter) return 'Pola harus berisi minimal satu token counter ({N}, {NN}, {NNN}, atau {NNNN})';
  return null;
}
