import { defineConfig, type Plugin } from 'vite';
import tailwindcss from '@tailwindcss/vite';

function stylesheetsFirst(): Plugin {
  return {
    name: 'roam-stylesheets-first',
    enforce: 'post',
    transformIndexHtml(html) {
      return html.replace(/<head\b[^>]*>[\s\S]*?<\/head>/i, (head) => {
        const links: string[] = [];
        const withoutLinks = head.replace(/[ \t]*<link\b[^>]*rel=["']stylesheet["'][^>]*>\r?\n?/gi, (tag) => {
          links.push(tag.trimEnd());
          return '';
        });
        if (links.length === 0) return head;
        const firstScript = withoutLinks.search(/[ \t]*<script\b/i);
        if (firstScript === -1) return head;
        return `${withoutLinks.slice(0, firstScript)}${links.join('\n')}\n${withoutLinks.slice(firstScript)}`;
      });
    },
  };
}

export default defineConfig({
  base: './',
  plugins: [tailwindcss(), stylesheetsFirst()],
  optimizeDeps: {
    include: ['three'],
  },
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
