import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import DoorSeats from '~/components/DoorSeats.vue'
import RunMark from '~/components/marks/RunMark.vue'
import ProblemNotice from '~/components/ProblemNotice.vue'
import { useSession } from '~/composables/useSession'
import SignInPage from './SignInPage.vue'

async function page(location: string) {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/sign-in', component: SignInPage }, { path: '/:path(.*)*', component: { render: () => null } }] })
  await router.push(location)
  const wrapper = mount(SignInPage, { global: { plugins: [router] } })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  useSession().reset()
  useSession().config.value = { version: '0.1.0', mode: 'oidc', issuerHost: 'keycloak.example.com', quorum: { first: '0.18.0', last: '0.22.0' }, cspReportOnly: false, roles: [] }
})

describe('signInPage', () => {
  it('invites a person to sign in at the identity provider, by its host', async () => {
    const wrapper = await page('/sign-in')

    expect(wrapper.find('h1').text()).toBe('Sign in to quorum-platform')
    expect(wrapper.text()).toContain('Your organization\'s findings, kept across runs and triaged.')
    const button = wrapper.find('a')
    expect(button.text()).toBe('Sign in with keycloak.example.com')
    expect(button.attributes('href')).toBe('/auth/login?return=%2F')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('has the sign-in return to where the person was going', async () => {
    const wrapper = await page('/sign-in?return=%2Fupload')

    expect(wrapper.find('a').attributes('href')).toBe('/auth/login?return=%2Fupload')
  })

  it('never has a sign-in return to another origin', async () => {
    const wrapper = await page('/sign-in?return=https%3A%2F%2Fevil.example.com%2F')

    expect(wrapper.find('a').attributes('href')).toBe('/auth/login?return=%2F')
  })

  it.each([
    ['?failed=expired', 'Sign-in failed: it took longer than 10 minutes, or the link was used already.'],
    ['?failed=refused&code=access_denied', 'Sign-in failed: the identity provider refused it (access_denied).'],
    ['?failed=issuer', 'Sign-in failed: the answer names another identity provider than this platform\'s.'],
    ['?failed=exchange', 'Sign-in failed: the identity provider did not exchange the code.'],
    ['?failed=token', 'Sign-in failed: the identity provider\'s token did not verify.'],
    ['?failed=unavailable', 'The identity provider did not answer: try again in a few seconds.'],
    ['?ended=1', 'Your session ended: sign in again.'],
  ])('says what went wrong after %s', async (query, words) => {
    const wrapper = await page(`/sign-in${query}`)

    expect(wrapper.find('[role="alert"]').text()).toBe(words)
    expect(wrapper.find('a').exists()).toBe(true)
  })

  it('puts a failure in a sheet with the mark of a refusal above the button, and a session that ended with its own', async () => {
    const failed = await page('/sign-in?failed=token')
    const notice = failed.findComponent(ProblemNotice)

    expect(notice.find('[data-slot="alert"]').classes()).toContain('qp-sheet')
    expect(notice.findComponent(RunMark).props('state')).toBe('refused')
    expect(notice.find('button').exists()).toBe(false)
    expect(notice.find('[data-shown-text]').text()).toBe('Sign-in failed: the identity provider\'s token did not verify.')
    expect(failed.html().indexOf('data-slot="alert"')).toBeLessThan(failed.html().indexOf('<a '))

    const ended = await page('/sign-in?ended=1')
    expect(ended.findComponent(ProblemNotice).findComponent(RunMark).exists()).toBe(false)
    expect(ended.findComponent(ProblemNotice).find('svg.lucide-info').exists()).toBe(true)
  })

  it('opens on the door\'s seats, above what the page says', async () => {
    const wrapper = await page('/sign-in')

    expect(wrapper.findAllComponents(DoorSeats)).toHaveLength(1)
    expect(wrapper.html().indexOf('<figure')).toBeLessThan(wrapper.html().indexOf('<h1'))
    expect(wrapper.find('h1').classes()).toContain('qp-title')
  })

  it('says to a person still signed in why they were not confirmed, and leads to another try and back to where they were', async () => {
    useSession().me.value = { name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada', mode: 'oidc', role: 'admin', permissions: [], projects: 0, noAdmin: false, stepUp: { secondsLeft: 0, how: 'provider' } }

    const wrapper = await page('/sign-in?failed=step-up-person&step-up=true&return=%2Fsettings%2Fmembers%3Fq%3Da')

    expect(wrapper.find('h1').text()).toBe('Confirm it is you')
    expect(wrapper.text()).toContain('Changing who can do what needs a sign-in from the last 10 minutes.')
    expect(wrapper.find('[role="alert"]').text()).toBe('Someone else signed in. Nothing was changed.')
    expect(wrapper.findAll('a').map(link => [link.text(), link.attributes('href')])).toEqual([
      ['Sign in again', '/auth/login?step-up=true&return=%2Fsettings%2Fmembers%3Fq%3Da'],
      ['Go back', '/settings/members?q=a'],
    ])
    expect(wrapper.findAll('a').map(link => link.classes().includes('min-h-13'))).toEqual([true, true])
  })

  it('leads nowhere off the platform from there, whatever the address says', async () => {
    useSession().me.value = { name: 'Ada', issuerHost: 'keycloak.example.com', subject: 'ada', mode: 'oidc', role: 'admin', permissions: [], projects: 0, noAdmin: false, stepUp: { secondsLeft: 0, how: 'provider' } }

    const wrapper = await page('/sign-in?failed=step-up-time&step-up=true&return=https%3A%2F%2Fevil.example.com%2F')

    expect(wrapper.findAll('a').map(link => link.attributes('href'))).toEqual(['/auth/login?step-up=true&return=%2F', '/'])
  })

  it('invites a person who is signed out to sign in, at an address of a step-up too', async () => {
    const wrapper = await page('/sign-in?failed=refused&code=access_denied&step-up=true&return=%2Fsettings%2Fmembers')

    expect(wrapper.find('h1').text()).toBe('Sign in to quorum-platform')
    expect(wrapper.find('[role="alert"]').text()).toBe('Sign-in failed: the identity provider refused it (access_denied).')
    expect(wrapper.findAll('a').map(link => link.attributes('href'))).toEqual(['/auth/login?return=%2Fsettings%2Fmembers'])
  })

  it('draws the sign-in as a button 52 px high that wraps rather than cut a long host, the host as the text it is', async () => {
    useSession().config.value = { ...useSession().config.value!, issuerHost: `sso${String.fromCharCode(0x202E)}.example.com` }
    const wrapper = await page('/sign-in')

    expect(wrapper.find('a').classes()).toEqual(expect.arrayContaining(['min-h-13', 'whitespace-normal', 'max-w-full']))
    expect(wrapper.find('a').classes()).not.toContain('whitespace-nowrap')
    expect(wrapper.find('a').text()).toBe('Sign in with sso<U+202E>.example.com')
  })
})
