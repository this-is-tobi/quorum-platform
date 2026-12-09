import { beforeEach, vi } from 'vitest'
import { toast } from 'vue-sonner'

// vue-sonner draws its toasts in a browser: here every toast said is a call of the mock, which a spec reads, and answers
// the id (a number, as vue-sonner's own) that a page dismisses it by.
vi.mock('vue-sonner', () => {
  let issued = 0
  return {
    toast: Object.assign(vi.fn(() => ++issued), { dismiss: vi.fn() }),
    Toaster: { render: () => null },
  }
})

// Node 25 and later define a localStorage of their own that refuses to work
// without a file, and it shadows happy-dom's. Each test gets an empty one of its own.
function memoryStorage(): Storage {
  const data = new Map<string, string>()
  return {
    get length() { return data.size },
    clear: () => data.clear(),
    getItem: key => data.get(key) ?? null,
    key: index => [...data.keys()][index] ?? null,
    removeItem: (key) => { data.delete(key) },
    setItem: (key, value) => { data.set(key, String(value)) },
  }
}

beforeEach(() => {
  vi.stubGlobal('localStorage', memoryStorage())
  vi.mocked(toast).mockClear()
  vi.mocked(toast.dismiss).mockClear()
})
