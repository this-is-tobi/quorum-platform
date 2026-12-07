import { describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { filterLink } from './filters'

const page = { render: () => null }

function routerWith(...names: string[]) {
  return createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/', component: page }, ...names.map(name => ({ path: `/${name}`, name, component: page }))],
  })
}

describe('filterLink', () => {
  it('opens a project\'s queue at the filter, with its sort when it has one', () => {
    const router = routerWith()

    expect(filterLink({ project: 'acme', q: 'status:open judgement:undecided', sort: 'first-seen' }, router)).toEqual({
      name: 'queue',
      params: { project: 'acme' },
      query: { q: 'status:open judgement:undecided', sort: 'first-seen' },
    })
  })

  it('leaves the sort out when the filter has none', () => {
    const link = filterLink({ project: 'acme', q: 'status:open judgement:all' }, routerWith())

    expect(link).toEqual({ name: 'queue', params: { project: 'acme' }, query: { q: 'status:open judgement:all' } })
    expect(Object.keys((link as { query: object }).query)).toEqual(['q'])
  })

  it('has no link for a filter across projects while the router has no findings route', () => {
    expect(filterLink({ q: 'status:open judgement:undecided' }, routerWith())).toBeUndefined()
  })

  it('opens the findings across projects once the router has the route', () => {
    expect(filterLink({ q: 'status:open judgement:undecided', sort: 'level' }, routerWith('findings'))).toEqual({
      name: 'findings',
      query: { q: 'status:open judgement:undecided', sort: 'level' },
    })
    expect(filterLink({ q: 'status:open' }, routerWith('findings'))).toEqual({ name: 'findings', query: { q: 'status:open' } })
  })

  it('has no link where no filter lists the count', () => {
    expect(filterLink(undefined, routerWith('findings'))).toBeUndefined()
  })
})
