/**
 * Redirect with a relative Location header. The browser resolves it against the
 * URL it is on, so redirects never leak an internal hostname and work on every
 * domain the panel is served from (request.url in route handlers doesn't always
 * reflect the public host). Route handlers only: proxy.ts must redirect to
 * absolute URLs.
 */
export function relativeRedirect(
  pathWithQuery: string,
  status: 302 | 303 | 307 = 307
): Response {
  return new Response(null, { status, headers: { Location: pathWithQuery } })
}
