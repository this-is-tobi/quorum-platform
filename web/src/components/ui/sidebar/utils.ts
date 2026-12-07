import type { ComputedRef, Ref } from 'vue'
import { createContext } from 'reka-ui'

const SIDEBAR_STORAGE_KEY = 'qp-sidebar'
export const SIDEBAR_WIDTH = '16rem'
export const SIDEBAR_WIDTH_MOBILE = '18rem'
export const SIDEBAR_WIDTH_ICON = '3rem'
export const SIDEBAR_MOBILE_BREAKPOINT = 1024

/** Whether the person left the sidebar open: it is kept in this browser as `collapsed`, and absent when open. */
export function readSidebarOpen(): boolean {
  try {
    return localStorage.getItem(SIDEBAR_STORAGE_KEY) !== 'collapsed'
  } catch {
    // Storage can be blocked, as in a private window: the sidebar starts open.
    return true
  }
}

/** Keeps the person's choice of the sidebar's width in this browser; storage that refuses keeps it for the page alone. */
export function keepSidebarOpen(open: boolean): void {
  try {
    if (open) {
      localStorage.removeItem(SIDEBAR_STORAGE_KEY)
    } else {
      localStorage.setItem(SIDEBAR_STORAGE_KEY, 'collapsed')
    }
  } catch {
    // As above: the choice lasts as long as the page.
  }
}

export const [useSidebar, provideSidebarContext] = createContext<{
  state: ComputedRef<'expanded' | 'collapsed'>
  open: Ref<boolean>
  setOpen: (value: boolean) => void
  isMobile: Ref<boolean>
  openMobile: Ref<boolean>
  setOpenMobile: (value: boolean) => void
  toggleSidebar: () => void
}>('Sidebar')
