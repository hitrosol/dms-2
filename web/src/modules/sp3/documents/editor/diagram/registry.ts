// web/src/modules/sp3/documents/editor/diagram/registry.ts
import type { DiagramDriver, DiagramKind } from './types';

type DriverLoader = () => Promise<{ default: DiagramDriver }>;

const loaders: Record<DiagramKind, DriverLoader | undefined> = {
  mermaid: () => import('./drivers/mermaid'),
  excalidraw: () => import('./drivers/excalidraw'),
  drawio: () => import('./drivers/drawio'),
};

const cache = new Map<DiagramKind, DiagramDriver>();

export function availableKinds(): DiagramKind[] {
  return (Object.keys(loaders) as DiagramKind[]).filter((k) => loaders[k] !== undefined);
}

export async function loadDriver(kind: DiagramKind): Promise<DiagramDriver> {
  const cached = cache.get(kind);
  if (cached) return cached;
  const loader = loaders[kind];
  if (!loader) throw new Error(`Diagram kind belum didukung: ${kind}`);
  const mod = await loader();
  cache.set(kind, mod.default);
  return mod.default;
}
