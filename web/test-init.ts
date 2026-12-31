import { beforeAll, beforeEach, vi } from 'vitest'
import { toast } from 'vue-sonner'
import './test-equality'

// vue-sonner draws its toasts in a browser: here every toast said is a call of the mock, which a spec reads, and answers
// the id (a number, as vue-sonner's own) that a page dismisses it by.
vi.mock('vue-sonner', () => {
  let issued = 0
  return {
    toast: Object.assign(vi.fn(() => ++issued), { dismiss: vi.fn() }),
    Toaster: { render: () => null },
  }
})

// Bun runs a test in UTC, where a time written in the wrong zone reads right, and Vitest ran in the machine's. The zone
// here is never UTC and the same on every machine, CI's included. `TZ=… bun run test` tries another.
process.env.TZ ??= 'Europe/Paris'

// `bun test --parallel` gives each file a fresh global, and some of what Bun's code and happy-dom's throw there is an
// error of another one, as from `new URL('no')`, from `Response.json()`, or a DOMException. Unlike in a browser it was
// no `Error`, and code that asks `instanceof Error` took its other branch. `Error.isError` knows an error of any
// global; `instanceof` of a subclass asks what it did.
Object.defineProperty(Error, Symbol.hasInstance, {
  configurable: true,
  value(this: typeof Error, thrown: unknown): boolean {
    return Function.prototype[Symbol.hasInstance].call(this, thrown) || (this === Error && Error.isError(thrown))
  },
})

// A run of one file is one process: a spec that ends it would end the run with its own exit code, 0 included. It fails
// the test instead.
process.exit = (code) => {
  throw new Error(`process.exit unexpectedly called with "${code}"`)
}

// reka-ui imports the content of a popover, a tooltip or a hover card the first time one is used, and Bun reads and
// compiles it then, which takes longer than a spec's `flushPromises` waits: a file's first popover would not be there
// yet, and a spec that says none is would pass whatever the page did. build/test-init.spec.ts holds the list.
const lazyContents = ['HoverCardContentImpl', 'PopoverContentModal', 'PopoverContentNonModal', 'TooltipContentHoverable', 'TooltipContentImpl']
beforeAll(async () => {
  await Promise.all(lazyContents.map(name => import(`./node_modules/reka-ui/dist/${name}.js`)))
})

beforeEach(() => {
  // Each test gets an empty localStorage of its own. A spec of the node environment has no Storage.
  if (typeof Storage !== 'undefined') vi.stubGlobal('localStorage', new Storage())
  vi.mocked(toast).mockClear()
  vi.mocked(toast.dismiss).mockClear()
})
