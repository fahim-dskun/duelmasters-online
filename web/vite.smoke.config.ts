import { defineConfig, mergeConfig } from 'vite';
import base from './vite.config';
import { resolve } from 'node:path';
export default mergeConfig(base, defineConfig({
  build: {
    outDir: '../validation/arena-harness-dist',
    emptyOutDir: true,
    // The Python fixture loads CSS separately from the IIFE script.
    cssCodeSplit: false,
    rollupOptions: { input: resolve(import.meta.dirname, 'src/arena-harness.tsx'), output: { format: 'iife', inlineDynamicImports: true } },
  },
}));
