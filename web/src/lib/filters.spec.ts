import { describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { defaultQ, filterLink, isFiltered, parseQ, parseSort, proposedAcross, queueQuery, runQueue, writeQ } from './filters'

const page = { render: () => null }

// Built in code, since neither can be seen in a file: U+FEFF, which parts no words, and U+0085, which parts them.
const mark = String.fromCharCode(0xFEFF)
const nextLine = String.fromCharCode(0x85)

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

describe('parseQ', () => {
  it('reads the default line as the default state', () => {
    expect(parseQ(defaultQ)).toEqual({ status: 'open', judgement: 'undecided', profile: 'all', level: 'all', file: '', discarded: false, rest: '' })
    expect(parseQ('')).toEqual(parseQ(defaultQ))
  })

  it('reads every word of the bar, and keeps the words it does not know in rest, in their order', () => {
    expect(parseQ('judgement:all level:high run:16 age:31- owner:me')).toEqual({
      status: 'open',
      judgement: 'all',
      profile: 'all',
      level: 'high',
      file: '',
      discarded: false,
      run: 16,
      age: { from: 31 },
      rest: 'owner:me',
    })
    expect(parseQ('status:all profile:security list:all file:src/api new:3 age:7-30 project:acme free words').discarded).toBe(true)
    expect(parseQ('status:all profile:security list:all file:src/api new:3 age:7-30 project:acme free words')).toMatchObject({
      status: 'all',
      profile: 'security',
      file: 'src/api',
      newIn: 3,
      age: { from: 7, to: 30 },
      project: 'acme',
      rest: 'free words',
    })
  })

  it('leaves a word whose value the bar cannot draw in rest, to be sent as it is', () => {
    expect(parseQ('level:all run:abc age:9-3 list:kept status:closed').rest).toBe('level:all run:abc age:9-3 list:kept status:closed')
    expect(parseQ('status:closed')).toMatchObject({ status: 'open', rest: 'status:closed' })
  })

  it('draws the folder word, and leaves one with no folder in rest', () => {
    expect(parseQ('folder:src/a').folder).toBe('src/a')
    expect(parseQ('folder:.')).toMatchObject({ folder: '.', rest: '' })
    expect(parseQ('folder: free')).toMatchObject({ rest: 'folder: free' })
    expect(parseQ(defaultQ).folder).toBeUndefined()
  })

  it('parts a line where the server does: U+FEFF stays in a name, and U+0085 parts two words', () => {
    const line = `status:open judgement:all file:src/a${mark}b/x.ts folder:src/a${mark}b`

    expect(writeQ(parseQ(line))).toBe(line)
    expect(parseQ(line)).toMatchObject({ file: `src/a${mark}b/x.ts`, folder: `src/a${mark}b`, rest: '' })
    expect(parseQ(`folder:src${nextLine}free`)).toMatchObject({ folder: 'src', rest: 'free' })
  })

  it('takes the last of a word said twice', () => {
    expect(parseQ('judgement:true judgement:false')).toMatchObject({ judgement: 'false', rest: '' })
  })

  it('draws the identity word that names the proposals, and leaves any other value in rest', () => {
    expect(parseQ('status:all judgement:all identity:proposed')).toMatchObject({ identity: 'proposed', rest: '' })
    expect(parseQ('identity:exact free')).toMatchObject({ rest: 'identity:exact free' })
    expect(parseQ('identity:exact').identity).toBeUndefined()
  })

  it('draws the suppression word the platform takes, none being the default the bar does not write', () => {
    expect(parseQ('status:open judgement:undecided suppression:suppressed')).toMatchObject({ suppression: 'suppressed', rest: '' })
    expect(parseQ('suppression:all')).toMatchObject({ suppression: 'all', rest: '' })
    expect(parseQ('suppression:none').suppression).toBeUndefined()
    expect(parseQ('suppression:none').rest).toBe('')
    expect(parseQ('suppression:lifted free')).toMatchObject({ rest: 'suppression:lifted free' })
    expect(parseQ('suppression:suppressed suppression:all').suppression).toBe('all')
    expect(parseQ(defaultQ).suppression).toBeUndefined()
  })
})

describe('writeQ', () => {
  it('writes the default state as the default line', () => {
    expect(writeQ(parseQ(defaultQ))).toBe(defaultQ)
  })

  it('writes every canonical line back as it is', () => {
    for (const q of [
      defaultQ,
      'status:resolved judgement:all',
      'status:all judgement:not-exploitable profile:security level:unreviewed list:all file:src/api',
      'status:open judgement:undecided run:16',
      'status:open judgement:undecided new:3 age:31-',
      'status:open judgement:all age:7-30 project:acme',
      'status:open judgement:true owner:me',
      'status:all judgement:all identity:proposed',
      'status:all judgement:all age:7-30 identity:proposed project:acme',
      'status:open judgement:all suppression:suppressed',
      'status:open judgement:all suppression:all',
      'status:open judgement:undecided identity:proposed suppression:all project:acme owner:me',
      'status:open judgement:all folder:src/a',
      'status:open judgement:undecided list:all file:x folder:. run:16',
    ]) {
      expect(writeQ(parseQ(q)), q).toBe(q)
    }
  })

  it('writes the words in one order, status first and the rest last', () => {
    expect(writeQ(parseQ('owner:me judgement:all level:high run:16 age:31-'))).toBe('status:open judgement:all level:high run:16 age:31- owner:me')
  })

  it('writes the discarded switch as list:all and takes it away', () => {
    const on = { ...parseQ(defaultQ), discarded: true }

    expect(writeQ(on)).toBe('status:open judgement:undecided list:all')
    expect(writeQ({ ...on, discarded: false })).toBe(defaultQ)
  })
})

describe('parseSort', () => {
  it('reads the four sorts the API takes, and the level for any other', () => {
    expect(parseSort('first-seen')).toBe('first-seen')
    expect(parseSort('last-seen')).toBe('last-seen')
    expect(parseSort('file')).toBe('file')
    expect(parseSort('level')).toBe('level')
    expect(parseSort('newest')).toBe('level')
    expect(parseSort(undefined)).toBe('level')
    expect(parseSort(['file'])).toBe('level')
  })
})

describe('queueQuery', () => {
  it('leaves the default line and the default sort out of the address', () => {
    expect(queueQuery(defaultQ, 'level')).toEqual({})
    expect(queueQuery('judgement:all status:open', 'level')).toEqual({ q: 'judgement:all status:open' })
    expect(queueQuery(defaultQ, 'first-seen')).toEqual({ sort: 'first-seen' })
    expect(queueQuery('status:all', 'file')).toEqual({ q: 'status:all', sort: 'file' })
  })
})

describe('runQueue', () => {
  it('opens every finding of one run, whatever its status or judgement', () => {
    expect(runQueue(16)).toEqual({ q: 'status:all judgement:all run:16' })
    expect(parseQ(String(runQueue(16).q))).toMatchObject({ status: 'all', judgement: 'all', run: 16, rest: '' })
  })
})

describe('isFiltered', () => {
  it('is false for the default words in any order, and for spaces between them', () => {
    expect(isFiltered(defaultQ)).toBe(false)
    expect(isFiltered('judgement:undecided status:open')).toBe(false)
    expect(isFiltered('  status:open   judgement:undecided ')).toBe(false)
    expect(isFiltered('')).toBe(false)
  })

  it('is true for any other word, those the bar does not know too', () => {
    expect(isFiltered('status:open judgement:all')).toBe(true)
    expect(isFiltered(`${defaultQ} list:all`)).toBe(true)
    expect(isFiltered(`${defaultQ} owner:me`)).toBe(true)
  })
})

describe('proposedAcross', () => {
  it('asks for every finding a possible match waits on, of any project, whatever its status and judgement', () => {
    expect(proposedAcross).toEqual({ q: 'status:all judgement:all identity:proposed' })
  })
})
