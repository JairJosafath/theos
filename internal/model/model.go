/*
Copyright 2026 The thopus Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package model holds the business rules of the C4 story as plain functions over
// plain values: which catalog choices fit a Container, which Connectors a Container
// picks up through its Relationships, and how status rolls up.
//
// It must not import Kubernetes, controller-runtime, net/http or the api package;
// see docs/architecture.md. Controllers convert resources into these values.
package model

import (
	"fmt"
	"slices"
	"strings"
)

// Container types, mirroring the fixed list in the API.
const (
	TypeStaticSite = "static-site"
	TypeService    = "service"
	TypeJob        = "job"
	TypeWorker     = "worker"
	TypeMobileApp  = "mobile-app"
	TypeCLI        = "cli"
	TypeExtension  = "extension"
	TypeOperator   = "operator"
	TypeFunction   = "function"
)

// Catalog sides, in the order their layers are rendered.
const (
	SideFramework  = "Framework"
	SideStandard   = "Standard"
	SideCompute    = "Compute"
	SideDeployment = "Deployment"
	SideConnector  = "Connector"
	// SideDomain renders last, after the Connectors, into
	// docs/agents/domain/<name>/; it has no supported types.
	SideDomain = "Domain"
)

// CatalogEntry is one side of a Container: a pinned template plus the Container
// types it supports.
type CatalogEntry struct {
	Side           string
	Name           string
	Description    string
	SupportedTypes []string
	TemplateURL    string
	TemplateRef    string
	// TemplatePath is the directory of the repository the template is in,
	// empty for its root (#35).
	TemplatePath string
	// SupportedFrameworks lists the Frameworks a Standard fits; empty for other sides.
	SupportedFrameworks []string
	// WiredBy lists the Frameworks whose templates call a Connector's files;
	// empty when the Connector sets no restriction, and for other sides.
	WiredBy []string
	// ChecksBeforeRelease says a Standard can run the full check only before a
	// release; false for other sides.
	ChecksBeforeRelease bool
	// DeploysItself says a Framework's template is its Container's deployment;
	// false for other sides.
	DeploysItself bool
	// ReadsOperations says a Framework's template renders infra/operations.ts
	// from a Container's spec.operations; false for other sides.
	ReadsOperations bool
}

// Supports reports whether the entry lists the Container type.
func (e CatalogEntry) Supports(containerType string) bool {
	return slices.Contains(e.SupportedTypes, containerType)
}

// Pinned returns the entry as name@ref, the form recorded in scaffoldedFrom.
func (e CatalogEntry) Pinned() string {
	return e.Name + "@" + e.TemplateRef
}

// ChoiceError lists every catalog entry that doesn't support the Container type.
type ChoiceError struct {
	Type        string
	Unsupported []CatalogEntry
}

func (e *ChoiceError) Error() string {
	names := make([]string, 0, len(e.Unsupported))
	for _, entry := range e.Unsupported {
		names = append(names, entry.Name)
	}
	verb := "does"
	if len(names) > 1 {
		verb = "do"
	}
	return fmt.Sprintf("%s %s not support %s", joinAnd(names), verb, e.Type)
}

// CheckChoices returns a *ChoiceError when any entry, including Connectors reached
// through Relationships, doesn't support the Container type.
func CheckChoices(containerType string, entries []CatalogEntry) error {
	var unsupported []CatalogEntry
	for _, entry := range entries {
		if entry.Side == SideDomain {
			continue // what a system is about does not depend on a Container's type
		}
		if !entry.Supports(containerType) {
			unsupported = append(unsupported, entry)
		}
	}
	if len(unsupported) == 0 {
		return nil
	}
	return &ChoiceError{Type: containerType, Unsupported: unsupported}
}

// FitError says a Standard does not fit the Container's Framework.
type FitError struct {
	Standard  string
	Framework string
}

func (e *FitError) Error() string {
	if e.Framework == "" {
		// Only a Container that adopts its repository names none (#60, #97).
		return fmt.Sprintf("%s supports only the Frameworks it lists, and the Container names no frameworkRef", e.Standard)
	}
	return fmt.Sprintf("%s does not support %s", e.Standard, e.Framework)
}

// CheckStandard returns a *FitError when a Standard does not list the Container's
// Framework. A Container without a Standard fits.
func CheckStandard(framework string, standard *CatalogEntry) error {
	if standard == nil || slices.Contains(standard.SupportedFrameworks, framework) {
		return nil
	}
	return &FitError{Standard: standard.Name, Framework: framework}
}

// WiringError says a Connector lists the Frameworks that wire it and the
// Container's Framework is not among them.
type WiringError struct {
	Connector string
	Framework string
	WiredBy   []string
}

func (e *WiringError) Error() string {
	return fmt.Sprintf("%s is not wired by %s, only by %s", e.Connector, e.Framework, joinAnd(e.WiredBy))
}

// CheckWiring returns a *WiringError for the first Connector among entries
// whose WiredBy is set and doesn't list the Container's Framework. A Connector
// with no WiredBy takes any Framework. A Container with no Framework, which
// only one that adopts its repository may be (#60), is wired by nothing: the
// factory renders no Connector into a repository it never scaffolded.
func CheckWiring(framework string, entries []CatalogEntry) error {
	if framework == "" {
		return nil
	}
	for _, entry := range entries {
		if entry.Side != SideConnector || len(entry.WiredBy) == 0 || slices.Contains(entry.WiredBy, framework) {
			continue
		}
		return &WiringError{Connector: entry.Name, Framework: framework, WiredBy: entry.WiredBy}
	}
	return nil
}

// SelfDeployError says a Container names a Compute, or a Deployment other
// than DeploymentGiteaRelease, while its Framework deploys itself.
type SelfDeployError struct {
	Framework string
	// Refs lists the Container's computeRef and deploymentRef that are set, as
	// "computeRef small".
	Refs []string
}

func (e *SelfDeployError) Error() string {
	return fmt.Sprintf("%s deploys itself: its template's app (on AWS, its CDK app) is the Container's deployment, "+
		"so it takes no Compute and no Deployment but %s, which ships its cloud assembly; remove %s",
		e.Framework, DeploymentGiteaRelease, joinAnd(e.Refs))
}

// CheckDeploysItself returns a *SelfDeployError when the Framework deploys
// itself and the Container names a Compute, or a Deployment other than
// DeploymentGiteaRelease, each "" when unset. And it refuses
// DeploymentGiteaRelease for a Container of type typ that is a function,
// service, static-site, worker or job when its Framework doesn't deploy
// itself: only a self-deploying Framework's make dist writes a release that
// ships one (#1607, #1773).
func CheckDeploysItself(framework CatalogEntry, typ, compute, deployment string) error {
	if !framework.DeploysItself {
		if deployment == DeploymentGiteaRelease && slices.Contains(releasedByCloudAssembly, typ) {
			return fmt.Errorf("%s ships a %s only for a Framework that deploys itself, its cloud assembly; "+
				"%s doesn't, so pick the Deployment that deploys it", DeploymentGiteaRelease, typ, framework.Name)
		}
		return nil
	}
	var refs []string
	if compute != "" {
		refs = append(refs, "computeRef "+compute)
	}
	if deployment != "" && deployment != DeploymentGiteaRelease {
		refs = append(refs, "deploymentRef "+deployment)
	}
	if len(refs) == 0 {
		return nil
	}
	return &SelfDeployError{Framework: framework.Name, Refs: refs}
}

// releasedByCloudAssembly are the Container types DeploymentGiteaRelease
// supports only for a Framework that deploys itself: the AWS types (#1607;
// worker and job since #1773).
var releasedByCloudAssembly = []string{TypeFunction, TypeService, TypeStaticSite, TypeWorker, TypeJob}

// Element kinds a Relationship can connect, mirroring the API.
const (
	KindPerson         = "Person"
	KindSoftwareSystem = "SoftwareSystem"
	KindContainer      = "Container"
	KindDataStore      = "DataStore"
)

// SoftwareSystem locations, mirroring the API: an Internal system is one the
// factory builds, an External one the story only names.
const (
	LocationInternal = "Internal"
	LocationExternal = "External"
)

// Ref names a story element.
type Ref struct {
	Kind string
	Name string
}

func (r Ref) String() string { return r.Kind + "/" + r.Name }

// Relationship is a directed link between two elements.
type Relationship struct {
	Name   string
	Source Ref
	Target Ref
}

// ChangesScaffold reports whether the link adds anything to a scaffold. In v1 only
// a Container to DataStore link does: it applies the DataStore's Connector.
func (r Relationship) ChangesScaffold() bool {
	return r.Source.Kind == KindContainer && r.Target.Kind == KindDataStore
}

// AppliedRelationship is a Relationship whose Connector went into a scaffold: the
// DataStore it pointed at and the Connector that DataStore used. A record from
// before targets were kept has only a Name.
type AppliedRelationship struct {
	Name      string
	DataStore string
	Connector string
}

// String returns the form kept in a commit trailer, such as
// "orders-api-to-orders-db DataStore/orders-db Connector/postgres".
func (a AppliedRelationship) String() string {
	if a.DataStore == "" {
		return a.Name
	}
	return fmt.Sprintf("%s %s/%s Connector/%s", a.Name, KindDataStore, a.DataStore, a.Connector)
}

// ParseAppliedRelationship reads the String form, and the older name-only form.
func ParseAppliedRelationship(s string) AppliedRelationship {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return AppliedRelationship{}
	}
	a := AppliedRelationship{Name: fields[0]}
	for _, f := range fields[1:] {
		kind, name, _ := strings.Cut(f, "/")
		switch kind {
		case KindDataStore:
			a.DataStore = name
		case "Connector":
			a.Connector = name
		}
	}
	return a
}

// StillApplied reports whether a Relationship that now points at dataStore, whose
// Connector is connector, is the one recorded as applied: one recreated under the
// same name with another target is not. A name-only record can't tell, so it
// matches. An empty connector means the DataStore is gone; it isn't compared.
func (a AppliedRelationship) StillApplied(dataStore, connector string) bool {
	if a.DataStore == "" {
		return true
	}
	return a.DataStore == dataStore && (connector == "" || a.Connector == connector)
}

// Applied is whether a Relationship's Connector went into its source Container's
// scaffold.
type Applied int

const (
	// AppliedWaiting means the Container isn't scaffolded yet.
	AppliedWaiting Applied = iota
	// AppliedAtScaffold means the scaffold included the Connector.
	AppliedAtScaffold
	// AddedAfterScaffold means the Container was scaffolded without it: the link
	// came later, or was recreated under the same name with another target.
	// Scaffolding happens once.
	AddedAfterScaffold
)

// ScaffoldedRelationship is what a Relationship's Applied condition depends on.
type ScaffoldedRelationship struct {
	// Name is the Relationship's name.
	Name string
	// ContainerReady is whether the source Container exists and is scaffolded.
	ContainerReady bool
	// AppliedNames are the Relationships the Container recorded as applied.
	AppliedNames []string
	// AppliedRecords are the Container's records with targets; a Container
	// scaffolded before targets were recorded has none.
	AppliedRecords []AppliedRelationship
	// DataStore is the Relationship's current target.
	DataStore string
	// Connector is that DataStore's Connector, empty when the DataStore is gone.
	Connector string
}

// RelationshipApplied decides a Relationship's Applied condition.
func RelationshipApplied(r ScaffoldedRelationship) Applied {
	if !r.ContainerReady {
		return AppliedWaiting
	}
	if !slices.Contains(r.AppliedNames, r.Name) {
		return AddedAfterScaffold
	}
	record := AppliedRelationship{Name: r.Name}
	for _, a := range r.AppliedRecords {
		if a.Name == r.Name {
			record = a
		}
	}
	if !record.StillApplied(r.DataStore, r.Connector) {
		return AddedAfterScaffold
	}
	return AppliedAtScaffold
}

// ExistingHistory is what a scaffold does with a repository that already has
// commits.
type ExistingHistory int

const (
	// HistoryEmpty means the repository is new: scaffold it.
	HistoryEmpty ExistingHistory = iota
	// HistoryRecover means the only commit is this Container's own initial
	// commit, pushed by an earlier attempt that didn't get to record it.
	HistoryRecover
	// HistoryForeign means commits the factory didn't make: it only scaffolds
	// into a new, empty repository.
	HistoryForeign
	// HistoryAdopt means the Container adopts the repository's existing
	// commits: nothing is scaffolded, main is checked and protected.
	HistoryAdopt
	// HistoryNothingToAdopt means the Container asked to adopt a repository
	// that has no commits.
	HistoryNothingToAdopt
)

// ScaffoldHistory decides what to do with a repository's history before
// scaffolding container (project/container). commits is how many commits the
// repository has, counted up to two; initialFor is the Container the newest
// commit's trailers name, empty when the factory didn't make it; adopt is the
// Container's spec.adopt: it takes over whatever history there is and is never
// scaffolded.
func ScaffoldHistory(commits int, initialFor, container string, adopt bool) ExistingHistory {
	switch {
	case adopt && commits > 0:
		return HistoryAdopt
	case adopt:
		return HistoryNothingToAdopt
	case commits == 0:
		return HistoryEmpty
	case commits == 1 && initialFor != "" && initialFor == container:
		return HistoryRecover
	default:
		return HistoryForeign
	}
}

// ScaffoldedHistory is ScaffoldHistory for a reader that has only the
// repository to say whether a Container was scaffolded: thopus without a
// cluster keeps no status, so the history is its record. commits is how
// many commits the history read holds; scaffoldFor is the Container named
// by the scaffold commit found in it, empty when it holds none. The
// scaffold is only ever pushed as a repository's first commit, so a
// history holding container's own scaffold commit reads HistoryRecover
// however many commits followed it: a Task's merged pull request or a
// Standard update leaves the Container scaffolded. Every other history
// reads as ScaffoldHistory reads it. The operator keeps ScaffoldHistory:
// it reads the history only until its status records the scaffold, when
// anything past the first commit is foreign.
func ScaffoldedHistory(commits int, scaffoldFor, container string, adopt bool) ExistingHistory {
	if !adopt && commits > 0 && scaffoldFor != "" && scaffoldFor == container {
		return HistoryRecover
	}
	return ScaffoldHistory(commits, "", container, adopt)
}

// DataStoreUse is what a Container picks up from its Relationships to DataStores.
type DataStoreUse struct {
	// Connectors are the unique Connector names, sorted. A Connector reached through
	// two DataStores is applied once.
	Connectors []string
	// Relationships are the Relationships that were applied, sorted by name.
	Relationships []AppliedRelationship
	// MissingDataStores are DataStores named by a Relationship that don't exist.
	MissingDataStores []string
}

// DataStoresUsedBy works out which Connectors a Container picks up. connectorOf maps
// a DataStore name to its Connector name, for the DataStores that exist.
func DataStoresUsedBy(container string, rels []Relationship, connectorOf map[string]string) DataStoreUse {
	var use DataStoreUse
	for _, rel := range rels {
		if !rel.ChangesScaffold() || rel.Source.Name != container {
			continue
		}
		connector, ok := connectorOf[rel.Target.Name]
		if !ok {
			use.MissingDataStores = append(use.MissingDataStores, rel.Target.Name)
			continue
		}
		use.Relationships = append(use.Relationships,
			AppliedRelationship{Name: rel.Name, DataStore: rel.Target.Name, Connector: connector})
		if !slices.Contains(use.Connectors, connector) {
			use.Connectors = append(use.Connectors, connector)
		}
	}
	slices.Sort(use.Connectors)
	slices.SortFunc(use.Relationships, func(a, b AppliedRelationship) int { return strings.Compare(a.Name, b.Name) })
	slices.Sort(use.MissingDataStores)
	use.MissingDataStores = slices.Compact(use.MissingDataStores)
	return use
}

// Summary is the one-line roll-up shown on a SoftwareSystem and a Project, such as
// "3 of 4 containers Ready, 2 active sessions".
func Summary(ready, total, sessions int) string {
	return fmt.Sprintf("%d of %d %s Ready, %d active %s",
		ready, total, plural(total, "container", "containers"),
		sessions, plural(sessions, "session", "sessions"))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func joinAnd(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	default:
		return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
	}
}

// checkSuccess is the state of a check, or of all of a commit's checks, that passed.
const checkSuccess = "success"

// checkPending is the state of a check, or of all of a commit's checks, that
// has not ended.
const checkPending = "pending"

// checkSkipped is the state of a check that did not run, such as a workflow's
// push run off main.
const checkSkipped = "skipped"

// checkCancelled is the conclusion of a CI run that was cancelled; Gitea
// reports such a run's check as failed.
const checkCancelled = "cancelled"

// checkFailure and checkError are the states of a commit's checks that failed.
const (
	checkFailure = "failure"
	checkError   = "error"
)

// checksFailed reports whether a commit's checks, as a whole, failed.
func checksFailed(state string) bool { return state == checkFailure || state == checkError }

// UnpassedChecks returns the patterns of required, a CI system's
// CheckContexts, that contexts, the state of each check on a commit by its
// context, does not pass, the way branch protection
// reads them: no check that ran matches the pattern, or one that matches has not
// succeeded. A skipped check neither passes nor fails a pattern.
func UnpassedChecks(required []string, contexts map[string]string) []string {
	var out []string
	for _, pattern := range required {
		matched, passed := false, true
		for context, state := range contexts {
			if state != checkSkipped && matchGlob(pattern, context) {
				matched, passed = true, passed && state == checkSuccess
			}
		}
		if !matched || !passed {
			out = append(out, pattern)
		}
	}
	return out
}

// BaseState returns the CI state of a commit, main's head, for required, a CI
// system's CheckContexts, from state, the commit's combined state, and contexts,
// the state of each check by its context. Of the checks that match a required
// pattern, skipped ones aside: any failed is "failure", else any pending is
// "pending", else "success" (a warning does not hold a Task back); none is "",
// no status yet. With no required patterns it is state.
func BaseState(required []string, state string, contexts map[string]string) string {
	if len(required) == 0 {
		return state
	}
	matched, pending := false, false
	for context, s := range contexts {
		if s == checkSkipped || !slices.ContainsFunc(required, func(p string) bool { return matchGlob(p, context) }) {
			continue
		}
		matched = true
		switch {
		case checksFailed(s):
			return checkFailure
		case s == checkPending:
			pending = true
		}
	}
	switch {
	case !matched:
		return ""
	case pending:
		return checkPending
	}
	return checkSuccess
}

// matchGlob reports whether s matches pattern, in which * stands for any run of
// characters, slashes included, as in the Git host's status check patterns.
func matchGlob(pattern, s string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == s
	}
	if !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = s[len(parts[0]):]
	for _, part := range parts[1 : len(parts)-1] {
		i := strings.Index(s, part)
		if i < 0 {
			return false
		}
		s = s[i+len(part):]
	}
	return strings.HasSuffix(s, parts[len(parts)-1])
}

// Protected reports whether a Container's default branch is protected by
// required checks, which is where agents may work. A Standard brings CI, so a
// Container whose main holds one's files has checks to require: hasStandard
// is false for a Container that adopted its repository and still waits for
// its Standard's files to reach main (#97, NextAdoptionStep), whatever it
// names. A Container that adopts its repository with no Standard brings its
// own: it is protected once main's head reports the checks it names
// (adoptedChecks: its Protected condition, from AdoptedChecks). Any other
// Container has no checks to require.
func Protected(hasStandard, adoptedChecks bool) bool { return hasStandard || adoptedChecks }

// ProjectNotesPath is the project's own word to its agents about its workspace
// and ways, read after AGENTS.md when the repository has it. No Standard
// protects it, so any issue may change it; the factory writes no such file.
const ProjectNotesPath = "docs/project-notes.md"

// ReleaseTags is the tag pattern that releases a Container; only the operator's
// Git user may push such tags, since release jobs hold the signing keys.
const ReleaseTags = "v*"

// TouchedPaths returns the changed paths that fall under a protected path: equal
// to a file, or inside a directory ending in "/".
func TouchedPaths(changed, protected []string) []string {
	var out []string
	for _, p := range changed {
		for _, prot := range protected {
			if covers(prot, p) {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// covers reports whether path is the protected file or inside the protected
// directory (a path ending in "/").
func covers(prot, path string) bool {
	return path == prot || (strings.HasSuffix(prot, "/") && strings.HasPrefix(path, prot))
}

// ClusterNamespace returns the namespace of an in-cluster service address, such
// as "gitea" for http://gitea.gitea.svc.cluster.local:3000.
func ClusterNamespace(host string) (string, bool) {
	labels := strings.Split(host, ".")
	if len(labels) >= 3 && labels[2] == "svc" {
		return labels[1], true
	}
	return "", false
}
