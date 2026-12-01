import type { KnipConfig } from 'knip'

const config: KnipConfig = {
  // The client is what every page of the next tasks reads the API through: it is
  // this task's to produce, and the pages' to import.
  entry: ['src/lib/api.ts'],
}

export default config
