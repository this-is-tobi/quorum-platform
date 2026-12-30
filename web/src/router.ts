import type { RouteLocationNamedRaw, RouteLocationNormalized, RouteLocationRaw, RouteMeta, Router, RouteRecordRaw, RouterHistory, RouterScrollBehavior } from 'vue-router'
import type { ApiProblem } from '~/lib/api'
import type { components } from '~/types/api'
import { nextTick } from 'vue'
import { createRouter, createWebHistory, START_LOCATION } from 'vue-router'
import { slowAfter } from '~/composables/useLoad'
import { watchPageLoads } from '~/composables/usePageFailure'
import { useProjects } from '~/composables/useProjects'
import { holdsRole, useSession } from '~/composables/useSession'
import { asksToConfirm, placeFocusAfterStepUp } from '~/composables/useStepUp'
import { shownText } from '~/lib/shown-text'
import { pageNames, productName, titleJoiner } from '~/lib/words/shell'
import { numbered } from '~/lib/words/values'

/** One step from the projects page to a page, which the document's title names. */
export interface Crumb {
  label: string
  /** The label stands in for a name not known yet (a project's slug before the list is read): the title leaves it out. */
  provisional?: boolean
}

declare module 'vue-router' {
  interface RouteMeta {
    /** A page a person may open without signing in. */
    public?: boolean
    /** The layout that frames the page: the app's shell, or a bare card for the pages before a person has a role. */
    layout: 'app' | 'bare'
    /** The steps from the projects page to the page, which are, last first, the document's title. */
    crumbs: (route: RouteLocationNormalized) => Crumb[]
    /** What a page that is the queue lists: one project's findings, or the organization's across its projects. */
    scope?: 'project' | 'org'
  }
}

/**
 * The document's title: the crumbs, last first, then the product. The projects page every crumb list starts
 * from is left out of a longer list, since every page of the app would say it, and so is a crumb that stands in
 * for a name not known yet: the title names the page alone until then, and never a slug. Each label is drawn as
 * the text it is, as a person or a result may have written it.
 */
export function documentTitle(crumbs: Crumb[]): string {
  const named = (crumbs.length > 1 ? crumbs.slice(1) : crumbs).filter(crumb => crumb.provisional !== true)
  return shownText([...named.map(crumb => crumb.label).reverse(), productName].join(titleJoiner))
}

type Project = components['schemas']['Project']

/**
 * The crumbs of the route the app is on. The route before the first navigation has settled, which a page that
 * did not load leaves it on, names no page, so it has none.
 */
export function crumbsOf(route: RouteLocationNormalized): Crumb[] {
  return (route.meta.crumbs as RouteMeta['crumbs'] | undefined)?.(route) ?? []
}

const home: Crumb = { label: pageNames.projects }

// A project's crumb is its name once the list is loaded, and its slug, provisionally, until then.
function projectCrumb(route: RouteLocationNormalized): Crumb {
  const slug = String(route.params.project)
  const name = useProjects().list.value?.find(project => project.slug === slug)?.name
  return { label: name ?? slug, provisional: name === undefined }
}

const projectPage = (label: string) => (route: RouteLocationNormalized): Crumb[] => [home, projectCrumb(route), { label }]

// Who holds what on the project is a page of its settings.
function projectMembers(route: RouteLocationNormalized): Crumb[] {
  return [home, projectCrumb(route), { label: pageNames.settings }, { label: pageNames.members }]
}

// A page numbered within one of the project's lists.
function numberedPage(label: string, param: 'finding' | 'run') {
  return (route: RouteLocationNormalized): Crumb[] => [home, projectCrumb(route), { label }, { label: numbered(Number(route.params[param])) }]
}

const chooser = { name: 'upload-chooser' } as const

/**
 * Where `/upload` goes (Decision 17): the upload of the project last visited when the list holds it and it takes
 * results (an archived project refuses them), else the chooser, the upload with no project, whose `Project` select picks one.
 */
export function uploadTarget(list: Project[], remembered: string | null): RouteLocationNamedRaw {
  return remembered !== null && list.some(project => project.slug === remembered && project.archivedAt === undefined)
    ? { name: 'upload', params: { project: remembered } }
    : chooser
}

// A cold load has no list yet, and a redirect is synchronous, so the route waits for the shell's one load. A list
// that did not load leaves the chooser, which says so.
async function chooseUpload(to: RouteLocationNormalized): Promise<true | RouteLocationRaw> {
  const projects = useProjects()
  await projects.load()
  const target = uploadTarget(projects.list.value ?? [], projects.visited.value)
  return target === chooser ? true : { ...target, query: to.query, hash: to.hash }
}

/**
 * The app's routes, each page loaded alone when it is first opened. The shell answers every path that is not the
 * API's, the sign-in's or an asset, so the router decides what a path shows (Decision 17): the projects, the
 * findings across projects, a project's dashboard, queue, findings, runs, blind labels, upload, settings, members and the page where a person
 * allows a terminal's code, the upload that has no project yet, the members, the teams, a team, the
 * platform and the audit log of the settings, and for a path it does not know the not-found page. 0.1.0's `/projects/:project/summary`
 * and `/admin`, and `/projects`, which held the list of projects before `/` did, redirect to their new addresses, with the
 * query and the hash kept, and `/upload` to the upload of the project last visited.
 */
export const routes: RouteRecordRaw[] = [
  { path: '/sign-in', name: 'sign-in', component: () => import('~/pages/SignInPage.vue'), meta: { public: true, layout: 'bare', crumbs: () => [{ label: pageNames.signIn }] } },
  { path: '/sign-in/local', name: 'sign-in-local', component: () => import('~/pages/LocalSignInPage.vue'), meta: { public: true, layout: 'bare', crumbs: () => [{ label: pageNames.signIn }] } },
  { path: '/no-role', name: 'no-role', component: () => import('~/pages/NoRolePage.vue'), meta: { layout: 'bare', crumbs: () => [{ label: pageNames.noRole }] } },
  { path: '/', name: 'projects', component: () => import('~/pages/ProjectsPage.vue'), meta: { layout: 'app', crumbs: () => [home] } },
  { path: '/projects', redirect: { name: 'projects' } },
  { path: '/projects/:project', name: 'dashboard', component: () => import('~/pages/DashboardPage.vue'), meta: { layout: 'app', crumbs: projectPage(pageNames.dashboard) } },
  { path: '/projects/:project/summary', redirect: { name: 'dashboard' } },
  { path: '/findings', name: 'findings', component: () => import('~/pages/QueuePage.vue'), meta: { layout: 'app', scope: 'org', crumbs: () => [home, { label: pageNames.findings }] } },
  { path: '/projects/:project/findings', name: 'queue', component: () => import('~/pages/QueuePage.vue'), meta: { layout: 'app', scope: 'project', crumbs: projectPage(pageNames.findings) } },
  { path: '/projects/:project/findings/:finding(\\d+)', name: 'finding', component: () => import('~/pages/FindingPage.vue'), meta: { layout: 'app', crumbs: numberedPage(pageNames.findings, 'finding') } },
  { path: '/projects/:project/runs', name: 'runs', component: () => import('~/pages/RunsPage.vue'), meta: { layout: 'app', crumbs: projectPage(pageNames.runs) } },
  { path: '/projects/:project/runs/:run(\\d+)', name: 'run', component: () => import('~/pages/RunPage.vue'), meta: { layout: 'app', crumbs: numberedPage(pageNames.runs, 'run') } },
  { path: '/projects/:project/labels', name: 'blind-labels', component: () => import('~/pages/BlindLabelsPage.vue'), meta: { layout: 'app', crumbs: projectPage(pageNames.labels) } },
  { path: '/projects/:project/upload', name: 'upload', component: () => import('~/pages/UploadPage.vue'), meta: { layout: 'app', crumbs: projectPage(pageNames.upload) } },
  { path: '/projects/:project/settings', name: 'project-settings', component: () => import('~/pages/ProjectSettingsPage.vue'), meta: { layout: 'app', crumbs: projectPage(pageNames.settings) } },
  { path: '/projects/:project/settings/members', name: 'project-members', component: () => import('~/pages/ProjectMembersPage.vue'), meta: { layout: 'app', crumbs: projectMembers } },
  { path: '/projects/:project/device', name: 'device', component: () => import('~/pages/DeviceSignInPage.vue'), meta: { layout: 'app', crumbs: projectPage(pageNames.device) } },
  { path: '/upload', name: 'upload-chooser', component: () => import('~/pages/UploadPage.vue'), beforeEnter: chooseUpload, meta: { layout: 'app', crumbs: () => [home, { label: pageNames.upload }] } },
  { path: '/settings/members', name: 'members', component: () => import('~/pages/MembersPage.vue'), meta: { layout: 'app', crumbs: () => [home, { label: pageNames.members }] } },
  { path: '/settings/teams', name: 'teams', component: () => import('~/pages/TeamsPage.vue'), meta: { layout: 'app', crumbs: () => [home, { label: pageNames.teams }] } },
  { path: '/settings/teams/:team', name: 'team', component: () => import('~/pages/TeamPage.vue'), meta: { layout: 'app', crumbs: route => [home, { label: pageNames.teams }, { label: String(route.params.team) }] } },
  { path: '/settings/platform', name: 'platform', component: () => import('~/pages/PlatformPage.vue'), meta: { layout: 'app', crumbs: () => [home, { label: pageNames.platform }] } },
  { path: '/settings/audit', name: 'audit-log', component: () => import('~/pages/AuditLogPage.vue'), meta: { layout: 'app', crumbs: () => [home, { label: pageNames.audit }] } },
  { path: '/admin', redirect: { name: 'members' } },
  { path: '/:path(.*)*', name: 'not-found', component: () => import('~/pages/NotFoundPage.vue'), meta: { layout: 'app', crumbs: () => [home, { label: pageNames.nothingHere }] } },
]

// The control that held the focus is gone, or hidden: the page it was on has left.
function focusIsLost(): boolean {
  const held = document.activeElement
  return held === null || held === document.body || !held.isConnected || held.closest('[hidden]') !== null
}

/**
 * Where the focus goes when the page changes, so that it is never left on `body` (WCAG 2.4.3): after a change of path,
 * once the new page is drawn, the page's content takes it when the control that held it has gone, and a focus still on
 * a live control (a link of the bar) stays. The first navigation and a change of the query or the hash alone move nothing.
 */
export function placeFocusAfterNavigation(router: Router): void {
  router.afterEach(async (to, from, failure) => {
    if (failure || from === START_LOCATION || to.path === from.path) {
      return
    }
    await nextTick()
    if (focusIsLost()) {
      document.getElementById('main')?.focus({ preventScroll: true })
    }
  })
}

// What a page wears while its first draw is still to come: the projects page, whose rows wait for their figures.
const drawPending = '[data-draw-pending]'
// A little over `slowAfter`, past which such a page draws what it has: one that never draws does not hold the position.
const drawWait = slowAfter + 100

// Answers once no page says its first draw is still to come, or at the end of the wait.
function firstDraw(): Promise<void> {
  return new Promise((resolve) => {
    const observer = new MutationObserver(() => {
      if (document.querySelector(drawPending) === null) {
        end()
      }
    })
    const late = setTimeout(end, drawWait)
    function end() {
      observer.disconnect()
      clearTimeout(late)
      resolve()
    }
    observer.observe(document.body, { subtree: true, childList: true, attributeFilter: ['data-draw-pending'] })
  })
}

/**
 * Where the window goes after a navigation. Back and Forward return to where the person was: on a page whose first draw is
 * still to come, once it is drawn, since there is no place to go back to in a list that is not there. A navigation made
 * meanwhile is not moved: the router drops the position of a route it has left. A change of the query or the
 * hash alone (the queue's filters) keeps the scroll. A new page opens at the part its link names, when the page holds an
 * element of that id, with the room of `scroll-padding-top` above it, as the focus and the CSS give it; else at its top.
 *
 * The part a link names has to be asked for: the page's own focus scrolls it into view as it is drawn, and the router
 * scrolls to the top after that, which on a screen shorter than the page's head leaves the focus out of sight.
 */
const scrollAfterNavigation: RouterScrollBehavior = (to, from, saved) => {
  if (saved) {
    return document.querySelector(drawPending) === null ? saved : firstDraw().then(() => saved)
  }
  if (to.path === from.path) {
    return false
  }
  if (to.hash.length > 1 && document.getElementById(to.hash.slice(1))) {
    const below = Number.parseFloat(getComputedStyle(document.documentElement).scrollPaddingTop)
    return { el: to.hash, top: Number.isFinite(below) ? below : 0 }
  }
  return { top: 0 }
}

/**
 * A router over the app's routes, whose guard sends a person where their session says they
 * belong: the sign-in page of the platform's mode when no one is signed in, the no-role page
 * when they hold no role anywhere, and away from both once they do, unless the address asks them to confirm it is them and has
 * something to say or a code to take. What a person whose roles are on projects alone may do
 * is in the list of projects, which every page then waits for, so that none says first that they cannot. When the platform did not load, the
 * frame says so, and the guard lets the navigation be. A page whose code did not load is asked for again, once,
 * and then said so in the frame.
 */
export function createAppRouter(history: RouterHistory = createWebHistory()): Router {
  const router = createRouter({ history, routes, scrollBehavior: scrollAfterNavigation })
  placeFocusAfterNavigation(router)
  placeFocusAfterStepUp(router)
  watchPageLoads(router)
  router.beforeEach(async (to): Promise<boolean | RouteLocationRaw> => {
    const session = useSession()
    await session.load()
    if (session.failure.value !== undefined) {
      return true
    }
    const signInPage = session.config.value?.mode === 'local' ? 'sign-in-local' : 'sign-in'
    const me = session.me.value
    if (to.meta.public) {
      const confirms = asksToConfirm(to.query) && (signInPage === 'sign-in-local' || to.query.failed !== undefined)
      if (me && !confirms) {
        return holdsRole(me) ? '/' : { name: 'no-role' }
      }
      return to.name === signInPage ? true : { name: signInPage, query: to.query }
    }
    if (!me) {
      return { name: signInPage, query: to.fullPath === '/' ? {} : { return: to.fullPath } }
    }
    if (!holdsRole(me)) {
      return to.name === 'no-role' ? true : { name: 'no-role' }
    }
    if (me.role === '') {
      await useProjects().load()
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
