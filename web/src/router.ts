import type { RouteLocationRaw, Router, RouteRecordRaw, RouterHistory } from 'vue-router'
import type { ApiProblem } from '~/lib/api'
import { createRouter, createWebHistory } from 'vue-router'
import { useSession } from '~/composables/useSession'
import AdminPage from '~/pages/AdminPage.vue'
import FindingPage from '~/pages/FindingPage.vue'
import LocalSignInPage from '~/pages/LocalSignInPage.vue'
import NoRolePage from '~/pages/NoRolePage.vue'
import QueuePage from '~/pages/QueuePage.vue'
import RunPage from '~/pages/RunPage.vue'
import RunsPage from '~/pages/RunsPage.vue'
import SignInPage from '~/pages/SignInPage.vue'
import SummaryPage from '~/pages/SummaryPage.vue'
import UploadPage from '~/pages/UploadPage.vue'
import WelcomePage from '~/pages/WelcomePage.vue'

declare module 'vue-router' {
  interface RouteMeta {
    /** A page a person may open without signing in. */
    public?: boolean
    /** What the frame calls the page: `quorum · <project> · <view>`. */
    view: string
  }
}

/**
 * The app's routes. The shell answers every path that is not the API's, the sign-in's or
 * an asset, so the router decides what a path shows: a project's queue and its findings by number,
 * its runs, a run by number and its summary, the upload, the admin page, and for a path it does not
 * know the first run, which leads on to a project's queue.
 */
const routes: RouteRecordRaw[] = [
  { path: '/sign-in', name: 'sign-in', component: SignInPage, meta: { public: true, view: 'Sign in' } },
  { path: '/sign-in/local', name: 'sign-in-local', component: LocalSignInPage, meta: { public: true, view: 'Sign in' } },
  { path: '/no-role', name: 'no-role', component: NoRolePage, meta: { view: 'No role' } },
  { path: '/projects/:project/findings', name: 'queue', component: QueuePage, meta: { view: 'Queue' } },
  { path: '/projects/:project/findings/:finding(\\d+)', name: 'finding', component: FindingPage, meta: { view: 'Finding' } },
  { path: '/projects/:project/runs', name: 'runs', component: RunsPage, meta: { view: 'Runs' } },
  { path: '/projects/:project/runs/:run(\\d+)', name: 'run', component: RunPage, meta: { view: 'Run' } },
  { path: '/projects/:project/summary', name: 'summary', component: SummaryPage, meta: { view: 'Summary' } },
  { path: '/upload', name: 'upload', component: UploadPage, meta: { view: 'Upload' } },
  { path: '/admin', name: 'admin', component: AdminPage, meta: { view: 'Admin' } },
  { path: '/:path(.*)*', name: 'welcome', component: WelcomePage, meta: { view: 'Welcome' } },
]

/**
 * A router over the app's routes, whose guard sends a person where their session says they
 * belong: the sign-in page of the platform's mode when no one is signed in, the no-role page
 * when they hold no role, and away from both once they do. When the platform did not load, the
 * frame says so, and the guard lets the navigation be.
 */
export function createAppRouter(history: RouterHistory = createWebHistory()): Router {
  const router = createRouter({ history, routes })
  router.beforeEach(async (to): Promise<boolean | RouteLocationRaw> => {
    const session = useSession()
    await session.load()
    if (session.failure.value !== undefined) {
      return true
    }
    const signInPage = session.config.value?.mode === 'local' ? 'sign-in-local' : 'sign-in'
    const me = session.me.value
    if (to.meta.public) {
      if (me) {
        return me.role ? '/' : { name: 'no-role' }
      }
      return to.name === signInPage ? true : { name: signInPage, query: to.query }
    }
    if (!me) {
      return { name: signInPage, query: to.fullPath === '/' ? {} : { return: to.fullPath } }
    }
    if (!me.role) {
      return to.name === 'no-role' ? true : { name: 'no-role' }
    }
    return to.name === 'no-role' ? '/' : true
  })
  return router
}

/**
 * Opens the sign-in page, with its words, whenever any answer says the session ended
 * (401 `auth.session-ended`), or asks for a sign-in (401 `auth.required`) while a session was
 * known, as when it was signed out in another tab: who was signed in is forgotten, and the
 * guard picks the page. The page the person was on is where signing in returns them to, as
 * for a navigation made signed out; the server bounds that path again. An `auth.required`
 * with no session known, the first question of a person signed out, changes nothing.
 */
export function openSignInWhenTheSessionEnds(router: Router, onEnded: (handler: (problem: ApiProblem) => void) => void): void {
  onEnded((problem) => {
    if (problem.code === 'auth.required' && !useSession().me.value) {
      return
    }
    const here = router.currentRoute.value
    useSession().me.value = null
    const back = here.meta.public || here.fullPath === '/' ? {} : { return: here.fullPath }
    void router.push({ name: 'sign-in', query: { ended: '1', ...back } })
  })
}

/** The router of the app. */
export const router = createAppRouter()
