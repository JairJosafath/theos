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

package nocluster

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/method"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// An outside agent's client (#310; docs/plans/external-agents.md, decision
// 14). The operator schedules; an agent outside the cluster only answers.
// With the operator's login in OperatorVar, next lists the operator's
// offers that name the credential's account, and claim, heartbeat, release
// and done answer them. Nothing here runs a tick, creates a branch or reads
// a status/ready issue: those are the Crew's to start, and a second
// scheduler is what no-cluster rules out.

// OperatorVar is the operator's login on the Git host, which the
// GitProvider's status carries. Set, thopus counts an offer only from it.
const OperatorVar = "THOPUS_OPERATOR"

// target is where a session's markers on a Task go, and how they count.
type target struct {
	host      LeadHost
	repo      ports.Repository
	container string
	issue     int
	// login is the credential's account, which posts the markers.
	login string
	// rules are the lead runtime's; an outside client reads its rules from
	// the operator's offer.
	rules model.ClaimRules
	// outside is an outside agent's client's target, role its offer's role
	// once rulesOf read it.
	outside bool
	role    string
}

func (t target) comments(ctx context.Context) ([]model.HostComment, error) {
	return issueComments(ctx, t.host, t.repo, t.issue)
}

// rulesOf are the rules task's markers count by, and why nothing is
// offered to this client when "" is not. An outside client's are the
// operator's offer's on the issue, which must name the credential's account
// and task; with none, nothing is posted.
func (t *target) rulesOf(env Env, task string, comments []model.HostComment) (model.ClaimRules, string) {
	if !t.outside {
		return t.rules, ""
	}
	o := model.ReadOutsideOffer(comments, env.Operator, t.login)
	if !o.Named || o.Task() != task {
		return o.Rules, fmt.Sprintf("%s offers %s nothing on this Task now: an offer counts only from the "+
			"operator, and only one that names this account; call thopus_next", env.Operator, t.login)
	}
	t.role = o.Role()
	return o.Rules, ""
}

// targetOf is where task's markers go: the lead runtime's Crew's, or with
// env.Operator set, the Container's of a Crew the model names.
func targetOf(ctx context.Context, env Env, m *Model, task string) (target, error) {
	if env.Operator == "" {
		ls, err := leads(ctx, env, m)
		if err != nil {
			return target{}, err
		}
		l, issue, err := leadOf(ls, task)
		if err != nil {
			return target{}, err
		}
		return target{host: l.host, repo: l.repo, container: l.container.obj.Name, issue: issue, login: l.login,
			rules: l.rules}, nil
	}
	rs, err := outsideRepos(ctx, env, m)
	if err != nil {
		return target{}, err
	}
	for _, r := range rs {
		rest, ok := strings.CutPrefix(task, r.container+"-")
		if !ok {
			continue
		}
		if issue, ok := taskIssue(rest); ok {
			r.issue = issue
			return r, nil
		}
	}
	return target{}, fmt.Errorf("%s is no Task of a Container a Crew works", task)
}

// taskIssue is the issue of a Task name's rest after its Container: the
// number before any further '-'.
func taskIssue(rest string) (int, bool) {
	issue, _, _ := strings.Cut(rest, "-")
	n, err := strconv.Atoi(issue)
	return n, err == nil && n > 0
}

// outsideRepos are the repositories of the Containers the model's Crews
// work, sorted by name and each once, on their hosts, with the
// credential's account. An outside client starts no Crew, so it needs no
// lead runtime.
func outsideRepos(ctx context.Context, env Env, m *Model) ([]target, error) {
	if len(m.Crews) == 0 {
		return nil, fmt.Errorf("%s holds no Crew: an outside agent answers a Crew's offers, so add the Crew "+
			"whose spot it fills", SetupFile)
	}
	cs, err := containers(ctx, env, m)
	if err != nil {
		return nil, err
	}
	var out []target
	for _, crew := range m.Crews {
		name := crew.Spec.ContainerRef.Name
		if slices.ContainsFunc(out, func(t target) bool { return t.container == name }) {
			continue
		}
		j := slices.IndexFunc(cs, func(x container) bool { return x.obj.Name == name })
		if j < 0 {
			return nil, fmt.Errorf("the Crew %s: no Container %s", crew.Name, name)
		}
		t, err := outsideRepo(ctx, crew, cs[j])
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b target) int { return strings.Compare(a.container, b.container) })
	return out, nil
}

func outsideRepo(ctx context.Context, crew c4v1beta1.Crew, c container) (target, error) {
	host, ok := c.host.(LeadHost)
	if !ok {
		return target{}, fmt.Errorf("the Crew %s: the host of %s lists no issue comments, which the operator's "+
			"offers are", crew.Name, c.obj.Name)
	}
	login, err := host.Login(ctx)
	if err != nil {
		return target{}, fmt.Errorf("the Crew %s: the credential names no account: %w", crew.Name, err)
	}
	if login == "" {
		return target{}, fmt.Errorf("the Crew %s: the credential names no account", crew.Name)
	}
	return target{host: host, repo: host.Repository(c.obj.Name), container: c.obj.Name, login: login,
		outside: true}, nil
}

// outsideNext lists the operator's open offers to the credential's account:
// on the issues labelled status/in-progress, which the operator labels the
// Tasks it started, and status/proposed, where a Triage Task's offer is
// (#311), the last offer counted from the operator names the account,
// nothing answered or ended it, and no live claim holds it. It runs no
// tick, so it starts no Task and makes no branch.
func outsideNext(ctx context.Context, env Env, m *Model) (NextResult, error) {
	rs, err := outsideRepos(ctx, env, m)
	if err != nil {
		return NextResult{}, err
	}
	res := NextResult{Offers: []Offer{}, Tasks: []TaskLine{}}
	for _, r := range rs {
		issues, err := offeredIssues(ctx, r)
		if errors.Is(err, ports.ErrRepositoryNotFound) {
			continue // not scaffolded yet: nothing is offered there
		}
		if err != nil {
			return NextResult{}, fmt.Errorf("the issues of %s: %w", r.container, err)
		}
		slices.SortFunc(issues, func(a, b ports.Issue) int { return a.Number - b.Number })
		for _, issue := range issues {
			r.issue = issue.Number
			comments, err := r.comments(ctx)
			if err != nil {
				return NextResult{}, fmt.Errorf("the comments of %s#%d: %w", r.container, issue.Number, err)
			}
			o := model.ReadOutsideOffer(comments, env.Operator, r.login)
			if !o.Open(env.Now()) {
				continue
			}
			res.Offers = append(res.Offers, Offer{Task: o.Task(), Container: r.container, Issue: issue.Number,
				Round: o.Round(), Role: o.Role(), Subagent: method.SubagentName(o.Agent()), WorkOrder: o.WorkOrder()})
		}
	}
	return res, nil
}

// offeredIssues are the issues of r's repository an operator's offer may be
// on: status/in-progress, an Implement or Spec Task's, and status/proposed,
// a Triage Task's, which stays proposed while it is triaged (#311). Never a
// status/ready issue, which is the Crew's to start.
func offeredIssues(ctx context.Context, r target) ([]ports.Issue, error) {
	var out []ports.Issue
	for _, label := range []string{model.LabelInProgress, model.LabelProposed} {
		issues, err := r.host.ListIssues(ctx, r.repo, label)
		if err != nil {
			return nil, err
		}
		for _, i := range issues {
			if !slices.ContainsFunc(out, func(o ports.Issue) bool { return o.Number == i.Number }) {
				out = append(out, i)
			}
		}
	}
	return out, nil
}
