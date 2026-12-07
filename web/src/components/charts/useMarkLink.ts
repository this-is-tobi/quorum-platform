import type { RouteLocationRaw } from 'vue-router'
import { useRouter } from 'vue-router'

/**
 * The link of a mark: the address it opens, which a middle click or a copied link reaches, and the click that
 * follows it through the router (a modified click is left to the browser, as RouterLink leaves it).
 */
export function useMarkLink() {
  const router = useRouter()

  /** The address a target resolves to, or none for a mark that links nowhere. */
  function hrefOf(to: RouteLocationRaw | undefined): string | undefined {
    return to === undefined ? undefined : router.resolve(to).href
  }

  /** Follows a plain left click on a mark through the router. */
  function follow(event: MouseEvent, to: RouteLocationRaw | undefined) {
    if (to === undefined || event.defaultPrevented || event.button !== 0 || event.metaKey || event.altKey || event.ctrlKey || event.shiftKey) {
      return
    }
    event.preventDefault()
    void router.push(to)
  }

  return { hrefOf, follow }
}
