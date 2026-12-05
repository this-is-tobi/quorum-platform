import { expect, reportsCounted, test } from './fixtures'
import { main, reportBound } from './server'

// The last spec of each browser, which the configuration runs as that browser's teardown (PF36): the
// platform counts the policy reports it received, and the suite caused none (PF35). The count is the
// server's, shared by the three browsers, so what each teardown reads holds its own browser's reports and
// those of the browsers before it.
//
// What is known. A browser sends its reports itself, in its own time: the control of `policy.spec.ts` shows
// that Firefox and WebKit deliver a report of the deliberate violation to the second server's count within
// `reportBound`, and that headless Chromium delivers none here, which is why the `violations` fixture of every
// spec exists: it holds Chromium's violations, those of Trusted Types too, which the three browsers enforce.
// This spec waits the same bound before it reads, so that a report still on its way is not missed, and it
// reads the platform's own metrics: an answer that is not one is no zero.
test('caused zero policy reports over the whole suite', async ({ request }) => {
  await new Promise(resolve => setTimeout(resolve, reportBound))

  expect(await reportsCounted(request, main)).toBe(0)
})
