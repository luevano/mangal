import { globalIgnores } from 'eslint/config'
import { defineConfigWithVueTs, vueTsConfigs } from '@vue/eslint-config-typescript'
import pluginVue from 'eslint-plugin-vue'
import skipFormatting from '@vue/eslint-config-prettier/skip-formatting'
import vueI18n from '@intlify/eslint-plugin-vue-i18n'

export default defineConfigWithVueTs(
  {
    name: 'app/files-to-lint',
    files: ['**/*.{vue,ts,mts,tsx}']
  },

  globalIgnores(['**/dist/**', '**/dist-ssr/**', '**/coverage/**', 'src/api/mangal.ts']),

  pluginVue.configs['flat/essential'],
  vueTsConfigs.recommended,
  skipFormatting,

  // the wording dictionary (docs: ui-decisions.md "Wording dictionary"): a key that isn't in
  // en.json is an error; hardcoded text warns until the pages are converted, then errors
  {
    name: 'app/i18n',
    files: ['src/**/*.{vue,ts}'],
    ignores: ['src/**/__tests__/**'],
    plugins: { '@intlify/vue-i18n': vueI18n },
    settings: { 'vue-i18n': { localeDir: '../../i18n/*.json', messageSyntaxVersion: '^11.0.0' } },
    rules: {
      '@intlify/vue-i18n/no-missing-keys': 'error',
      '@intlify/vue-i18n/no-raw-text': [
        'warn',
        {
          // symbols, digits and punctuation alone; proper names and file names
          ignorePattern: '^[-–—·•:;,.()/|×✕✓★›‹▸▾+#%…●“”‘’→←−⇆\\[\\]\\s\\d]*$',
          ignoreText: [
            'AniList', 'Kitsu', 'MyAnimeList', 'MangaUpdates', 'MangaDex', 'MangaPlus', 'FlareSolverr', 'mangal',
            'mangal.toml', '.libmangal.json', 'ComicInfo.xml', 'series.json', 'cover.jpg',
            '.cbz', '.cbr', '.zip', '.epub', '.pdf', '.jpg', '.png', '.webp', '.avif', '.jxl'
          ],
          // commands, settings and code are never wording
          ignoreNodes: ['code', 'kbd'],
          attributes: { '/.+/': ['title', 'placeholder', 'aria-label', 'alt', 'label'] }
        }
      ]
    }
  }
)
