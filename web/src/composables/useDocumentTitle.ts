import { watchEffect } from 'vue'
import { useRoute } from 'vue-router'
import { crumbsOf, documentTitle } from '~/router'

/**
 * Keeps the document's title the route's crumbs, last first, then the product (Decision 16), for as long as
 * the layout that calls it is mounted. It follows the crumbs, so a project's name that arrives with the list
 * reaches the title too.
 */
export function useDocumentTitle(): void {
  const route = useRoute()
  watchEffect(() => {
    document.title = documentTitle(crumbsOf(route))
  })
}
