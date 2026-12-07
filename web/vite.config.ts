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
            // The charts' own code and the two packages they draw with, in one chunk the budget weighs apart.
            // It matches nothing until the chart components exist.
            { name: 'charts', test: /[\\/](d3-array|internmap)[\\/]|[\\/]src[\\/]components[\\/]charts[\\/]/ },
          ],
        },
      },
    },
  },
})
