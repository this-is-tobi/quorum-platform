import type { KnipConfig } from 'knip'

const config: KnipConfig = {
  entry: [
    // The client is what every page of the next tasks reads the API through: it is
    // this task's to produce, and the pages' to import.
    'src/lib/api.ts',
    'build/checks.ts',
    // The kit (Decision 5) is vendored whole, each folder through its index: the frame and the
    // pages of the next tasks take up what nothing imports yet, so it is not reported as unused.
    'src/components/ui/*/index.ts',
    // The charts (Decision 14) are drawn by the dashboards of task 7: until a page imports them, their index is the way in.
    'src/components/charts/index.ts',
  ],
}

export default config
