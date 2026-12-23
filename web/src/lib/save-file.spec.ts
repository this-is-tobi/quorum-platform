import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { saveFile } from './save-file'

describe('saveFile', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('gives the browser the bytes under a name, and lets go of them after it had the time to read them', () => {
    const content = new Blob(['name: "acme-tune"'])
    const make = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:http://localhost/1')
    const forget = vi.spyOn(URL, 'revokeObjectURL').mockReturnValue()
    const pressed: Array<{ href: string, download: string }> = []
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      pressed.push({ href: this.href, download: this.download })
    })

    saveFile(content, 'acme-tune.yaml')

    expect(make).toHaveBeenCalledExactlyOnceWith(content)
    expect(pressed).toEqual([{ href: 'blob:http://localhost/1', download: 'acme-tune.yaml' }])
    expect(forget).not.toHaveBeenCalled()
    vi.advanceTimersByTime(60_000)
    expect(forget).toHaveBeenCalledExactlyOnceWith('blob:http://localhost/1')
  })
})
