import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { tipGrace, useChartTip } from './useChartTip'

const pointer = (clientX: number, clientY: number) => ({ clientX, clientY }) as PointerEvent

describe('useChartTip', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.stubGlobal('innerWidth', 1000)
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('shows a tip at the pointer', () => {
    const chart = useChartTip()

    chart.show(pointer(400, 90), ['7 undecided'])

    expect(chart.tip.value).toEqual(['7 undecided'])
    expect([chart.x.value, chart.y.value]).toEqual([400, 90])
  })

  it('keeps the tip inside the window, so its width never leaves the screen', () => {
    const chart = useChartTip()

    chart.show(pointer(4, 90), ['a'])
    expect(chart.x.value).toBe(152)

    chart.show(pointer(998, 90), ['a'])
    expect(chart.x.value).toBe(848)
  })

  it('hides the tip a moment after the pointer leaves, and not before', () => {
    const chart = useChartTip()
    chart.show(pointer(1, 1), ['a'])

    chart.leave()
    vi.advanceTimersByTime(tipGrace - 1)
    expect(chart.tip.value).toEqual(['a'])

    vi.advanceTimersByTime(1)
    expect(chart.tip.value).toBeNull()
  })

  it('keeps the tip while the pointer is over the tip itself', () => {
    const chart = useChartTip()
    chart.show(pointer(1, 1), ['a'])
    chart.leave()

    chart.hold()
    vi.advanceTimersByTime(tipGrace * 3)
    expect(chart.tip.value).toEqual(['a'])

    chart.leave()
    vi.advanceTimersByTime(tipGrace)
    expect(chart.tip.value).toBeNull()
  })

  it('moves to the next mark without a gap, and hides at once on dismiss', () => {
    const chart = useChartTip()
    chart.show(pointer(1, 1), ['a'])
    chart.leave()
    chart.show(pointer(2, 2), ['b'])
    vi.advanceTimersByTime(tipGrace * 3)

    expect(chart.tip.value).toEqual(['b'])

    chart.dismiss()
    expect(chart.tip.value).toBeNull()
  })

  it('takes a pointer without coordinates as the origin rather than as NaN', () => {
    const chart = useChartTip()

    chart.show({} as PointerEvent, ['a'])

    expect([chart.x.value, chart.y.value]).toEqual([152, 0])
  })
})
