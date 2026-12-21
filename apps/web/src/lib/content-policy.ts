/**
 * The Content-Security-Policy of a page: what the browser may load and run on
 * it. If text from somewhere else ever reached a page as markup, this is what
 * would stop it from running as script, reading the access token out of
 * memory and calling the API as whoever is signed in.
 *
 * Scripts run only if they carry this response's nonce, or were loaded by one
 * that does ('strict-dynamic'). The nonce is new on every request, so nothing
 * written into the page by anyone else can know it. Next puts it on its own
 * scripts; the theme script in the root layout is given it by hand.
 *
 * Styles may be inline: React writes style attributes, and next/image writes
 * its blur placeholder as one (which is also why images may be data: URLs).
 * A stylesheet cannot read the token.
 *
 * apiOrigin is the one other place a page may connect to.
 */
export function contentPolicy(nonce: string, apiOrigin: string, development: boolean): string {
  // React's development build evaluates code to rebuild stack traces.
  const evaluate = development ? " 'unsafe-eval'" : "";
  return [
    "default-src 'self'",
    `script-src 'self' 'nonce-${nonce}' 'strict-dynamic'${evaluate}`,
    "style-src 'self' 'unsafe-inline'",
    "img-src 'self' data: blob:",
    "font-src 'self'",
    `connect-src 'self' ${apiOrigin}`,
    "worker-src 'self'",
    "manifest-src 'self'",
    "object-src 'none'",
    "base-uri 'self'",
    "form-action 'self'",
    "frame-ancestors 'none'",
  ].join("; ");
}
