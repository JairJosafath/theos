// The page: the shell's seven areas (Needs you, Loop, Briefs, Story, Work, Factory
// and About) and the object pages, in a drawer over the area or full width, with
// the sources each one watches. Only what is on screen watches the cluster: the
// area, the object open over it, and the work of every project, which the
// sidebar's Needs you count and Search or jump read.

import { memo, useCallback, useEffect, useMemo, useState } from 'react'
import './app.css'
import { Briefs } from './components/Briefs'
import { Diagram } from './components/Diagram'
import { StoryLine } from './components/StoryLine'
import { ViewCaption } from './components/ViewCaption'
import { FactoryPage } from './components/Factory'
import { PlusIcon, WarningIcon } from './components/icons'
import { LoopArea } from './components/Loop'
import { NeedsArea } from './components/Needs'
import { FactoryArea, Shell } from './components/Shell'
import { pageHref } from './components/objects/links'
import { ObjectPage } from './components/objects/ObjectPage'
import { NewBrief } from './components/briefs/NewBrief'
import { Modal } from './components/ui/Modal'
import { ProblemsBanner, ReadProblems, WarningsBanner } from './components/Status'
import { PanelState } from './components/PanelState'
import { DetailsPanel, Legend, PanelToggle, SessionsPanel, StoryWorkspace } from './components/Panels'
import { LiveBriefWriter, type BriefWriter } from './k8s/briefs'
import { LiveContainerWriter } from './k8s/containers'
import { LiveCrewWriter } from './k8s/crews'
import { LiveStandardWriter } from './k8s/standards'
import { HealthSource, type FactoryHealth } from './k8s/health'
import { fetchSession, signOut, type UiSession } from './k8s/session'
import { withPublicLinks } from './lib/gitLinks'
import { WatchMux } from './k8s/mux'
import {
  emptyFactory,
  emptyStory,
  LiveFactorySource,
  LiveProjectsSource,
  LiveStorySource,
  mergeConnections,
  problemsOf,
  readOf,
  type Api,
  type FactoryData,
  type Snapshot,
  type Source,
  type StoryData,
} from './k8s/sources'
import { GROUP, RESOURCES, VERSION, type Project } from './k8s/types'
import { useDemo } from './lib/demo'
import { RefreshSession, SessionContext, UrlContext, useSource, useUrlState } from './lib/hooks'
import { STORED_KEYS, useStoredFlag } from './lib/prefs'
import { areaLabel, inNamespace } from './model/areas'
import { paletteItems } from './model/search'
import { plural, titleOf } from './model/describe'
import { factoryVersions } from './model/versions'
import { hasPage } from './model/lifecycle'
import { activeCrewTasks } from './model/crews'
import { needs } from './model/needs'
import { chatOf } from './model/chat'
import {
  buildContainerDiagram,
  buildContextDiagram,
  containerNodes,
  systemsForPicker,
  type DiagramNode,
  workingNow,
} from './model/story'
import { compareText } from './model/order'

/**
 * Where the Kubernetes API is proxied, relative to the page (see server.mjs).
 * All watches of the page share connections through one WatchMux.
 */
const API: Api = { baseUrl: 'k8s', mux: new WatchMux({ url: 'k8s-watch' }) }
/** The Brief writes, through the same proxy: create a Brief, add a prompt to one, pause or resume one. */
const LIVE_WRITER = new LiveBriefWriter(API.baseUrl)
/** With UI actions on: a Container's scaffold retry, its answer to the Standard's files left out and a Task from a goal. */
const CONTAINER_WRITER = new LiveContainerWriter(API.baseUrl)
/** A Crew page's writes, taken only with the UI server's actions on. */
const CREW_WRITER = new LiveCrewWriter(API.baseUrl)
/** With UI actions on: a Standard's ref bump. */
const STANDARD_WRITER = new LiveStandardWriter(API.baseUrl)

/** A source with nothing in it: for a view that is not shown, or no project yet. */
class Idle<T> implements Source<T> {
  private readonly snapshot: Snapshot<T>
  constructor(data: T) {
    this.snapshot = { data, connection: { phase: 'connecting', loaded: false, problems: [] } }
  }
  subscribe() {
    return () => undefined
  }
  getSnapshot() {
    return this.snapshot
  }
  start() {}
  stop() {}
}
const NO_PROJECTS = new Idle<Project[]>([])
const NO_STORY = new Idle<StoryData>(emptyStory(''))
const NO_FACTORY = new Idle<FactoryData>(emptyFactory())
const NO_HEALTH = new Idle<FactoryHealth | undefined>(undefined)

const MemoDiagram = memo(Diagram)

/** The kinds the Story diagram draws, and those of who is working, by their plurals. */
const DIAGRAM_KINDS = [
  RESOURCES.projects,
  RESOURCES.people,
  RESOURCES.softwareSystems,
  RESOURCES.containers,
  RESOURCES.dataStores,
  RESOURCES.relationships,
]
const WORKING_KINDS = [
  RESOURCES.softwareSystems,
  RESOURCES.containers,
  RESOURCES.sessions,
  RESOURCES.crews,
  RESOURCES.tasks,
  RESOURCES.agents,
]

/** The kinds the Loop area's stages read. */
const LOOP_KINDS = [RESOURCES.briefs, RESOURCES.tasks, RESOURCES.containers, RESOURCES.crews]

export default function App() {
  const [url, setUrl] = useUrlState()
  const demo = url.demo
  const { module: demoModule, problem: demoProblem } = useDemo(demo)

  const projectsSource = useMemo<Source<Project[]>>(() => {
    if (!demo) return new LiveProjectsSource(API)
    return demoModule ? new demoModule.DemoProjectsSource() : NO_PROJECTS
  }, [demo, demoModule])
  const projects = useSource(projectsSource)
  // Oldest first, so the default is the project the cluster started with.
  const sortedProjects = useMemo(
    () =>
      [...projects.data].sort(
        (a, b) =>
          compareText(a.metadata.creationTimestamp ?? '', b.metadata.creationTimestamp ?? '') ||
          compareText(a.metadata.namespace ?? '', b.metadata.namespace ?? ''),
      ),
    [projects.data],
  )
  // An object page of a kind that has one watches the object's namespace.
  const objectKind = url.kind && url.name && hasPage(url.kind) ? url.kind : undefined
  const namespace = (objectKind ? url.ns : undefined) ?? url.project ?? sortedProjects[0]?.metadata.namespace
  const versions = useMemo(
    () => factoryVersions(sortedProjects, __C4_UI_VERSION__, `${GROUP}/${VERSION}`),
    [sortedProjects],
  )
  // Without an area, the shell opens on Needs you while it loads, then stays
  // there if anything waits on a person, else goes to Story (the effect below).
  const area = url.area ?? 'needs'
  const objectPage = Boolean(url.kind && url.name)
  // An object's full page takes the area's place; in the drawer, the area stays behind it.
  const objectFull = objectPage && Boolean(url.full)
  // Story, Briefs and Loop show one project; Needs you, Work and Factory every one.
  const factoryView = !objectFull && (area === 'work' || area === 'factory')
  const needsView = !objectFull && area === 'needs'
  const storyView = Boolean(objectKind) || (!objectFull && inNamespace(area))

  // Only the area on screen watches the cluster.
  const storySource = useMemo<Source<StoryData>>(() => {
    if (!namespace || !storyView) return NO_STORY
    if (!demo) return new LiveStorySource(namespace, API)
    return demoModule ? new demoModule.DemoStorySource() : NO_STORY
  }, [namespace, demo, demoModule, storyView])
  // Every area: the sidebar counts what waits on a person, and search finds any Task or Crew.
  const factorySource = useMemo<Source<FactoryData>>(() => {
    if (!demo) return new LiveFactorySource(API)
    return demoModule ? new demoModule.DemoFactorySource() : NO_FACTORY
  }, [demo, demoModule])
  const healthSource = useMemo<Source<FactoryHealth | undefined>>(() => {
    if (!factoryView) return NO_HEALTH
    if (!demo) return new HealthSource()
    return demoModule ? new demoModule.DemoHealthSource() : NO_HEALTH
  }, [demo, demoModule, factoryView])
  const { session, onSignOut, refresh: refreshSession } = useSession(demo)
  const factory = useSource(factorySource)
  const health = useSource(healthSource)
  const story = useSource(storySource)
  // Repository, issue and pull request links open at the Git host's public address, when it has one (#121).
  const gitLinks = session?.gitLinks
  const data = useMemo(() => withPublicLinks(story.data, gitLinks), [story.data, gitLinks])
  const factoryData = useMemo(() => withPublicLinks(factory.data, gitLinks), [factory.data, gitLinks])
  const needItems = useMemo(() => needs(factoryData), [factoryData])
  // Every list, Briefs and Crews included, so a late one can't hide its items;
  // a factory that can't be read goes to Story rather than waiting on it.
  const factoryRead = factory.connection.settled ?? factory.connection.loaded
  const factoryBroken = factory.connection.problems.length > 0 || Boolean(demoProblem)
  // An object's link without an area picks one too, for behind its drawer.
  const pickArea = !url.area && ((factory.connection.loaded && factoryRead) || factoryBroken)
  const firstArea = needItems.length > 0 ? 'needs' : 'story'
  useEffect(() => {
    // Once, so the area doesn't change under the person as items come and go.
    if (pickArea) setUrl({ area: firstArea }, true)
  }, [pickArea, firstArea, setUrl])
  // Demo mode writes into its own fixture; live mode through the proxy.
  const writer: BriefWriter =
    demoModule && storySource instanceof demoModule.DemoStorySource ? storySource : LIVE_WRITER

  const systems = useMemo(() => systemsForPicker(data), [data])
  const systemName = url.system && systems.some((s) => s.name === url.system) ? url.system : systems[0]?.name
  const view = url.view
  // A Task, as namespace/name, opens its page.
  const openTask = useCallback(
    (task: string) => {
      const [ns, name] = task.split('/')
      if (name) setUrl({ ns, kind: 'Task', name })
    },
    [setUrl],
  )

  const contextDiagram = useMemo(() => buildContextDiagram(data), [data])
  const containerDiagram = useMemo(
    () => (systemName ? buildContainerDiagram(data, systemName) : undefined),
    [data, systemName],
  )
  const diagram = view === 'containers' ? containerDiagram : contextDiagram

  // A selection belongs to one view of one project; switching views drops it.
  const scope = `${namespace}|${view}|${systemName}`
  const [selection, setSelection] = useState<{ scope: string; id: string }>()
  const selectedId = selection?.scope === scope ? selection.id : undefined
  const selectedNode = diagram?.nodes.find((n) => n.id === selectedId)
  // The Story's side panel (details, who's working, legend) folds, remembered in this browser.
  const [panelOpen, setPanelOpen] = useStoredFlag(STORED_KEYS.storyPanel, true)
  const onSelect = useCallback(
    (id: string) => {
      // A box of a kind with a page opens it; any other is selected for its details, in the panel.
      const node = diagram?.nodes.find((n) => n.id === id)
      if (node && namespace && hasPage(node.kind)) return setUrl({ ns: namespace, kind: node.kind, name: node.name })
      setSelection((cur) => (cur?.scope === scope && cur.id === id ? undefined : { scope, id }))
      if (!panelOpen) setPanelOpen(true)
    },
    [scope, diagram, namespace, setUrl, panelOpen, setPanelOpen],
  )
  const nodeHref = useMemo(
    () => (namespace ? (node: DiagramNode) => pageHref(namespace, node.kind, node.name) : undefined),
    [namespace],
  )
  const openSystem = useCallback((name: string) => setUrl({ view: 'containers', system: name }), [setUrl])

  const sessionContainers = useMemo(
    () => containerNodes(data, view === 'containers' ? systemName : undefined),
    [data, view, systemName],
  )

  const crewTasks = useMemo(
    () =>
      activeCrewTasks(
        data.crews,
        data.tasks,
        data.agents,
        sessionContainers.map((c) => c.name),
      ),
    [data, sessionContainers],
  )

  const project = data.project
  const pageTitle = `${objectPage ? `${url.kind} ${url.name}` : areaLabel(area)}${demo ? ' (demo)' : ''} · thopus`
  useEffect(() => {
    document.title = pageTitle
  }, [pageTitle])
  const shownConnection = needsView
    ? factory.connection
    : factoryView
      ? demo
        ? factory.connection
        : mergeConnections(factory.connection, health.connection)
      : demo || !storyView
        ? projects.connection
        : mergeConnections(projects.connection, story.connection)
  const connection = demoProblem
    ? { ...shownConnection, problems: [...shownConnection.problems, demoProblem] }
    : shownConnection
  const noProjects = !demo && projects.connection.loaded && sortedProjects.length === 0
  const systemTitle = systems.find((s) => s.name === systemName)?.title

  const switchable = useMemo(
    () =>
      sortedProjects
        .filter((p) => p.metadata.namespace)
        .map((p) => ({ namespace: p.metadata.namespace!, title: titleOf(p) })),
    [sortedProjects],
  )
  const needsCount = factory.connection.loaded && factoryRead ? needItems.length : undefined
  const searchItems = useMemo(
    () =>
      paletteItems({
        projects: sortedProjects,
        story: storyView ? data : undefined,
        factory: factoryData,
        area,
      }),
    [sortedProjects, storyView, data, factoryData, area],
  )

  // New brief, in a modal: where the Briefs form showed, a namespace with a
  // Project, from the top bar of the project's areas and from the Briefs area.
  const [briefOpen, setBriefOpen] = useState(false)
  const canCreateBrief = Boolean(namespace && data.project)
  const openNewBrief = useCallback(() => setBriefOpen(true), [])
  const primaryAction =
    canCreateBrief && inNamespace(area) ? (
      <button type="button" className="button topbar-action" onClick={openNewBrief}>
        <PlusIcon size={16} />
        <span>New brief</span>
      </button>
    ) : undefined

  const banners = (
    <>
      {/* Each panel says the reads behind it that failed; only demo mode's own failure is the page's. */}
      <ProblemsBanner problems={demoProblem ? [demoProblem] : []} />
      {/* A deprecation the API server put in a Warning header on a list of the model behind the page (#1618); the health read is not one. */}
      <WarningsBanner
        warnings={[
          ...(projects.connection.warnings ?? []),
          ...(story.connection.warnings ?? []),
          ...(factory.connection.warnings ?? []),
        ]}
      />
    </>
  )
  // Every list read or failed: a failed one doesn't hold up the rest of the story.
  const storyRead = story.connection.settled ?? story.connection.loaded
  // The failed reads behind a Story panel.
  const storyProblems = (...resources: string[]) => problemsOf(story.connection, ...resources)
  // Without the list of projects there is no project to show.
  const projectsFailed =
    !namespace && projects.connection.problems.length ? (
      <div className="shell-page">
        <section className="panel">
          <h1 className="panel-title">Projects</h1>
          <ReadProblems problems={projects.connection.problems} />
        </section>
      </div>
    ) : null
  const storyBody = noProjects ? (
    <EmptyProjects />
  ) : (
    <>
      <ProjectHeader data={data} namespace={namespace} loaded={storyRead} />
      {storyRead ? <StoryLine data={data} /> : null}
      <nav className="tabs" aria-label="Views">
        <div className="tablist" role="tablist">
          <button
            type="button"
            role="tab"
            aria-selected={view === 'context'}
            className="tab"
            onClick={() => setUrl({ view: 'context' })}
          >
            <span className="tab-step">1</span> System context
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={view === 'containers'}
            className="tab"
            onClick={() => setUrl({ view: 'containers', system: systemName })}
            disabled={!systems.length}
          >
            <span className="tab-step">2</span> Containers
          </button>
        </div>
        <div className="tabs-tools">
          {view === 'containers' && systems.length > 1 ? (
            <label className="picker">
              <span className="picker-label">System</span>
              <select value={systemName} onChange={(e) => setUrl({ view: 'containers', system: e.target.value })}>
                {systems.map((s) => (
                  <option key={s.name} value={s.name}>
                    {s.title} ({plural(s.containers, 'container')})
                  </option>
                ))}
              </select>
            </label>
          ) : null}
          <PanelToggle open={panelOpen} onToggle={setPanelOpen} />
        </div>
      </nav>

      <StoryWorkspace
        open={panelOpen}
        stage={
          <section className="stage" aria-label="Diagram">
            <ViewCaption view={view} systemTitle={systemTitle} />
            <PanelState
              loaded={readOf(story.connection, ...DIAGRAM_KINDS)}
              problems={storyProblems(...DIAGRAM_KINDS)}
              empty={!diagram || diagram.nodes.length + (diagram.boundary ? 1 : 0) === 0}
              loading="Loading the story…"
              emptyText={
                view === 'context'
                  ? 'This project has no people or software systems yet. They appear here as soon as they are added.'
                  : 'Pick a software system to see its containers.'
              }
            >
              {diagram ? (
                <MemoDiagram
                  diagram={diagram}
                  selectedId={selectedId}
                  onSelect={onSelect}
                  onOpenSystem={view === 'context' ? openSystem : undefined}
                  nodeHref={nodeHref}
                  emptyBoundaryText="No containers or data stores in this system yet."
                />
              ) : null}
            </PanelState>
            {diagram?.looseEnds.length ? (
              <div className="loose-ends">
                <h3 className="section-title">
                  <WarningIcon size={14} /> Not drawn
                </h3>
                <ul>
                  {diagram.looseEnds.map((text) => (
                    <li key={text}>{text}</li>
                  ))}
                </ul>
              </div>
            ) : null}
          </section>
        }
        side={
          <>
            {selectedNode ? (
              <DetailsPanel
                node={selectedNode}
                data={data}
                onClose={() => setSelection(undefined)}
                onOpenSystem={openSystem}
              />
            ) : null}
            <SessionsPanel
              containers={sessionContainers}
              tasks={crewTasks}
              scope={view === 'containers' && systemTitle ? systemTitle : project ? titleOf(project) : 'this project'}
              loaded={readOf(story.connection, ...WORKING_KINDS)}
              problems={storyProblems(...WORKING_KINDS)}
            />
            <Legend view={view} />
          </>
        }
      />
    </>
  )
  const page = (
    <Shell
      url={url}
      area={area}
      setUrl={setUrl}
      connection={connection}
      namespace={namespace}
      versions={versions}
      onSignOut={onSignOut}
      projects={switchable}
      needsCount={needsCount}
      banners={banners}
      primaryAction={primaryAction}
      paletteItems={searchItems}
      chat={chatOf(factoryData.chats, namespace)}
      chatProblems={problemsOf(factory.connection, RESOURCES.chats)}
      areas={{
        needs: (
          <NeedsArea
            items={needItems}
            projects={factoryData.projects}
            // An optional list read late may still add items.
            loaded={factory.connection.loaded && factoryRead}
            problems={[...factory.connection.problems, ...(factory.connection.unread ?? [])]}
            setUrl={setUrl}
            writer={CONTAINER_WRITER}
          />
        ),
        loop: noProjects ? (
          <EmptyProjects />
        ) : (
          (projectsFailed ??
          (namespace ? (
            <LoopArea
              data={data}
              title={project ? titleOf(project) : namespace}
              loaded={readOf(story.connection, ...LOOP_KINDS)}
              problems={problemsOf(story.connection, ...LOOP_KINDS)}
              setUrl={setUrl}
            />
          ) : (
            <div className="placeholder" role="status">
              Loading the projects…
            </div>
          )))
        ),
        briefs: noProjects ? (
          <EmptyProjects />
        ) : (
          (projectsFailed ??
          (namespace ? (
            <Briefs
              briefs={data.briefs}
              canCreate={Boolean(data.project)}
              onNewBrief={openNewBrief}
              agents={data.agents}
              pageHref={(name) => pageHref(namespace, 'Brief', name)!}
              loaded={readOf(story.connection, RESOURCES.briefs, RESOURCES.projects)}
              problems={problemsOf(story.connection, RESOURCES.briefs, RESOURCES.projects)}
            />
          ) : (
            <div className="placeholder" role="status">
              Loading the projects…
            </div>
          )))
        ),
        story: projectsFailed ?? storyBody,
        work: (
          <FactoryPage
            data={factoryData}
            connection={factory.connection}
            health={health.data}
            healthLoaded={health.connection.loaded}
            onSelectTask={openTask}
            pageHref={pageHref}
          />
        ),
        factory: (
          <FactoryArea
            data={factoryData}
            connection={factory.connection}
            health={health.data}
            healthLoaded={health.connection.loaded}
            healthProblems={health.connection.problems}
            onSelectTask={openTask}
          />
        ),
      }}
      objectPage={
        objectKind && url.name ? (
          <ObjectPage
            kind={objectKind}
            name={url.name}
            data={data}
            connection={story.connection}
            writer={writer}
            containerWriter={CONTAINER_WRITER}
            crewWriter={CREW_WRITER}
            standardWriter={STANDARD_WRITER}
          />
        ) : undefined
      }
    />
  )
  const urlContext = useMemo(() => [url, setUrl] as const, [url, setUrl])
  return (
    <SessionContext.Provider value={session}>
      <RefreshSession.Provider value={refreshSession}>
        <UrlContext.Provider value={urlContext as [typeof url, typeof setUrl]}>
          {page}
          {namespace ? (
            <Modal
              open={briefOpen && canCreateBrief}
              onClose={() => setBriefOpen(false)}
              title="Describe an app"
              description="A planner agent turns it into software systems, containers, crews and issues, round by round."
            >
              <NewBrief
                key={namespace}
                namespace={namespace}
                taken={data.briefs.map((b) => b.metadata.name)}
                writer={writer}
                bare
              />
            </Modal>
          ) : null}
        </UrlContext.Provider>
      </RefreshSession.Provider>
    </SessionContext.Provider>
  )
}

/**
 * The UI server's session answer (none in demo mode), asked when the page
 * opens and again on refresh, such as after a write refused with 401; and a
 * sign-out. Without an answer the page shows no account.
 */
function useSession(demo: boolean): {
  session: UiSession | undefined
  onSignOut: () => Promise<void>
  refresh: () => void
} {
  const [session, setSession] = useState<UiSession>()
  const [asked, setAsked] = useState(0)
  useEffect(() => {
    if (demo) return
    let live = true
    fetchSession().then(
      (answer) => live && setSession(answer),
      () => live && setSession(undefined),
    )
    return () => {
      live = false
    }
  }, [demo, asked])
  const refresh = useCallback(() => setAsked((n) => n + 1), [])
  const onSignOut = useCallback(async () => {
    if (!session?.logout) return
    await signOut(session.logout)
    setSession({ ...session, user: null })
  }, [session])
  return { session: demo ? undefined : session, onSignOut, refresh }
}

function ProjectHeader({ data, namespace, loaded }: { data: StoryData; namespace?: string; loaded: boolean }) {
  const project = data.project
  const ready = data.containers.filter((c) => c.status?.phase === 'Ready').length
  const active = workingNow(data)
  const summary = project?.status?.summary?.trim()
  return (
    <section className="hero hero-compact">
      <div className="hero-main">
        <div className="eyebrow">Project{namespace ? ` · ${namespace}` : ''}</div>
        <h1 className="hero-title">{project ? titleOf(project) : (namespace ?? 'Loading…')}</h1>
        {project?.spec?.description ? <p className="hero-desc">{project.spec.description}</p> : null}
        {loaded ? (
          <p className="hero-summary">
            <span className="hero-summary-label">Factory report</span>
            {summary || 'The factory has not summarised this project yet.'}
          </p>
        ) : null}
      </div>
      <dl className="stats">
        <div className="stat">
          <dt>Systems</dt>
          <dd>{data.systems.length}</dd>
        </div>
        <div className="stat">
          <dt>Containers</dt>
          <dd>
            {data.containers.length}
            <span className="stat-sub">{ready} ready</span>
          </dd>
        </div>
        <div className="stat">
          <dt>Data stores</dt>
          <dd>{data.dataStores.length}</dd>
        </div>
        <div className="stat">
          <dt>Working now</dt>
          <dd>{active}</dd>
        </div>
      </dl>
    </section>
  )
}

function EmptyProjects() {
  return (
    <div className="empty">
      <h1>No projects yet</h1>
      <p>
        A project is the whole story of a piece of software: who uses it, what it is made of, and who is working on it.
        When one is added to the cluster, it shows up here by itself.
      </p>
    </div>
  )
}
