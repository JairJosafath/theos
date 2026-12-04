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
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// An outside account's access to a Container's repository (#308;
// docs/plans/external-agents.md, decisions 7 and 13). While a Crew of the
// Container names an external Agent where it may stand, the Container's
// reconciler gives the Agent's account write access to the repository, and
// takes it away once no Crew leads to it: the spot names another Agent, the
// Agent is deleted or names another account, or the Crew is deleted. Each
// account is listed in status.outsideAccounts before its access is given and
// dropped after it is taken away, so a stop between the two leaves an
// account to remove, never one the operator takes for somebody else's. The
// Container holds outsideAccessFinalizer while one it gave is listed, so
// deleting it takes the access away first; it never strands the deletion,
// by deleteBot's rule.

// outsideAccessFinalizer holds a Container while an outside account it gave
// write access is listed.
const outsideAccessFinalizer = "factory.thopus.io/outside-access"

// defaultOutsideAccessTimeout is how long a deleted Container tries to take
// an outside account's access away, as a Brief tries to delete its bot.
const defaultOutsideAccessTimeout = 10 * time.Minute

// outsideAccessRetry is how often a deleted Container tries again.
const outsideAccessRetry = 30 * time.Second

// Reasons of the Events about an outside account's access.
const (
	eventOutsideAccessGiven      = "OutsideAccessGiven"
	eventOutsideAccessRemoved    = "OutsideAccessRemoved"
	eventOutsideAccessNotRemoved = "OutsideAccessNotRemoved"
	eventOutsideAccessLeft       = "OutsideAccessLeft"
	eventOutsideAccessRefused    = "OutsideAccessRefused"
)

func (r *ContainerReconciler) outsideAccessTimeout() time.Duration {
	if r.OutsideAccessTimeout > 0 {
		return r.OutsideAccessTimeout
	}
	return defaultOutsideAccessTimeout
}

// wantedOutside are the external Agents the Container's Crews name where they
// may stand, each with its account, and every external Agent of the
// namespace, which no two may share.
func (r *ContainerReconciler) wantedOutside(ctx context.Context,
	container *c4v1beta1.Container) (wanted, all []model.OutsideAccount, err error) {
	var agents c4v1beta1.AgentList
	if err := r.List(ctx, &agents, client.InNamespace(container.Namespace)); err != nil {
		return nil, nil, err
	}
	for _, a := range agents.Items {
		if a.Spec.External != nil && a.DeletionTimestamp.IsZero() {
			all = append(all, model.OutsideAccount{Agent: a.Name, Account: a.Spec.External.Account})
		}
	}
	var crews c4v1beta1.CrewList
	if err := r.List(ctx, &crews, client.InNamespace(container.Namespace)); err != nil {
		return nil, nil, err
	}
	for i := range crews.Items {
		crew := &crews.Items[i]
		if crew.Spec.ContainerRef.Name != container.Name || !crew.DeletionTimestamp.IsZero() {
			continue
		}
		// A Crew that stops on an Agent where it may not stand gives nothing.
		refused, outside, err := externalRefused(ctx, r.Client, crew.Namespace, crewSpots(&crew.Spec), true)
		if err != nil {
			return nil, nil, err
		}
		if refused != "" {
			continue
		}
		for _, spot := range outside {
			i := slices.IndexFunc(all, func(a model.OutsideAccount) bool { return a.Agent == spot.Agent })
			if i >= 0 && !slices.ContainsFunc(wanted, func(a model.OutsideAccount) bool { return a.Agent == spot.Agent }) {
				wanted = append(wanted, all[i])
			}
		}
	}
	return wanted, all, nil
}

// ours reports whether the operator gave a's access, or is giving it: an
// account it refused was given nothing.
func ours(a c4v1beta1.ContainerOutsideAccount) bool { return a.State != c4v1beta1.OutsideAccessRefused }

// outsideAccess brings status.outsideAccounts and the accounts' access on
// the host up to what the Container's Crews name. Each change is written to
// the status at once: a record is written before access is given, and
// cleared after it is taken away. A host that fails is asked again at the
// checks' recheck; an account waiting for its invitation too.
func (r *ContainerReconciler) outsideAccess(ctx context.Context, container *c4v1beta1.Container,
	status *c4v1beta1.ContainerStatus) (ctrl.Result, error) {
	wanted, all, err := r.wantedOutside(ctx, container)
	if err != nil {
		return ctrl.Result{}, err
	}
	if len(wanted) == 0 && len(status.OutsideAccounts) == 0 {
		return ctrl.Result{}, r.letGo(ctx, container, status)
	}
	log := logf.FromContext(ctx)
	git, err := gitAccessFor(ctx, r.Client, r.APIReader, r.Git, container.Namespace,
		container.Spec.GitProviderRef.Name)
	if err != nil {
		log.Info("Could not reach the Git host for the outside accounts' access; trying again", "error", err.Error())
		return ctrl.Result{RequeueAfter: r.checksRecheck()}, nil
	}
	provider, repo := git.provider, git.provider.Repository(container.Name)
	gitCtx, cancel := context.WithTimeout(ctx, r.scaffoldTimeout())
	defer cancel()
	again := false

	// Taken away first: an account no Crew leads to any more.
	for _, a := range slices.Clone(status.OutsideAccounts) {
		if slices.Contains(wanted, model.OutsideAccount{Agent: a.Agent, Account: a.Account}) {
			continue
		}
		if ours(a) {
			if err := provider.RemoveAccountAccess(gitCtx, repo, a.Account); err != nil {
				log.Info("Could not take an outside account's access away; trying again", "account", a.Account,
					"error", err.Error())
				again = true
				continue
			}
			r.outsideEvent(container, corev1.EventTypeNormal, eventOutsideAccessRemoved, "RemoveAccess",
				fmt.Sprintf("Took account %s's write access to %s away: no Crew of the Container names Agent %s "+
					"with it any more", a.Account, repo.Name, a.Agent))
		}
		status.OutsideAccounts = slices.DeleteFunc(status.OutsideAccounts,
			func(o c4v1beta1.ContainerOutsideAccount) bool { return o.Agent == a.Agent })
		if err := r.writeStatus(ctx, container, status); err != nil {
			return ctrl.Result{}, err
		}
	}

	operator := cmp.Or(git.gitProvider.Status.OperatorLogin, git.creds.Username)
	for _, want := range wanted {
		i := slices.IndexFunc(status.OutsideAccounts, func(o c4v1beta1.ContainerOutsideAccount) bool {
			return o.Agent == want.Agent
		})
		if i >= 0 && ours(status.OutsideAccounts[i]) {
			if status.OutsideAccounts[i].State == c4v1beta1.OutsideAccessNotInvited {
				again = r.readInvited(gitCtx, provider, repo, &status.OutsideAccounts[i]) || again
			}
			continue
		}
		entry, give := r.judgeAccount(gitCtx, provider, repo, want, operator, container.Namespace, all)
		if !give && entry.Reason == "" {
			log.Info("Could not read an outside account's access; trying again", "account", want.Account,
				"error", entry.Message)
			again = true
			continue
		}
		if !give {
			if i < 0 || status.OutsideAccounts[i] != entry {
				r.outsideEvent(container, corev1.EventTypeWarning, eventOutsideAccessRefused, "GiveAccess",
					entry.Message)
			}
			setOutsideAccount(status, entry)
			continue
		}
		// Recorded before it is given, the finalizer on before the record.
		if err := r.holdForOutside(ctx, container); err != nil {
			return ctrl.Result{}, err
		}
		entry.State, entry.Message = c4v1beta1.OutsideAccessNotInvited, "Giving the account write access"
		setOutsideAccount(status, entry)
		if err := r.writeStatus(ctx, container, status); err != nil {
			return ctrl.Result{}, err
		}
		if err := provider.GiveWriteAccess(gitCtx, repo, want.Account); err != nil {
			log.Info("Could not give an outside account write access; trying again", "account", want.Account,
				"error", err.Error())
			again = true
			continue
		}
		j := slices.IndexFunc(status.OutsideAccounts, func(o c4v1beta1.ContainerOutsideAccount) bool {
			return o.Agent == want.Agent
		})
		again = r.readInvited(gitCtx, provider, repo, &status.OutsideAccounts[j]) || again
		r.outsideEvent(container, corev1.EventTypeNormal, eventOutsideAccessGiven, "GiveAccess",
			fmt.Sprintf("Gave account %s of external Agent %s write access to %s", want.Account, want.Agent, repo.Name))
	}
	if err := r.letGo(ctx, container, status); err != nil {
		return ctrl.Result{}, err
	}
	if again {
		return ctrl.Result{RequeueAfter: r.checksRecheck()}, nil
	}
	return ctrl.Result{}, nil
}

// judgeAccount says whether want's account may be given write access, and
// the record of it: refused for decision 7's reasons, with nothing given.
// A host that fails the read refuses nothing yet: give is false, with no
// reason, and the message says what failed.
func (r *ContainerReconciler) judgeAccount(ctx context.Context, provider ports.GitHost, repo ports.Repository,
	want model.OutsideAccount, operator, project string,
	all []model.OutsideAccount) (c4v1beta1.ContainerOutsideAccount, bool) {
	entry := c4v1beta1.ContainerOutsideAccount{Agent: want.Agent, Account: want.Account,
		State: c4v1beta1.OutsideAccessRefused}
	if reason, message := model.AccountClaimed(want, operator, project, all); reason != "" {
		entry.Reason, entry.Message = reason, message
		return entry, false
	}
	access, err := provider.AccountAccess(ctx, repo, want.Account)
	switch {
	case errors.Is(err, ports.ErrNoSuchAccount):
		entry.Reason, entry.Message = model.ReasonAccountNotFound, fmt.Sprintf("Agent %s names account %s, "+
			"which the Git host does not have: %v", want.Agent, want.Account, err)
		return entry, false
	case err != nil:
		entry.Message = fmt.Sprintf("Could not read account %s's access to the repository: %v", want.Account, err)
		return entry, false
	}
	if reason, message := model.AccessRefused(want, string(access), false); reason != "" {
		entry.Reason, entry.Message = reason, message
		return entry, false
	}
	return entry, true
}

// readInvited reads the access the operator gave a: write makes it Given;
// none, an invitation not accepted yet (GitHub), NotInvited. It reports
// whether to look again.
func (r *ContainerReconciler) readInvited(ctx context.Context, provider ports.GitHost, repo ports.Repository,
	a *c4v1beta1.ContainerOutsideAccount) bool {
	access, err := provider.AccountAccess(ctx, repo, a.Account)
	switch {
	case err != nil:
		return true
	case access == ports.AccessWrite || access == ports.AccessAdmin:
		a.State, a.Reason, a.Message = c4v1beta1.OutsideAccessGiven, "", ""
		return false
	}
	a.State, a.Reason = c4v1beta1.OutsideAccessNotInvited, model.ReasonAccountNotInvited
	a.Message = fmt.Sprintf("Invited account %s to %s; it has not accepted yet", a.Account, repo.Name)
	return true
}

// setOutsideAccount puts entry in the list, in its Agent's place.
func setOutsideAccount(status *c4v1beta1.ContainerStatus, entry c4v1beta1.ContainerOutsideAccount) {
	for i := range status.OutsideAccounts {
		if status.OutsideAccounts[i].Agent == entry.Agent {
			status.OutsideAccounts[i] = entry
			return
		}
	}
	status.OutsideAccounts = append(status.OutsideAccounts, entry)
	slices.SortFunc(status.OutsideAccounts, func(a, b c4v1beta1.ContainerOutsideAccount) int {
		return strings.Compare(a.Agent, b.Agent)
	})
}

// holdForOutside puts outsideAccessFinalizer on the Container before its
// first account is recorded.
func (r *ContainerReconciler) holdForOutside(ctx context.Context, container *c4v1beta1.Container) error {
	if controllerutil.ContainsFinalizer(container, outsideAccessFinalizer) {
		return nil
	}
	held := container.DeepCopy()
	controllerutil.AddFinalizer(held, outsideAccessFinalizer)
	if err := r.Patch(ctx, held, client.MergeFromWithOptions(container, client.MergeFromWithOptimisticLock{})); err != nil {
		return err
	}
	container.Finalizers, container.ResourceVersion = held.Finalizers, held.ResourceVersion
	return nil
}

// letGo takes outsideAccessFinalizer off once no account the operator gave
// is listed, after the status that says so is written.
func (r *ContainerReconciler) letGo(ctx context.Context, container *c4v1beta1.Container,
	status *c4v1beta1.ContainerStatus) error {
	if !controllerutil.ContainsFinalizer(container, outsideAccessFinalizer) ||
		slices.ContainsFunc(status.OutsideAccounts, ours) {
		return nil
	}
	if err := r.writeStatus(ctx, container, status); err != nil {
		return err
	}
	orig := container.DeepCopy()
	controllerutil.RemoveFinalizer(container, outsideAccessFinalizer)
	if err := r.Patch(ctx, container, client.MergeFromWithOptions(orig, client.MergeFromWithOptimisticLock{})); err != nil {
		return client.IgnoreNotFound(err)
	}
	return nil
}

// releaseOutsideAccess takes away the access a deleted Container gave, then
// lets it go. With its GitProvider gone there is no host to ask, and the
// access is left at once. A host that fails is asked again every 30 seconds
// until the namespace is terminating or OutsideAccessTimeout has passed
// since the deletion; then the access is left too. What is left is said in
// an OutsideAccessLeft Event that names the account.
func (r *ContainerReconciler) releaseOutsideAccess(ctx context.Context,
	container *c4v1beta1.Container) (ctrl.Result, error) {
	if !controllerutil.ContainsFinalizer(container, outsideAccessFinalizer) {
		return ctrl.Result{}, nil
	}
	status := container.Status.DeepCopy()
	var gp c4v1beta1.GitProvider
	err := r.Get(ctx, client.ObjectKey{Namespace: container.Namespace, Name: container.Spec.GitProviderRef.Name}, &gp)
	if apierrors.IsNotFound(err) {
		return ctrl.Result{}, r.leaveOutside(ctx, container, status,
			fmt.Sprintf("GitProvider %s is gone, so no host could be asked", container.Spec.GitProviderRef.Name))
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	git, err := gitAccessFor(ctx, r.Client, r.APIReader, r.Git, container.Namespace, gp.Name)
	var failed error
	if err != nil {
		failed = err
	} else {
		gitCtx, cancel := context.WithTimeout(ctx, r.scaffoldTimeout())
		defer cancel()
		repo := git.provider.Repository(container.Name)
		for _, a := range slices.Clone(status.OutsideAccounts) {
			if ours(a) {
				if err := git.provider.RemoveAccountAccess(gitCtx, repo, a.Account); err != nil {
					failed = errors.Join(failed, fmt.Errorf("account %s: %w", a.Account, err))
					continue
				}
				r.outsideEvent(container, corev1.EventTypeNormal, eventOutsideAccessRemoved, "RemoveAccess",
					fmt.Sprintf("Took account %s's write access to %s away: the Container is deleted", a.Account,
						repo.Name))
			}
			status.OutsideAccounts = slices.DeleteFunc(status.OutsideAccounts,
				func(o c4v1beta1.ContainerOutsideAccount) bool { return o.Agent == a.Agent })
		}
	}
	if failed == nil {
		return ctrl.Result{}, r.letGo(ctx, container, status)
	}
	if why := r.giveUpOnOutside(ctx, container); why != "" {
		return ctrl.Result{}, r.leaveOutside(ctx, container, status,
			fmt.Sprintf("taking it away failed (%v), and %s", failed, why))
	}
	if err := r.writeStatus(ctx, container, status); err != nil {
		return ctrl.Result{}, err
	}
	deadline := container.DeletionTimestamp.Add(r.outsideAccessTimeout())
	r.outsideEvent(container, corev1.EventTypeWarning, eventOutsideAccessNotRemoved, "RemoveAccess", fmt.Sprintf(
		"Could not take the outside accounts' access away: %v. Trying again until %s, then it is left there.",
		failed, deadline.UTC().Format(time.RFC3339)))
	return ctrl.Result{RequeueAfter: min(outsideAccessRetry, max(time.Until(deadline), time.Second))}, nil
}

// giveUpOnOutside says why a deleted Container stops trying: its namespace is
// terminating, or OutsideAccessTimeout has passed. Empty while it should try
// again.
func (r *ContainerReconciler) giveUpOnOutside(ctx context.Context, container *c4v1beta1.Container) string {
	var ns corev1.Namespace
	if err := r.APIReader.Get(ctx, client.ObjectKey{Name: container.Namespace}, &ns); err == nil &&
		(!ns.DeletionTimestamp.IsZero() || ns.Status.Phase == corev1.NamespaceTerminating) {
		return fmt.Sprintf("namespace %s is terminating", container.Namespace)
	}
	if time.Since(container.DeletionTimestamp.Time) >= r.outsideAccessTimeout() {
		return fmt.Sprintf("the Container has waited %s for it", r.outsideAccessTimeout())
	}
	return ""
}

// leaveOutside lets a deleted Container go with the access it gave left on
// the host, an OutsideAccessLeft Event naming each account.
func (r *ContainerReconciler) leaveOutside(ctx context.Context, container *c4v1beta1.Container,
	status *c4v1beta1.ContainerStatus, why string) error {
	for _, a := range status.OutsideAccounts {
		if !ours(a) {
			continue
		}
		logf.FromContext(ctx).Info("Left an outside account's access on the Git host", "account", a.Account,
			"reason", why)
		r.outsideEvent(container, corev1.EventTypeWarning, eventOutsideAccessLeft, "LeaveAccess",
			model.OutsideAccessLeftMessage(a.Account, container.Name, why))
	}
	status.OutsideAccounts = nil
	return r.letGo(ctx, container, status)
}

// outsideEvent posts an Event about an outside account's access.
func (r *ContainerReconciler) outsideEvent(container *c4v1beta1.Container, eventType, reason, action, note string) {
	if r.Recorder != nil {
		r.Recorder.Eventf(container, nil, eventType, reason, action, "%s", note)
	}
}
