import type { DiagramDriver, ValidateResult } from '../types';

let mermaidPromise: Promise<typeof import('mermaid').default> | null = null;
function getMermaid() {
  if (!mermaidPromise) {
    mermaidPromise = import('mermaid').then((m) => {
      m.default.initialize({ startOnLoad: false, securityLevel: 'strict', theme: 'default' });
      return m.default;
    });
  }
  return mermaidPromise;
}

async function validate(source: string): Promise<ValidateResult> {
  const trimmed = source.trim();
  if (trimmed.length === 0) return { ok: true };
  try {
    const m = await getMermaid();
    await m.parse(trimmed);
    return { ok: true };
  } catch (e: unknown) {
    const msg = e instanceof Error ? e.message : String(e);
    return { ok: false, error: msg };
  }
}

const driver: DiagramDriver = {
  kind: 'mermaid',
  label: 'Mermaid',
  iconName: 'Workflow',
  defaultSource: 'flowchart TD\n  A[Mulai] --> B[Selesai]\n',
  validate: undefined,
  View: () => null,
  Editor: () => null,
};

export const validateMermaid = validate;
export default driver;
