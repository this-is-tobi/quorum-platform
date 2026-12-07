import { describe, expect, it } from 'vitest'
import { chartViews, heldAxis, loadingChart, reloadChart, viewLabel } from './charts'

describe('the words of a chart card', () => {
  it('names the two views and the switch between them', () => {
    expect(chartViews).toEqual({ chart: 'Chart', table: 'Table' })
    expect(viewLabel('Open findings by judgement')).toBe('Open findings by judgement: view')
  })

  it('says it is loading with the title in lower case, once, with the ellipsis character', () => {
    expect(loadingChart('Open findings by Judgement')).toBe('Loading open findings by judgement…')
  })

  it('names the button that asks again', () => {
    expect(reloadChart).toBe('Reload')
  })

  it('reads the held axis from none to all, without a percentage', () => {
    expect(heldAxis).toEqual(['none', '1 in 4', 'half', '3 in 4', 'all'])
  })
})
