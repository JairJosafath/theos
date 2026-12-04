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
	"context"
	"time"

	corev1 "k8s.io/api/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// tokenRenewRetry is how soon a running sandbox's Task tries again to mint
// a token that failed to.
const tokenRenewRetry = time.Minute

// renewRunToken mints the Container's agent token again while a sandbox
// of the Task runs, once it is within model.TokenRenewBefore of its end, as
// a run's start does (ensureAgentGit): the run reads it from its mounted
// Secret (#418), so a run longer than a GitHub App's installation token's
// hour can still push. It returns when to look again: at the next renewal,
// tokenRenewRetry after a failure, zero for no run or a token that doesn't
// run out. The old token stays until no sandbox started before the new one
// runs, as for any renewal.
func (r *TaskReconciler) renewRunToken(ctx context.Context, status *c4v1beta1.TaskStatus,
	container *c4v1beta1.Container) time.Duration {
	if status.Sandbox == "" || isFinal(status.Phase) {
		return 0
	}
	expires, err := r.agentTokenExpires(ctx, container)
	if err != nil {
		return 0
	}
	now := r.now()
	if model.TokenExpiring(expires, now) {
		log := logf.FromContext(ctx).WithValues("container", container.Name, "sandbox", status.Sandbox)
		provider, repo, err := r.gitRepo(ctx, container)
		if err == nil {
			_, err = r.ensureAgentGit(ctx, container, provider, repo)
		}
		if err == nil {
			expires, err = r.agentTokenExpires(ctx, container)
		}
		if err != nil {
			log.Error(err, "Failed to mint the running sandbox's agent token again; trying again")
			return tokenRenewRetry
		}
		log.Info("Minted the agent token again for a running sandbox")
	}
	at, ok := model.TokenRenewAt(expires)
	if !ok {
		return 0
	}
	return max(at.Sub(now), tokenRenewRetry)
}

// agentTokenExpires is when the token of the Container's agent Git Secret
// runs out, "" for one that doesn't, read live: the operator doesn't watch
// Secrets.
func (r *TaskReconciler) agentTokenExpires(ctx context.Context, container *c4v1beta1.Container) (string, error) {
	var secret corev1.Secret
	if err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: container.Namespace,
		Name: agentGitSecret(container.Name)}, &secret); err != nil {
		return "", err
	}
	return string(secret.Data[agentTokenExpires]), nil
}

// soonerRequeue is result, looked at again within again when that is sooner; an
// again of zero changes nothing.
func soonerRequeue(result ctrl.Result, again time.Duration) ctrl.Result {
	if again > 0 && (result.RequeueAfter == 0 || again < result.RequeueAfter) {
		result.RequeueAfter = again
	}
	return result
}
