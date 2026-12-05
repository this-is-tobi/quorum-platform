/** What the sign-in page's address says happened, as the platform's redirects write it. */
interface SignInQuery {
  failed?: unknown
  code?: unknown
  ended?: unknown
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
 * provider did not answer, the platform's own title for it; after a session ended, the words of 401
 * `auth.session-ended`. Nothing for an address that says none of them.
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
  return Object.hasOwn(causes, failed) ? `Sign-in failed: ${causes[failed]}.` : undefined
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
