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

package main

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/nocluster"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// The accounts of an outside agent's world: the operator's, the agent's,
// and a stranger's.
const (
	outsideOperator = "thopus-operator"
	outsideAccount  = "outside-dev"
	outsideStranger = "mallory"
)

// outsideWorld is the lead world with the credential the outside agent's
// account's, and THOPUS_OPERATOR set to the operator's login.
func outsideWorld(t *testing.T) *leadWorld {
	t.Helper()
	w := newLeadWorld(t)
	w.g.SetLogin(w.token, outsideAccount)
	getenv := w.d.getenv
	w.d.getenv = func(key string) string {
		if key == nocluster.OperatorVar {
			return outsideOperator
		}
		return getenv(key)
	}
	return w
}

// offerAs files an issue on orders-api that the operator started: labelled
// status/in-progress, with its Task's branch made, and an offer posted by
// by naming account; it returns the Task.
func (w *leadWorld) offerAs(t *testing.T, by, account, title string) string {
	t.Helper()
	ctx := context.Background()
	issue := w.g.AddIssue(w.owner, "orders-api", title, "Do "+title+".", []string{model.LabelInProgress})
	task := model.IssueTaskName("orders-api", issue, 0)
	base, err := w.host.BranchCommit(ctx, w.repo, ports.DefaultBranch)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.host.CreateBranch(ctx, w.repo, model.TaskBranch(task), base); err != nil {
		t.Fatal(err)
	}
	line, err := model.OutsideOfferMarker(task, 1, model.RoleImplementer, "claude", account, 30*time.Minute,
		2*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	w.g.CommentAs(w.owner, "orders-api", issue, by, line+"\n\n@"+account+" Round 1 of Task "+task+".")
	return task
}

// comments are the comments of task's issue.
func (w *leadWorld) comments(t *testing.T, task string) []string {
	t.Helper()
	n, ok := strings.CutPrefix(task, "orders-api-")
	issue, _, _ := strings.Cut(n, "-")
	number, err := strconv.Atoi(issue)
	if !ok || err != nil {
		t.Fatalf("%s is no Task of orders-api", task)
	}
	return w.g.Issue(w.owner, "orders-api", number).Comments
}

// #310: with THOPUS_OPERATOR set, thopus answers the operator's offer to the
// credential's account and nothing else. next lists that one offer, never
// a status/ready issue, and makes no branch; a claim of the ready issue and
// of a stranger's offer posts nothing; a claim of the operator's offer
// posts one marker and holds for the offer's lease; done names the pushed
// head, and refuses a commit that is not it.
func TestOutsideClient310(t *testing.T) {
	w := outsideWorld(t)
	ctx := context.Background()
	ready := model.IssueTaskName("orders-api", w.issue, 0)
	ours := w.offerAs(t, outsideOperator, outsideAccount, "Ship orders")
	strangers := w.offerAs(t, outsideStranger, outsideAccount, "Look-alike")
	others := w.offerAs(t, outsideOperator, "someone-else", "Another spot")

	var next nocluster.NextResult
	w.json(t, &next, "next")
	if len(next.Offers) != 1 || next.Offers[0].Task != ours || next.Offers[0].Role != model.RoleImplementer ||
		next.Offers[0].Subagent != "thopus-claude" || !strings.Contains(next.Offers[0].WorkOrder, "Round 1") {
		t.Fatalf("thopus next = %+v, want the operator's one offer to %s", next, outsideAccount)
	}
	if len(next.Tasks) != 0 {
		t.Errorf("thopus next ran a tick: %+v", next.Tasks)
	}
	if has, err := w.host.HasBranch(ctx, w.repo, model.TaskBranch(ready)); err != nil || has {
		t.Errorf("the ready issue's branch made (%v, %v): an outside client starts no Task", has, err)
	}
	if got := w.g.Issue(w.owner, "orders-api", w.issue); len(got.Comments) != 0 ||
		!strings.Contains(strings.Join(got.Labels, ","), model.LabelReady) {
		t.Errorf("the ready issue is %v with comments %q; want it untouched", got.Labels, got.Comments)
	}

	w.checkRefused(t, ready, strangers, others)
	w.claimOffer(t, ours)
	w.checkDone(t, ours)
}

// checkRefused fails t unless a claim of each task is refused, posting
// nothing, and the first, the ready issue's, still has no branch.
func (w *leadWorld) checkRefused(t *testing.T, tasks ...string) {
	t.Helper()
	ctx := context.Background()
	for _, task := range tasks {
		before := len(w.comments(t, task))
		var c nocluster.ClaimResult
		w.json(t, &c, "claim", "-task", task, "-session", "laptop-1")
		if c.Held || c.Step != string(model.ClaimNotOffered) || len(w.comments(t, task)) != before {
			t.Errorf("claim of %s = %+v, %d comments after %d; want refused, nothing posted", task, c,
				len(w.comments(t, task)), before)
		}
	}
	if has, _ := w.host.HasBranch(ctx, w.repo, model.TaskBranch(tasks[0])); has {
		t.Error("a claim of the ready issue made its branch")
	}
}

// claimOffer claims the operator's offer of ours, posting one marker and
// holding for the offer's lease, and renews it.
func (w *leadWorld) claimOffer(t *testing.T, ours string) {
	t.Helper()
	ctx := context.Background()

	before := len(w.comments(t, ours))
	var c nocluster.ClaimResult
	w.json(t, &c, "claim", "-task", ours, "-session", "laptop-1")
	if !c.Held || len(w.comments(t, ours)) != before+1 {
		t.Fatalf("claim = %+v, %d comments after %d; want held with one marker posted", c,
			len(w.comments(t, ours)), before)
	}
	posted := w.comments(t, ours)[before]
	if want, _ := model.SessionMarker(model.MarkerClaim, "laptop-1"); posted != want {
		t.Errorf("the claim posted %q, want %q", posted, want)
	}
	stamped, err := w.host.ListIssueComments(ctx, w.repo, w.issue+1)
	if err != nil {
		t.Fatal(err)
	}
	if held := c.Until.Sub(stamped[len(stamped)-1].Created); held != 30*time.Minute {
		t.Errorf("held until %s, %s past the claim's stamp; want the offer's 30 minutes", c.Until, held)
	}
	var next nocluster.NextResult
	w.json(t, &next, "next")
	if len(next.Offers) != 0 {
		t.Errorf("thopus next = %+v after the claim; want no open offer", next)
	}
	w.json(t, &c, "heartbeat", "-task", ours, "-session", "laptop-1")
	if !c.Held {
		t.Errorf("heartbeat = %+v, want held", c)
	}

}

// checkDone pushes a commit on ours's branch: done naming an older commit
// is refused, and done with none names the pushed head; then merge refuses.
func (w *leadWorld) checkDone(t *testing.T, ours string) {
	t.Helper()
	ctx := context.Background()
	base, err := w.host.BranchCommit(ctx, w.repo, model.TaskBranch(ours))
	if err != nil {
		t.Fatal(err)
	}
	head, err := w.host.PushBranch(ctx, w.repo, base, model.TaskBranch(ours),
		scaffold.Tree{"orders.go": scaffold.File{Data: []byte("package orders\n")}}, nil, "Ship orders",
		ports.Signature{Name: "agent", Email: "agent@example.com", When: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	before := len(w.comments(t, ours))
	if code, _, stderr := w.thopus(t, "done", "-task", ours, "-session", "laptop-1", "-commit", base,
		"-summary", "Shipped."); code == 0 || !strings.Contains(stderr, "not the head") ||
		len(w.comments(t, ours)) != before {
		t.Errorf("done naming an old commit exited %d: %s; want refused, nothing posted", code, stderr)
	}
	var c nocluster.ClaimResult
	w.json(t, &c, "done", "-task", ours, "-session", "laptop-1", "-summary", "Shipped.")
	if c.Step != "Done" || len(w.comments(t, ours)) != before+1 {
		t.Fatalf("done = %+v; want one marker posted", c)
	}
	done, ok := model.ParseMarker(model.HostComment{Body: w.comments(t, ours)[before]})
	if !ok || done.Kind != model.MarkerDone || done.Attrs["commit"] != head {
		t.Errorf("done posted %+v, want one naming the pushed head %s", done, head)
	}
	w.d.terminal = func() bool { return true }
	if code, _, stderr := w.thopus(t, "merge", "-task", ours); code == 0 || !strings.Contains(stderr,
		nocluster.OperatorVar) {
		t.Errorf("merge exited %d: %s; want refused, as the operator merges", code, stderr)
	}
}

// #311: an outside triager answers the operator's offer of a Triage Task,
// on an issue that stays status/proposed: next lists it, a claim holds it
// on main with no branch made, and done posts the decision in its text
// and names no commit.
func TestOutsideTriage311(t *testing.T) {
	w := outsideWorld(t)
	ctx := context.Background()
	issue := w.g.AddIssue(w.owner, "orders-api", "Export orders", "As CSV.", []string{model.LabelProposed})
	task := model.TriageTaskName("orders-api", issue, 0)
	line, err := model.OutsideOfferMarker(task, 1, model.RoleTriager, "claude", outsideAccount, 30*time.Minute,
		2*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	w.g.CommentAs(w.owner, "orders-api", issue, outsideOperator, line+"\n\n@"+outsideAccount+" Triage it.")

	var next nocluster.NextResult
	w.json(t, &next, "next")
	if len(next.Offers) != 1 || next.Offers[0].Task != task || next.Offers[0].Role != model.RoleTriager {
		t.Fatalf("#311 thopus next = %+v, want the operator's triage offer on the proposed issue", next)
	}
	var c nocluster.ClaimResult
	w.json(t, &c, "claim", "-task", task, "-session", "laptop-1")
	if !c.Held || c.Branch != ports.DefaultBranch {
		t.Fatalf("#311 claim = %+v, want held on main", c)
	}
	if has, err := w.host.HasBranch(ctx, w.repo, model.TaskBranch(task)); err != nil || has {
		t.Errorf("#311 a triage's claim made a branch (%v, %v)", has, err)
	}
	decision := `{"decision": "spec", "reason": "Too big."}`
	before := len(w.comments(t, task))
	w.json(t, &c, "done", "-task", task, "-session", "laptop-1", "-summary", "Too big.\n"+decision)
	if c.Step != "Done" || len(w.comments(t, task)) != before+1 {
		t.Fatalf("#311 done = %+v; want one marker posted", c)
	}
	posted := w.comments(t, task)[before]
	done, ok := model.ParseMarker(model.HostComment{Body: posted})
	if !ok || done.Kind != model.MarkerDone || done.Attrs["commit"] != "" || !strings.Contains(posted, decision) {
		t.Errorf("#311 done posted %q, want a done with the decision and no commit", posted)
	}
	if d, err := model.ParseTriage(posted); err != nil || d.Decision != model.TriageSpec {
		t.Errorf("#311 the runner's parser reads %+v, %v from the done", d, err)
	}
}

// #310: the MCP tools answer the operator's offer as the commands do.
func TestOutsideTools310(t *testing.T) {
	w := outsideWorld(t)
	ours := w.offerAs(t, outsideOperator, outsideAccount, "Ship orders")
	s := mcpClient(t, w.d, w.dir)
	var next nocluster.NextResult
	call(t, s, "thopus_next", nil, &next)
	if len(next.Offers) != 1 || next.Offers[0].Task != ours {
		t.Fatalf("thopus_next = %+v, want the operator's one offer", next)
	}
	var c nocluster.ClaimResult
	call(t, s, "thopus_claim", map[string]any{"task": ours, "session": "cloud-1"}, &c)
	if !c.Held {
		t.Fatalf("thopus_claim = %+v, want held", c)
	}
	call(t, s, "thopus_release", map[string]any{"task": ours, "session": "cloud-1"}, &c)
	call(t, s, "thopus_next", nil, &next)
	if len(next.Offers) != 1 {
		t.Errorf("thopus_next = %+v after the release, want the offer open again", next)
	}
}
