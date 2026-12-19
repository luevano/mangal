import { fileURLToPath, URL } from 'node:url'

import { defineConfig, searchForWorkspaceRoot } from 'vite'
import vue from '@vitejs/plugin-vue'
import vueJsx from '@vitejs/plugin-vue-jsx'

const i18nDir = fileURLToPath(new URL('../../i18n', import.meta.url))

// https://vite.dev/config/
export default defineConfig({
  plugins: [vue(), vueJsx()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
      // the wording dictionary, shared with the Go side (mangal's i18n/)
      '@i18n': i18nDir
    }
  },
  define: {
    __VUE_I18N_FULL_INSTALL__: true,
    __VUE_I18N_LEGACY_API__: false,
    __INTLIFY_PROD_DEVTOOLS__: false
  },
  server: {
    fs: { allow: [searchForWorkspaceRoot(process.cwd()), i18nDir] },
    // `npm run dev` against a local `mangal serve --web` (MANGAL_SERVE=http://127.0.0.1:6977)
    proxy: {
      '/api': { target: process.env.MANGAL_SERVE ?? 'http://127.0.0.1:6977', changeOrigin: true }
    }
  }
})
