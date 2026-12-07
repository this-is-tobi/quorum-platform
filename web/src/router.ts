import type { RouteLocationNormalized, RouteLocationRaw, Router, RouteRecordRaw, RouterHistory } from 'vue-router'
import type { ApiProblem } from '~/lib/api'
import { createRouter, createWebHistory } from 'vue-router'
import { useProjects } from '~/composables/useProjects'
import { useSession } from '~/composables/useSession'
import { shownText } from '~/lib/shown-text'
import { numberCrumb, pageNames, productName, titleJoiner } from '~/lib/words/shell'

/** One step of the breadcrumbs: what it says, and where it goes unless it is the page itself. */
export interface Crumb {
  label: string
  to?: RouteLocationRaw
}

declare module 'vue-router' {
  interface RouteMeta {
    /** A page a person may open without signing in. */
    public?: boolean
    /** The layout that frames the page: the app's shell, or a bare card for the pages before a person has a role. */
    layout: 'app' | 'bare'
    /** The steps from the overview to the page, which are the breadcrumbs and, last first, the document's title. */
    crumbs: (route: RouteLocationNormalized) => Crumb[]
  }
}

/**
 * The document's title: the crumbs, last first, then the product. The overview every crumb list starts
 * from is left out of a longer list, since every page of the app would say it. Each label is drawn as the
 * text it is, as a person or a result may have written it.
 */
export function documentTitle(crumbs: Crumb[]): string {
  const named = crumbs.length > 1 ? crumbs.slice(1) : crumbs
  return shownText([...named.map(crumb => crumb.label).reverse(), productName].join(titleJoiner))
}

const overview: Crumb = { label: pageNames.overview, to: { name: 'welcome' } }

// A project's crumb is its name once the list is loaded, and its slug until then; it leads to its dashboard.
function projectCrumb(route: RouteLocationNormalized): Crumb {
  const slug = String(route.params.project)
  const name = useProjects().list.value?.find(project => project.slug === slug)?.name
  return { label: name ?? slug, to: { name: 'summary', params: { project: slug } } }
}

const projectPage = (label: string) => (route: RouteLocationNormalized): Crumb[] => [overview, projectCrumb(route), { label }]

// A page numbered within one of the project's lists: the list's crumb leads back to it.
function numberedPage(list: 'queue' | 'runs', label: string, param: 'finding' | 'run') {
  return (route: RouteLocationNormalized): Crumb[] => [
    overview,
    projectCrumb(route),
    { label, to: { name: list, params: { project: String(route.params.project) } } },
    { label: numberCrumb(Number(route.params[param])) },
  ]
}

/**
 * The app's routes. The shell answers every path that is not the API's, the sign-in's or
 * an asset, so the router decides what a path shows: a project's queue and its findings by number,
 * its runs, a run by number and its summary, the upload, the admin page, and for a path it does not
 * know the first run, which leads on to a project's queue.
 */
const routes: RouteRecordRaw[] = [
  { path: '/sign-in', name: 'sign-in', component: () => import('~/pages/SignInPage.vue'), meta: { public: true, layout: 'bare', crumbs: () => [{ label: pageNames.signIn }] } },
  { path: '/sign-in/local', name: 'sign-in-local', component: () => import('~/pages/LocalSignInPage.vue'), meta: { public: true, layout: 'bare', crumbs: () => [{ label: pageNames.signIn }] } },
  { path: '/no-role', name: 'no-role', component: () => import('~/pages/NoRolePage.vue'), meta: { layout: 'bare', crumbs: () => [{ label: pageNames.noRole }] } },
  { path: '/projects/:project/findings', name: 'queue', component: () => import('~/pages/QueuePage.vue'), meta: { layout: 'app', crumbs: projectPage(pageNames.findings) } },
  { path: '/projects/:project/findings/:finding(\\d+)', name: 'finding', component: () => import('~/pages/FindingPage.vue'), meta: { layout: 'app', crumbs: numberedPage('queue', pageNames.findings, 'finding') } },
  { path: '/projects/:project/runs', name: 'runs', component: () => import('~/pages/RunsPage.vue'), meta: { layout: 'app', crumbs: projectPage(pageNames.runs) } },
  { path: '/projects/:project/runs/:run(\\d+)', name: 'run', component: () => import('~/pages/RunPage.vue'), meta: { layout: 'app', crumbs: numberedPage('runs', pageNames.runs, 'run') } },
  { path: '/projects/:project/summary', name: 'summary', component: () => import('~/pages/SummaryPage.vue'), meta: { layout: 'app', crumbs: projectPage(pageNames.dashboard) } },
  { path: '/upload', name: 'upload', component: () => import('~/pages/UploadPage.vue'), meta: { layout: 'app', crumbs: () => [overview, { label: pageNames.upload }] } },
  { path: '/admin', name: 'admin', component: () => import('~/pages/AdminPage.vue'), meta: { layout: 'app', crumbs: () => [overview, { label: pageNames.members }] } },
  { path: '/:path(.*)*', name: 'welcome', component: () => import('~/pages/WelcomePage.vue'), meta: { layout: 'app', crumbs: () => [{ label: pageNames.overview }] } },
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
