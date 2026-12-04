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

package controller

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/method"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The operator's outside path (#308; docs/plans/external-agents.md, step 4).
// An implementer's or a spec writer's turn whose Agent is external is no
// Sandbox: the operator makes the Task's branch, posts an offer on the
// Task's issue (model.OutsideTurnMarker, then method.OutsideWorkOrder), and
// reads the run back from the issue's marker comments and the branch's head
// (model.RunFromMarkers), counting the Agent's account's markers and its
// own. A silent or released run is ended with an ended marker; the engine
// reads it back interrupted and offers the turn again, twice in a round.
// Every other turn of the Task, its in-cluster reviewer's and verifier's,
// is a Sandbox as before (taskWorkers routes them). The run is prepared as
// a sandbox's (runInputs: the Standard on main, the host's rules, the
// Container's bot and its Git Secret, the issue read), less the model
// credential and the test environments, which an outside run has none of.
// A Triage Task's triager's turn goes the same way (#311): it is readied as
// a sandbox triage is (prepareKind), its offer names main and the project's
// test environments it may name, no branch is made, and its done carries
// the decision, which model.RunFromMarkers reads with the runner's parser
// (model.ParseTriage); the engine applies or refuses it as any triage's.

// defaultExternalRecheck is how often a Task whose run is outside reads its
// issue's markers when no delivery of the host wakes it (--external-recheck).
const defaultExternalRecheck = 30 * time.Second

func (r *TaskReconciler) externalRecheck() time.Duration {
	if r.ExternalRecheck > 0 {
		return r.ExternalRecheck
	}
	return defaultExternalRecheck
}

// outsideHost is what an outside run is read from and offered on: the
// branches, the issues and their stamped comments.
type outsideHost interface {
	ports.GitHost
	ports.Issues
	ports.IssueComments
}

// outsideWorkers runs the implementer's or the triager's turn of one Task's
// reconcile on the Git host, for the external Agent agent.
type outsideWorkers struct {
	t     *taskTurn
	agent *c4v1beta1.Agent
	// host, repo and operator are resolved on first use: the host's view as
	// the operator, the Container's repository, and the operator's login,
	// whose offers and endeds alone count.
	host     outsideHost
	repo     ports.Repository
	operator string
	// offered is whether the last Offer posted an offer.
	offered bool
}

var (
	_ ports.Workers  = (*outsideWorkers)(nil)
	_ ports.Preparer = (*outsideWorkers)(nil)
)

// goOutside runs the implementer's turns of the Task outside, for agent: a
// Triage Task's triager's (outsideRole).
func (t *taskTurn) goOutside(agent *c4v1beta1.Agent) {
	t.outside = &outsideWorkers{t: t, agent: agent}
}

// reach resolves the host, the repository and the operator's login.
func (w *outsideWorkers) reach(ctx context.Context) error {
	if w.host != nil {
		return nil
	}
	r, container := w.t.r, w.t.container
	git, err := gitAccessFor(ctx, r.Client, r.APIReader, r.Git, container.Namespace, container.Spec.GitProviderRef.Name)
	if err != nil {
		return err
	}
	host, ok := git.provider.(outsideHost)
	if !ok {
		return fmt.Errorf("the Git host of GitProvider %s reads no issue comments, which an outside run is read from",
			container.Spec.GitProviderRef.Name)
	}
	w.host, w.repo = host, host.Repository(container.Name)
	w.operator = cmp.Or(git.gitProvider.Status.OperatorLogin, git.creds.Username)
	return nil
}

// account is the external Agent's account.
func (w *outsideWorkers) account() string { return w.agent.Spec.External.Account }

// lease and grace are the Agent's, else decision 10's defaults.
func (w *outsideWorkers) lease() time.Duration {
	return time.Duration(cmp.Or(w.agent.Spec.External.LeaseMinutes, 60)) * time.Minute
}

func (w *outsideWorkers) grace() time.Duration {
	return time.Duration(cmp.Or(w.agent.Spec.External.GraceMinutes, 5)) * time.Minute
}

// rules are what the run's markers count by.
func (w *outsideWorkers) rules() model.ClaimRules {
	return model.OutsideRules(w.operator, w.account(), w.lease(), w.grace())
}

// turn names role's turn in round, as its Sandbox would be named: each
// restart, review attempt and rerun is a turn of its own.
func (w *outsideWorkers) turn(round int, role string) string { return w.t.workers.name(round, role) }

// own refuses a turn of another Task.
func (w *outsideWorkers) own(task string) error {
	if task != w.t.task.Name {
		return fmt.Errorf("the Workers of Task %s run no turn of Task %s", w.t.task.Name, task)
	}
	return nil
}

// read is the run on the issue as its markers say, whichever turn its last
// counted offer names.
func (w *outsideWorkers) read(ctx context.Context) (model.RunState, error) {
	if err := w.reach(ctx); err != nil {
		return model.RunState{}, err
	}
	gitCtx, cancel := context.WithTimeout(ctx, w.t.r.gitTimeout())
	defer cancel()
	found, err := w.host.ListIssueComments(gitCtx, w.repo, int(w.t.task.Spec.Issue))
	if err != nil {
		return model.RunState{}, err
	}
	comments := make([]model.HostComment, 0, len(found))
	for _, c := range found {
		comments = append(comments, model.HostComment{ID: c.ID, Author: c.Author, Created: c.Created, Body: c.Body})
	}
	head, err := w.host.BranchCommit(gitCtx, w.repo, model.TaskBranch(w.t.task.Name))
	if err != nil {
		head = "" // no branch: no done names its head
	}
	run := model.RunFromMarkers(model.RunFacts{Comments: comments, Head: head, Rules: w.rules(), Now: w.t.r.now()})
	run.Config = model.RunConfig{Agent: w.agent.Name, Harness: model.HarnessExternal}
	return run, nil
}

// Run is role's turn in round: not started until its offer counts.
func (w *outsideWorkers) Run(ctx context.Context, task string, round int, role string) (model.RunState, error) {
	if err := w.own(task); err != nil {
		return model.RunState{}, err
	}
	run, err := w.read(ctx)
	if err != nil {
		return model.RunState{}, err
	}
	m := run.Markers
	if !run.Started || m == nil || m.Task() != task || m.Round() != round || m.Role() != role ||
		m.Turn() != w.turn(round, role) {
		return model.RunState{}, nil
	}
	return run, nil
}

// Prepare readies the turn as a sandbox's is readied, less what an outside
// run has none of (taskTurn.prepareOutside); a triager's as a sandbox
// triager's (prepareKind), which leases nothing.
func (w *outsideWorkers) Prepare(ctx context.Context, order ports.WorkOrder) (bool, error) {
	if err := w.own(order.Task); err != nil {
		return false, err
	}
	if order.Role == model.RoleTriager {
		return w.t.prepareKind(ctx, order.Role, true)
	}
	return w.t.prepareOutside(ctx, order)
}

// Offer makes the Task's branch at main's head when it is missing, so the
// lock is the operator's, and posts the offer of the turn, unless that turn
// is offered already. A triager's turn reads main and pushes nothing: no
// branch is made, and its offer names the project's test environments.
func (w *outsideWorkers) Offer(ctx context.Context, order ports.WorkOrder) error {
	w.offered = false
	if err := w.own(order.Task); err != nil {
		return err
	}
	if err := w.reach(ctx); err != nil {
		return err
	}
	gitCtx, cancel := context.WithTimeout(ctx, w.t.r.gitTimeout())
	defer cancel()
	if order.Role != model.RoleTriager {
		if err := w.ensureBranch(gitCtx, order.Branch); err != nil {
			return err
		}
	}
	if run, err := w.Run(ctx, order.Task, order.Round, order.Role); err != nil || run.Started {
		return err // offered already: a status whose write failed forgot it
	}
	line, err := model.OutsideTurnMarker(order.Task, order.Round, w.turn(order.Round, order.Role), order.Role,
		w.agent.Name, w.account(), w.lease(), w.grace())
	if err != nil {
		return err
	}
	order.Lease = w.lease()
	if order.Goal == "" && w.t.in != nil {
		order.Goal = w.t.in.goal
	}
	var envs []string
	if order.Role == model.RoleTriager {
		for _, e := range w.t.envs {
			envs = append(envs, e.name)
		}
	}
	body := line + "\n\n" + method.OutsideWorkOrder(order, w.t.container.Name, w.account(), w.operator, envs)
	if _, err := w.host.PostIssueComment(gitCtx, w.repo, int(w.t.task.Spec.Issue), body); err != nil {
		return err
	}
	w.offered = true
	logf.FromContext(ctx).Info("Offered a turn outside the cluster", "agent", w.agent.Name, "account", w.account(),
		"role", order.Role, "round", order.Round)
	return nil
}

// ensureBranch makes branch at main's head when the repository lacks it.
func (w *outsideWorkers) ensureBranch(ctx context.Context, branch string) error {
	has, err := w.host.HasBranch(ctx, w.repo, branch)
	if err != nil || has {
		return err
	}
	base, err := w.host.BranchCommit(ctx, w.repo, ports.DefaultBranch)
	if err != nil {
		return err
	}
	if err := w.host.CreateBranch(ctx, w.repo, branch, base); err != nil {
		if has, herr := w.host.HasBranch(ctx, w.repo, branch); herr != nil || !has {
			return err
		}
	}
	return nil
}

// End ends role's turn in round. A turn that ends for good is recorded in
// the Task's status, with harness external and no cost (decision 11); a run
// not answered or ended yet gets the operator's ended marker, why its word:
// one ended for its claim (model.EndSilent, model.EndReleased) reads back
// interrupted, to be offered again.
func (w *outsideWorkers) End(ctx context.Context, task string, round int, role, why string) error {
	run, err := w.Run(ctx, task, round, role)
	if err != nil || !run.Started {
		return err
	}
	if why != model.EndSilent && why != model.EndReleased {
		w.t.r.countOutsideRun(w.t.status, run, round, role)
	}
	if run.Done {
		return nil
	}
	line, err := model.EndedMarker(why)
	if err != nil {
		return err
	}
	gitCtx, cancel := context.WithTimeout(ctx, w.t.r.gitTimeout())
	defer cancel()
	body := line + "\n\n" + fmt.Sprintf("The operator ended this run (%s): its later markers count for nothing.", why)
	if _, err := w.host.PostIssueComment(gitCtx, w.repo, int(w.t.task.Spec.Issue), body); err != nil {
		return err
	}
	logf.FromContext(ctx).Info("Ended a run outside the cluster", "agent", w.agent.Name, "why", why, "round", round)
	return nil
}

// countOutsideRun records an outside run that ended: one more run without
// a cost, and nothing to the Task's cost, so a Crew's taskBudgetUSD never
// stops it (decision 11).
func (r *TaskReconciler) countOutsideRun(status *c4v1beta1.TaskStatus, run model.RunState, round int, role string) {
	_, withoutCost := run.Cost()
	status.RunsWithoutCost += withoutCost
	if rec, ok := run.Record(round, "", r.now()); ok {
		rec.Role = cmp.Or(rec.Role, role)
		status.Runs = model.KeepNewest(append(status.Runs, runRecord(rec)), model.MaxRunRecords)
	}
}

// prepareOutside readies an outside turn: what runInputs readies for a
// sandbox (the Standard on main, the host's rules, the Container's bot and
// its Git Secret, which opens the pull request, and the issue open), and an
// issue's first run continues an earlier try's open pull request, as a
// sandbox's does. No model credential and no test environment: an outside
// run has neither.
func (t *taskTurn) prepareOutside(ctx context.Context, order ports.WorkOrder) (bool, error) {
	r, task, status := t.r, t.task, t.status
	in, result, err := r.runInputs(ctx, task, status, t.container, t.agents, order.Role)
	if in == nil {
		t.result = result
		return false, err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	t.firstIssueRun = model.FirstRun(progressOf(status))
	if t.firstIssueRun {
		commit, err := r.continueEarlierTry(gitCtx, in.provider, in.repo, task, status)
		if err != nil {
			return false, err
		}
		if commit != "" {
			r.startAtReview(ctx, task, status, commit)
			return false, nil
		}
	}
	if status.Branch == "" {
		status.Branch = model.TaskBranch(task.Name)
	}
	t.in = in
	return true, nil
}

// startedOutside says in the status that the tick offered the implementer's
// turn outside: the first run announces the Task on its issue, and the Task
// waits for the agent's claim.
func (t *taskTurn) startedOutside(ctx context.Context) {
	r, task, status := t.r, t.task, t.status
	if t.outside.offered && t.in != nil && t.firstIssueRun {
		gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
		defer cancel()
		if status.Continues != "" {
			r.noteContinued(gitCtx, t.in.provider, t.in.repo, task, status)
		}
		r.announce(gitCtx, t.in.provider, t.in.repo, task, t.container, t.agents)
	}
	r.progress(task, status, metav1.ConditionTrue, model.ReasonWaitingForAgent, fmt.Sprintf(
		"Offered to Agent %s (account %s) on issue #%d; waiting for its claim", t.outside.agent.Name,
		t.outside.account(), task.Spec.Issue))
	t.result = ctrl.Result{RequeueAfter: r.externalRecheck()}
}

// waitedOutside says what an outside run under way waits for, and looks
// again at --external-recheck: a delivery of the host may never come. An
// offer nobody claimed for one lease's length needs a person.
func (t *taskTurn) waitedOutside(step model.TaskStep) {
	run := t.facts.Run
	if t.outside == nil || step.Reason != "" || t.facts.Phase != model.TaskImplementing || run.Markers == nil ||
		run.Done {
		return
	}
	w := t.outside
	reason, message := model.OutsideWaitMessage(w.agent.Name, w.account(), *run.Markers)
	t.r.progress(t.task, t.status, metav1.ConditionTrue, reason, message)
	t.result = ctrl.Result{RequeueAfter: t.r.externalRecheck()}
	if offered := run.Markers.Offer.Comment.Created; run.Markers.Unclaimed && !offered.IsZero() &&
		t.r.now().Sub(offered) >= w.lease() {
		t.needsYou = fmt.Sprintf("Nobody has claimed the offer to Agent %s (account %s) on issue #%d for %s: "+
			"start the agent with thopus, or name another Agent in the Crew", w.agent.Name, w.account(),
			t.task.Spec.Issue, w.lease())
	}
}

// clearOutsideNeedsYou drops the Needs-you item an unclaimed offer put up,
// before syncOutsideNeedsYou puts it back while the offer still waits: a
// Triage Task has no other Needs-you item to keep it (syncNeedsYou is an
// Implement or Spec Task's).
func clearOutsideNeedsYou(status *c4v1beta1.TaskStatus) {
	if c := apimeta.FindStatusCondition(status.Conditions, c4v1beta1.ConditionNeedsYou); c != nil &&
		c.Reason == model.ReasonWaitingForAgent {
		apimeta.RemoveStatusCondition(&status.Conditions, c4v1beta1.ConditionNeedsYou)
	}
}

// syncOutsideNeedsYou puts the Task in the Needs-you list while its offer
// waits past a lease with no claim.
func (t *taskTurn) syncOutsideNeedsYou() {
	if t.needsYou == "" {
		return
	}
	setCondition(&t.status.Conditions, t.task.Generation, c4v1beta1.ConditionNeedsYou, metav1.ConditionTrue,
		model.ReasonWaitingForAgent, t.needsYou)
}

// taskWorkers are a Task's Workers when its implementer's turns run outside:
// the implementer's, or a Triage Task's triager's, on the Git host
// (outsideWorkers), every other role's in
// a Sandbox (sandboxWorkers). An outside run is never suspended, resumed or
// paused in place: a pause offers nothing new and stops no run under way
// (the loss NoCheckpoint).
type taskWorkers struct {
	sandbox *sandboxWorkers
	outside *outsideWorkers
}

var (
	_ ports.Workers   = (*taskWorkers)(nil)
	_ ports.Preparer  = (*taskWorkers)(nil)
	_ ports.Suspender = (*taskWorkers)(nil)
	_ ports.Resumer   = (*taskWorkers)(nil)
	_ ports.Pauser    = (*taskWorkers)(nil)
	_ ports.Keeper    = (*taskWorkers)(nil)
)

// outsideRole reports whether role's turns run outside: the implementer's
// (a spec writer's is the implementer's role of a Spec Task) and a Triage
// Task's triager's (#311). Only a Task whose Agent stands outside has
// taskWorkers at all.
func outsideRole(role string) bool { return role == model.RoleImplementer || role == model.RoleTriager }

func (w *taskWorkers) Prepare(ctx context.Context, order ports.WorkOrder) (bool, error) {
	if outsideRole(order.Role) {
		return w.outside.Prepare(ctx, order)
	}
	return w.sandbox.Prepare(ctx, order)
}

func (w *taskWorkers) Offer(ctx context.Context, order ports.WorkOrder) error {
	if outsideRole(order.Role) {
		return w.outside.Offer(ctx, order)
	}
	return w.sandbox.Offer(ctx, order)
}

func (w *taskWorkers) Run(ctx context.Context, task string, round int, role string) (model.RunState, error) {
	if outsideRole(role) {
		return w.outside.Run(ctx, task, round, role)
	}
	return w.sandbox.Run(ctx, task, round, role)
}

func (w *taskWorkers) End(ctx context.Context, task string, round int, role, why string) error {
	if outsideRole(role) {
		return w.outside.End(ctx, task, round, role, why)
	}
	return w.sandbox.End(ctx, task, round, role, why)
}

func (w *taskWorkers) Suspend(ctx context.Context, task string, round int, role string,
	why ports.Suspension) (bool, error) {
	if outsideRole(role) {
		return false, nil
	}
	return w.sandbox.Suspend(ctx, task, round, role, why)
}

func (w *taskWorkers) Resume(ctx context.Context, order ports.WorkOrder) (bool, error) {
	if outsideRole(order.Role) {
		return false, nil
	}
	return w.sandbox.Resume(ctx, order)
}

func (w *taskWorkers) AskPause(ctx context.Context, task string, round int, role, why string) error {
	if outsideRole(role) {
		return nil
	}
	return w.sandbox.AskPause(ctx, task, round, role, why)
}

func (w *taskWorkers) HoldSuspended(ctx context.Context, task string, round int, role string) error {
	if outsideRole(role) {
		return nil
	}
	return w.sandbox.HoldSuspended(ctx, task, round, role)
}

func (w *taskWorkers) Kept(ctx context.Context, task string, round int) (string, error) {
	return w.sandbox.Kept(ctx, task, round)
}

// outsideAccounts are the accounts container's external Agents work as, for
// model.FactoryAccount: none's review is a person's (decision 8).
func outsideAccounts(container *c4v1beta1.Container) []string {
	out := make([]string, 0, len(container.Status.OutsideAccounts))
	for _, a := range container.Status.OutsideAccounts {
		if a.State != c4v1beta1.OutsideAccessRefused {
			out = append(out, strings.ToLower(a.Account))
		}
	}
	return out
}
