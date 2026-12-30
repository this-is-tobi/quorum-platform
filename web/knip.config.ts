import type { KnipConfig } from 'knip'

const config: KnipConfig = {
  entry: [
    'build/checks.ts',
    // The kit (Decision 5) is vendored a folder at a time, each whole: what a folder's index exports and nothing
    // imports is not reported. A folder that nothing imports is, by `src/kit.spec.ts`.
    'src/components/ui/*/index.ts',
  ],
}

export default config
