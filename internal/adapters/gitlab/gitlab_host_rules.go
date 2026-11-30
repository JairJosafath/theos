/*
Copyright 2026 The theos Authors.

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

package gitlab

import (
	"context"
	"net/http"
	"net/url"

	"github.com/JairJosafath/theos/internal/ports"
)

// Branch and tag rules on GitLab (#296). The factory's own Standard keeps
// this file from agents (factory-self's protectedPaths): it is what refuses
// a rule GitLab can't hold.

// GitLab's access levels.
const (
	accessNoOne      = 0
	accessMaintainer = 40
)

// ProtectBranch fences branch as GitLab's protected branches can: nobody
// pushes to it, or the maintainers alone, the token's account among them,
// when the rule lets the operator push; maintainers merge; nobody forces a
// push. A rule with checks also makes the project merge only a merge
// request whose pipeline passed. A protected branch holds no paths, and
// lets no account but a maintainer merge (code owners' approvals are a paid
// tier's), so a rule that lets another account merge, or asks for an
// approval, is refused, ErrRuleNotHeld (#298); the paths and the checks a
// person's merge needs are theos merge's to hold (model.DecidePersonMerge),
// as on GitHub. It is safe to repeat.
func (h *host) ProtectBranch(ctx context.Context, repo ports.Repository, branch string, rule ports.BranchRule) error {
	if rule.MergesByRule() {
		return ports.ErrRuleNotHeld
	}
	what := "protecting branch " + branch + " of " + repo.Owner + "/" + repo.Name
	if _, err := h.call(ctx, what, http.MethodDelete, projectPath(repo)+"/protected_branches/"+url.PathEscape(branch),
		nil, nil, http.StatusNoContent, http.StatusNotFound); err != nil {
		return err
	}
	push := accessNoOne
	if rule.OperatorPushes {
		push = accessMaintainer
	}
	if _, err := h.call(ctx, what, http.MethodPost, projectPath(repo)+"/protected_branches",
		map[string]any{keyName: branch, "push_access_level": push, "merge_access_level": accessMaintainer,
			"allow_force_push": false}, nil, http.StatusCreated); err != nil {
		return err
	}
	if len(rule.StatusContexts) == 0 {
		return nil
	}
	_, err := h.call(ctx, what, http.MethodPut, projectPath(repo),
		map[string]any{"only_allow_merge_if_pipeline_succeeds": true}, nil, http.StatusOK)
	return err
}

// ProtectTags lets only maintainers create the tags pattern matches. It is
// safe to repeat: GitLab's 409 is the rule already there.
func (h *host) ProtectTags(ctx context.Context, repo ports.Repository, pattern string) error {
	_, err := h.call(ctx, "protecting tags "+pattern+" of "+repo.Owner+"/"+repo.Name, http.MethodPost,
		projectPath(repo)+"/protected_tags", map[string]any{keyName: pattern, "create_access_level": accessMaintainer},
		nil, http.StatusCreated, http.StatusConflict)
	return err
}
