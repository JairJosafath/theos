// #121: the chart's Gitea at an address outside the cluster; the page links
// repositories, issues and pull requests there.
import { describe, expect, it } from 'vitest'
import { isInClusterURL, publicURL, withPublicLinks, type GitLink } from './gitLinks'

const links: GitLink[] = [{ from: 'http://gitea.gitea.svc.cluster.local:3000', to: 'https://git.example.com' }]

describe('publicURL', () => {
  it('moves an in-cluster address to the public one, path and all', () => {
    expect(publicURL('http://gitea.gitea.svc.cluster.local:3000/apps/orders-api', links)).toBe(
      'https://git.example.com/apps/orders-api',
    )
    expect(publicURL('http://gitea.gitea.svc.cluster.local:3000', links)).toBe('https://git.example.com')
  })

  it('leaves any other address, and a host that only starts alike, as it is', () => {
    for (const url of [
      'https://github.com/acme/orders-api',
      'http://gitea.gitea.svc.cluster.local:30000/apps/x',
      'http://gitea.gitea.svc.cluster.local:3000.evil.example/x',
    ]) {
      expect(publicURL(url, links)).toBe(url)
    }
    expect(publicURL('http://gitea.gitea.svc.cluster.local:3000/a', undefined)).toBe(
      'http://gitea.gitea.svc.cluster.local:3000/a',
    )
  })
})

describe('isInClusterURL', () => {
  it('is true for a Service name only', () => {
    expect(isInClusterURL('http://gitea.gitea.svc.cluster.local:3000/apps/x')).toBe(true)
    expect(isInClusterURL('http://gitea.gitea.svc:3000/apps/x')).toBe(true)
    expect(isInClusterURL('https://git.example.com/apps/x')).toBe(false)
    expect(isInClusterURL('not a url')).toBe(false)
  })
})

describe('withPublicLinks', () => {
  const container = {
    metadata: { name: 'orders-api' },
    spec: { template: { url: 'http://gitea.gitea.svc.cluster.local:3000/templates/go' } },
    status: {
      repositoryURL: 'http://gitea.gitea.svc.cluster.local:3000/apps/orders-api',
      conditions: [{ type: 'Ready', message: 'see http://gitea.gitea.svc.cluster.local:3000/apps/orders-api/pulls/3' }],
      count: 2,
    },
  }

  it('rewrites the strings that start with the address in each status, and nothing in spec', () => {
    const data = { containers: [container], project: { status: { url: links[0].from } }, namespace: 'apps' }
    const out = withPublicLinks(data, links)
    expect(out.containers[0].status.repositoryURL).toBe('https://git.example.com/apps/orders-api')
    expect(out.containers[0].status.conditions[0].message).toBe(container.status.conditions[0].message)
    expect(out.containers[0].status.count).toBe(2)
    expect(out.containers[0].spec).toBe(container.spec)
    expect(out.project.status.url).toBe('https://git.example.com')
    expect(out.namespace).toBe('apps')
    // The input is not changed.
    expect(container.status.repositoryURL).toBe('http://gitea.gitea.svc.cluster.local:3000/apps/orders-api')
  })

  it('returns the same data without links', () => {
    const data = { containers: [container] }
    expect(withPublicLinks(data, undefined)).toBe(data)
    expect(withPublicLinks(data, [])).toBe(data)
  })
})
