// safeNext is where a ?next= may send someone: a page of this site's, by path and
// query, rebuilt from what the URL parser gives. Never another site and never the API:
// no control character or backslash anywhere (browsers drop tabs and newlines, so
// /<tab>/host would become //host), same origin, one leading slash.
export function safeNext(next: string | null): string | null {
  // eslint-disable-next-line no-control-regex
  if (!next || /[\u0000-\u001f\u007f\\]/.test(next) || !next.startsWith('/')) return null
  // Nothing a browser normalises into two leading slashes: no empty, . or .. segment
  // (/.//host and /x/..//host are //host).
  const path = next.split(/[?#]/)[0]
  if (path !== '/' && path.slice(1).split('/').some((seg) => seg === '' || seg === '.' || seg === '..')) return null
  let u: URL
  try {
    u = new URL(next, window.location.origin)
  } catch {
    return null
  }
  if (u.origin !== window.location.origin) return null
  // And again on what the parser made of it.
  if (u.pathname.startsWith('//') || u.pathname === '/api' || u.pathname.startsWith('/api/')) return null
  return u.pathname + u.search
}
