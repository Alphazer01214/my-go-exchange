import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  build: { outDir: fileURLToPath(new URL('../dist/web', import.meta.url)), emptyOutDir: true },
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: {
    proxy: {
      '/api/v1/member': 'http://127.0.0.1:6001',
      '/api/v1/accounts': 'http://127.0.0.1:6002',
      '/api/v1/exchange': 'http://127.0.0.1:6003',
      '/api/v1/market': { target: 'http://127.0.0.1:6004', ws: true, changeOrigin: false },
      '^/api/v1/(posts|comments|favorites|notifications|messages)': 'http://127.0.0.1:6006',
    },
  },
})
