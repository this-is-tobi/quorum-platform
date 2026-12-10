import { ApiProblem } from '~/lib/api'
import { shownText } from '~/lib/shown-text'
import { failureWords } from '~/lib/words/problems'
import { signOutRefused, signOutUnreached } from '~/lib/words/shell'
import { useSession } from './useSession'
import { useToast } from './useToast'

/**
 * The one way out of a session, for the person's menu and for the page of a person who holds no role.
 * A sign-out that failed leaves the person signed in, and says why in a toast (PF88). One the platform
 * answered 401 found the session over already: the router's handler has opened the sign-in page, and
 * there is nothing to say.
 */
export function useSignOut(): { signOut: () => Promise<void> } {
  const session = useSession()
  const { fail } = useToast()

  async function signOut() {
    let target: string
    try {
      target = await session.signOut()
    } catch (error) {
      if (error instanceof ApiProblem && error.status === 401) {
        return
      }
      fail(shownText(error instanceof ApiProblem ? signOutRefused(error.title) : failureWords(signOutUnreached, error)))
      return
    }
    window.location.assign(target)
  }

  return { signOut }
}
