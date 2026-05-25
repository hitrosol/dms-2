import { Extension } from '@tiptap/core';
import type { HocuspocusProvider } from '@hocuspocus/provider';

export const CollabBridge = Extension.create<{ provider: HocuspocusProvider | null }>({
  name: 'collabBridge',
  addOptions() {
    return { provider: null };
  },
  addStorage() {
    return { provider: this.options.provider };
  },
});
