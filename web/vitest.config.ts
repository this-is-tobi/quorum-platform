import { fileURLToPath } from 'node:url'
/// <reference types="vitest" />
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  plugins: [
    vue(),
  ],
  resolve: {
    alias: {
      '~': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  test: {
    environment: 'happy-dom',
    include: ['src/**/*.spec.ts', 'build/**/*.spec.ts'],
    testTimeout: 5000,
    watch: false,
    globals: true,
    passWithNoTests: true,
    // The suite is small and runs beside Go's and Playwright's: two workers at most.
    maxWorkers: 2,
    setupFiles: ['./vitest-init.ts'],
    coverage: {
      provider: 'istanbul',
      reporter: ['text', 'lcov'],
      include: ['src/**/*'],
      exclude: [
        'src/**/*.spec.ts',
        // Entry points with no business logic: the browser suite covers them
        'src/main.ts',
        'src/App.vue',
      ],
    },
  },
})
