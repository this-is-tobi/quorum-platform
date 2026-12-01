import { describe, expect, it } from 'vitest'
import WelcomePage from '~/pages/WelcomePage.vue'
import { router } from './router'

describe('router', () => {
  it('shows the welcome page for the root and for any path it does not know', async () => {
    for (const path of ['/', '/runs/3', '/projects/example/findings/7', '/no/such/page']) {
      await router.push(path)

      expect(router.currentRoute.value.name).toBe('welcome')
      expect(router.currentRoute.value.matched[0]?.components?.default).toBe(WelcomePage)
    }
  })
})
