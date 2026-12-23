/** What the sign-in page's address says happened, as the platform's redirects write it. */
interface SignInQuery {
  failed?: unknown
  code?: unknown
  ended?: unknown
}

// Why a person who was asked to sign in again was not taken at it: whole sentences, since they may be signed in still.
const unconfirmed: Record<string, string> = {
  'step-up-time': 'Your identity provider did not say when you signed in, or did not ask you again, so this platform cannot tell that it is you. Nothing was changed, and you are still signed in.',
  'step-up-strength': 'That sign-in was not strong enough for this change: use the way your organization asks for, such as a passkey.',
  'step-up-person': 'Someone else signed in. Nothing was changed.',
}

const causes: Record<string, string> = {
  expired: 'it took longer than 10 minutes, or the link was used already',
  issuer: 'the answer names another identity provider than this platform\'s',
  exchange: 'the identity provider did not exchange the code',
  token: 'the identity provider\'s token did not verify',
}

// RFC 6749's error codes: the platform names one of them or `an error`, and so does this, since
// the address is anyone's to write and nothing else may reach the page as if the platform said it.
const codeWords = new Set(['invalid_request', 'unauthorized_client', 'access_denied', 'unsupported_response_type', 'invalid_scope', 'server_error', 'temporarily_unavailable'])

/**
 * What the sign-in page says first: after a refused callback, `Sign-in failed: <cause>.`; when the
 * provider did not answer, the platform's own title for it; after a step-up that did not confirm the person, why; after a
 * session ended, the words of 401 `auth.session-ended`. Nothing for an address that says none of them.
 */
export function signInNotice(query: SignInQuery): string | undefined {
  if (query.ended !== undefined) {
    return 'Your session ended: sign in again.'
  }
  const failed = typeof query.failed === 'string' ? query.failed : ''
  if (failed === 'unavailable') {
    return 'The identity provider did not answer: try again in a few seconds.'
  }
  if (failed === 'refused') {
    const code = typeof query.code === 'string' && codeWords.has(query.code) ? query.code : 'an error'
    return `Sign-in failed: the identity provider refused it (${code}).`
  }
  if (Object.hasOwn(unconfirmed, failed)) {
    return unconfirmed[failed]
  }
  return Object.hasOwn(causes, failed) ? `Sign-in failed: ${causes[failed]}.` : undefined
}

/** Whether a sign-in page's address asks a person who may be signed in to confirm it is them, as a step-up's does. */
export function asksToConfirm(query: Record<string, unknown>): boolean {
  return query['step-up'] === 'true'
}

/**
 * Where a sign-in sends the person back to: a path of the platform's own, or the root. The
 * server decides again, so this only keeps a link from being built that it would refuse.
 */
export function returnPath(raw: unknown): string {
  if (typeof raw !== 'string' || !raw.startsWith('/') || raw.startsWith('//') || raw.includes('\\')) {
    return '/'
  }
  return raw === '/sign-in' || raw.startsWith('/sign-in/') || raw.startsWith('/sign-in?') ? '/' : raw
}
