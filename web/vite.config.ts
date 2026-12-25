import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

// --mode pages builds the static demo for GitHub Pages: relative asset paths, manual bundled in.
export default defineConfig(({ mode }) => ({
  base: mode === 'pages' ? './' : '/',
  build: { outDir: mode === 'pages' ? 'dist-pages' : 'dist' },
  plugins: [react(), tailwindcss()],
  server: {
    fs: { allow: ['..'] }, // the static demo imports ../docs
    proxy: { '/api': 'http://localhost:8080' },
  },
}))
