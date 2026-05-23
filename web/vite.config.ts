import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import path from 'node:path';

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://localhost:8080',
      '/collab': {
        target: 'ws://localhost:1234',
        ws: true,
        changeOrigin: true,
        rewrite: (p) => p.replace(/^\/collab/, ''),
      },
    },
  },
  build: { outDir: 'dist' },
});
