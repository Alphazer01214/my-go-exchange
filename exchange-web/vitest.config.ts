import { fileURLToPath } from 'node:url'
import { mergeConfig, defineConfig, configDefaults } from 'vitest/config'
import viteConfig from './vite.config.ts'

export default mergeConfig(
  viteConfig,
  defineConfig({
    test: {
      environment: 'jsdom',
      exclude: [...configDefaults.exclude, 'e2e/**'],
      root: fileURLToPath(new URL('./', import.meta.url)),
    },
  }),
)

function target(port: number, ws = false) {
  return {
    target: `http://localhost:${port}`,
    changeOrigin: true,
    ws,

    bypass(req: {
      headers: {
        accept?: string
      }
    }) {
      if (String(req.headers.accept || '').includes('text/html')) {
        return '/index.html'
      }
      return undefined
    }
  }
}

// export default defineConfig({
//   plugins: [vue()],
//   resolve: {
//     alias: {
//       '@': fileURLToPath(new URL('./src', import.meta.url)),
//       // '@exchange/shar'
//     }
//   },
//   server: {
//     port: 5173,
//     proxy: {
//       '/'
//     }
//   }
// })