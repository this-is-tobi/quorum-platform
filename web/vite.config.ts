import { resolve } from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'
import { buildChecks } from './build/checks.ts'

export default defineConfig({
  plugins: [
    vue(),
    tailwindcss(),
    buildChecks(),
  ],
  resolve: {
    alias: {
      '~': resolve(import.meta.dirname, './src'),
    },
  },
  html: {
    // The server splits the built index.html on this word and joins it around a
    // fresh nonce for each response. Vite writes it as the nonce of every script,
    // style and preload tag, and of the meta tag its runtime reads for the tags it
    // adds later.
    cspNonce: 'QP_CSP_NONCE',
  },
  build: {
    // Into the Go package that embeds it, which `.gitignore` holds; emptying it
    // needs saying, since it lies outside this folder.
    outDir: '../internal/web/dist/app',
    emptyOutDir: true,
    // No asset is inlined as a data: URL: the policy's img-src and font-src allow 'self' alone.
    assetsInlineLimit: 0,
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            // The generic chart layer (the frame, the marks, the scales) and the two packages it draws with, in one chunk the
            // budget weighs apart. The graphs under `charts/graphs/` are parts of the pages that import them, and go with those
            // pages: a graph in this chunk would make the chunk import the page that holds what only that graph imports, and the
            // overview would then download and run the dashboard's module. `checks.ts` fails the build when a chunk imports a page.
            // Without `includeDependenciesRecursively: false` the group also takes in everything the charts import (Vue's
            // runtime, the kit), which the shell shares: the chunk then weighs the shell's code as the charts' (72 KB, probed).
            { name: 'charts', includeDependenciesRecursively: false, test: /[\\/](d3-array|internmap)[\\/]|[\\/]src[\\/]components[\\/]charts[\\/](?!graphs[\\/])/ },
            // Reka's popover, which only the finding page's chooser draws until that page moves to the dialogs: left to the page's
            // chunk it is split in three and each part imports the page back (a cycle `checks.ts` refuses).
            { name: 'popover', includeDependenciesRecursively: false, test: /[\\/]reka-ui[\\/]dist[\\/]Popover[\\/]/ },
          ],
        },
      },
    },
  },
})
