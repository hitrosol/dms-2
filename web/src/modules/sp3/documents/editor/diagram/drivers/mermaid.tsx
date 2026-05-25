import type { DiagramDriver } from '../types';

const driver: DiagramDriver = {
  kind: 'mermaid',
  label: 'Mermaid',
  iconName: 'Workflow',
  defaultSource: 'flowchart TD\n  A[Mulai] --> B[Selesai]\n',
  validate: () => ({ ok: true }),
  View: () => null,
  Editor: () => null,
};

export default driver;
