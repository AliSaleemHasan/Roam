import { defineConfig } from 'vite';
import tailwindcss from '@tailwindcss/vite';

export default defineConfig({
  base: './',
  plugins: [tailwindcss()],
  build: {
    outDir: 'dist',
    emptyOutDir: false,
    modulePreload: {
      polyfill: false,
    },
    rollupOptions: {
      input: {
        main: 'index.html',
        security: 'security/index.html',
        providers: 'providers/index.html',
      },
    },
  },
});
