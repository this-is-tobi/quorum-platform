import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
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

  it('puts a failure in a destructive alert above the button, and a session that ended in a plain one', async () => {
    const failed = await page('/sign-in?failed=token')
    const alert = failed.find('[data-slot="alert"]')

    expect(alert.classes()).toContain('text-destructive')
    expect(alert.find('[data-shown-text]').text()).toBe('Sign-in failed: the identity provider\'s token did not verify.')
    expect(failed.html().indexOf('data-slot="alert"')).toBeLessThan(failed.html().indexOf('<a '))

    const ended = await page('/sign-in?ended=1')
    expect(ended.find('[data-slot="alert"]').classes()).not.toContain('text-destructive')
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

  it('draws the sign-in as a button as wide as the card, and the host as the text it is', async () => {
    useSession().config.value = { ...useSession().config.value!, issuerHost: `sso${String.fromCharCode(0x202E)}.example.com` }
    const wrapper = await page('/sign-in')

    expect(wrapper.find('a').classes()).toContain('w-full')
    expect(wrapper.find('a').text()).toBe('Sign in with sso<U+202E>.example.com')
  })
})
