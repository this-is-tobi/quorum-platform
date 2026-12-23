import { describe, expect, it } from 'vitest'
import {
  administrationLabel,
  allProjects,
  announce,
  archivedGroup,
  archivedSub,
  awaitingFirstRun,
  breadcrumbLabel,
  checkAgainLabel,
  closeMenu,
  comfortableLabel,
  compactLabel,
  contrastLabel,
  crumbSeparator,
  darkLabel,
  densityLabel,
  earlierPages,
  goToOverview,
  hideSidebar,
  identityLine,
  lightLabel,
  localSignIn,
  mainNavLabel,
  moreLabel,
  navTooltip,
  noProjectMatches,
  noProjectYet,
  notFound,
  openMenu,
  organizationLabel,
  pageFailed,
  pageFailedOffSite,
  pageNames,
  platformVersion,
  productName,
  projectsFailed,
  readsQuorum,
  readsResultsOf,
  releaseRange,
  reloadLabel,
  searchProjects,
  showSidebar,
  signOutLabel,
  signOutRefused,
  signOutUnreached,
  skipToPage,
  standardLabel,
  switcherLabel,
  switcherSub,
  systemLabel,
  themeLabel,
  titleJoiner,
  undecidedHidden,
} from './shell'

describe('the shell\'s words', () => {
  it('names the product and the sidebar\'s groups and foot', () => {
    expect(productName).toBe('quorum-platform')
    expect(organizationLabel).toBe('Organization')
    expect(administrationLabel).toBe('Administration')
    expect(readsQuorum('0.18.0', '0.22.0')).toBe('Reads quorum 0.18.0–0.22.x')
    expect(platformVersion('0.2.0')).toBe('quorum-platform 0.2.0')
  })

  it('writes the releases read from the first to the last, whose later patches are read too', () => {
    expect(releaseRange('0.18.0', '0.20.0')).toBe('0.18.0 to 0.20.x')
    expect(releaseRange('0.18.0', '0.20.0', '–')).toBe('0.18.0–0.20.x')
    expect(releaseRange('0.18.0', '0.18.0')).toBe('0.18.0 to 0.18.x')
    expect(releaseRange('0.9.0', '10.11.12', '–')).toBe('0.9.0–10.11.x')
  })

  it('says what the platform reads, in the sidebar and on the first run\'s page', () => {
    expect(readsQuorum('0.18.0', '0.18.0')).toBe('Reads quorum 0.18.0–0.18.x')
    expect(readsResultsOf('0.18.0', '0.19.0')).toBe('Reads results of quorum 0.18.0 to 0.19.x')
  })

  it('names the sidebar\'s buttons', () => {
    expect([hideSidebar, showSidebar, openMenu, closeMenu]).toEqual(['Hide the sidebar', 'Show the sidebar', 'Open the menu', 'Close the menu'])
  })

  it('names the landmarks a screen reader lists', () => {
    expect([skipToPage, mainNavLabel, breadcrumbLabel, earlierPages, switcherLabel]).toEqual(['Skip to the page', 'Main', 'Breadcrumb', 'Earlier pages', 'Choose a project'])
  })

  it('names the pages the sidebar and the breadcrumbs share', () => {
    expect(pageNames).toEqual({
      overview: 'Overview',
      projects: 'Projects',
      dashboard: 'Dashboard',
      findings: 'Findings',
      runs: 'Runs',
      labels: 'Blind labels',
      upload: 'Upload',
      settings: 'Settings',
      device: 'Allow a submission',
      members: 'Members',
      teams: 'Teams',
      platform: 'Platform',
      audit: 'Audit log',
      nothingHere: 'Nothing here',
      signIn: 'Sign in',
      noRole: 'No role',
    })
  })

  it('hides the count\'s word from the eye, and says it in the tooltip of a collapsed item', () => {
    expect(undecidedHidden).toBe(' undecided')
    expect(navTooltip('Findings')).toBe('Findings')
    expect(navTooltip('Findings', 12)).toBe('Findings, 12 undecided')
    expect(navTooltip('Findings', 1204)).toBe('Findings, 1,204 undecided')
  })

  it('names the switcher\'s controls', () => {
    expect([searchProjects, noProjectMatches, allProjects, archivedGroup, awaitingFirstRun, noProjectYet, archivedSub])
      .toEqual(['Search projects', 'No project matches.', 'All projects', 'Archived', 'awaiting first run', 'No project yet', 'archived'])
  })

  it('says what a project\'s last run came to, under its name', () => {
    const now = new Date('2026-12-07T14:00:00Z')
    expect(switcherSub('main', { status: 'read', receivedAt: '2026-12-07T12:00:00Z' }, now)).toBe('main · 2h ago')
    expect(switcherSub('main', { status: 'stored-unread', receivedAt: '2026-12-07T12:00:00Z' }, now)).toBe('main · stored, not read')
    expect(switcherSub('main', { status: 'refused', receivedAt: '2026-12-07T12:00:00Z' }, now)).toBe('main · refused when read')
    expect(switcherSub('main', undefined, now)).toBe('awaiting first run')
  })

  it('names the person\'s menu', () => {
    expect([themeLabel, contrastLabel, densityLabel]).toEqual(['Theme', 'Contrast', 'Density'])
    expect([systemLabel, lightLabel, darkLabel]).toEqual(['System', 'Light', 'Dark'])
    expect([standardLabel, moreLabel]).toEqual(['Standard', 'More'])
    expect([comfortableLabel, compactLabel]).toEqual(['Comfortable', 'Compact'])
    expect(signOutLabel).toBe('Sign out')
    expect(checkAgainLabel).toBe('Check again')
    expect(localSignIn).toBe('a one-time code on this machine · admin')
    expect(identityLine('sso.example.com', 'admin')).toBe('sso.example.com · admin')
    expect(announce('Theme', 'Dark')).toBe('Theme is now Dark.')
  })

  it('says a sign-out that did not happen', () => {
    expect(signOutRefused('The identity provider did not answer.')).toBe('The platform did not sign you out: The identity provider did not answer. Try again.')
    expect(signOutUnreached).toBe('The sign-out did not reach the platform')
  })

  it('says the projects did not load, and how to go on', () => {
    expect(projectsFailed('Something went wrong on the platform\'s side.')).toBe('Projects did not load: Something went wrong on the platform\'s side. Reload to try again.')
    expect(reloadLabel).toBe('Reload')
  })

  it('says the page that is not there, with its path as the text it is, and the way back', () => {
    expect(notFound('/nothing/here')).toBe('Nothing here: /nothing/here is no page of the platform.')
    expect(notFound(`/a${String.fromCharCode(0x202E)}b`)).toBe('Nothing here: /a<U+202E>b is no page of the platform.')
    expect(goToOverview).toBe('Go to the overview')
  })

  it('says a page whose code did not load, and how to go on', () => {
    expect(pageFailed).toBe('This page did not load. Reload to try again.')
    expect(pageFailedOffSite).toBe('This page did not load.')
  })

  it('writes the crumbs\' separator and the title\'s joiner', () => {
    expect(crumbSeparator).toBe('›')
    expect(titleJoiner).toBe(' · ')
  })
})
