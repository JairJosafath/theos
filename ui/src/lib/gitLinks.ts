// Where a Git host's in-cluster addresses open from a browser (#121). The
// operator reports a repository at its GitProvider's url, which for the
// chart's Gitea is a name only the cluster resolves; with gitea.externalURL
// set, the UI server lists the in-cluster address and the public one in
// GET ui/session's gitLinks, and the page links there instead.

/** An in-cluster address and the one a browser opens instead, each scheme://host[:port]. */
export interface GitLink {
  from: string
  to: string
}

/** url at its public address when it starts with a link's in-cluster one; otherwise url as it is. */
export function publicURL(url: string, links: readonly GitLink[] | undefined): string {
  for (const { from, to } of links ?? []) {
    if (url === from || url.startsWith(`${from}/`)) return to + url.slice(from.length)
  }
  return url
}

/** True for an address only the cluster resolves: a Service's name (NAME.svc or NAME.svc.cluster.local). */
export function isInClusterURL(url: string): boolean {
  try {
    return /\.svc(\.cluster\.local)?$/.test(new URL(url).hostname)
  } catch {
    return false
  }
}

/**
 * The lists of data with each object's status links at their public
 * addresses: every string in a status that starts with a link's in-cluster
 * address (repositoryURL, issue and pull request links). Only status, which
 * the page never writes back. Without links, data as it is.
 */
export function withPublicLinks<T extends object>(data: T, links: readonly GitLink[] | undefined): T {
  if (!links?.length) return data
  const out: Record<string, unknown> = { ...(data as Record<string, unknown>) }
  for (const [key, value] of Object.entries(out)) {
    if (Array.isArray(value)) out[key] = value.map((item: unknown) => withPublicStatus(item, links))
    else if (isObject(value) && 'status' in value) out[key] = withPublicStatus(value, links)
  }
  return out as T
}

function withPublicStatus(item: unknown, links: readonly GitLink[]): unknown {
  if (!isObject(item) || !('status' in item) || !isObject(item.status)) return item
  return { ...item, status: rewrite(item.status, links) }
}

function rewrite(value: unknown, links: readonly GitLink[]): unknown {
  if (typeof value === 'string') return publicURL(value, links)
  if (Array.isArray(value)) return value.map((v: unknown) => rewrite(v, links))
  if (isObject(value)) return Object.fromEntries(Object.entries(value).map(([k, v]) => [k, rewrite(v, links)]))
  return value
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}
