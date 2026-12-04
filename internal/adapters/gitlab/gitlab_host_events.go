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

package gitlab

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/JairJosafath/thopus/internal/ports"
)

// Events on GitLab (#299). The owner's webhook is the group's where GitLab
// gives a group webhooks (Premium and Ultimate, and a self-managed
// instance's paid tiers): one hook for every project of the group, those
// made later included. Where it doesn't (a user's namespace, a group on the
// free tier, which GitLab answers 404 or 403), each repository the
// operator works in (EventHook.Repositories) gets a webhook of its own, as
// GitHub's adapter does for a user's account; a project made after an
// ensure is hooked at the next.
//
// A delivery is signed as Standard Webhooks sign, GitLab's signing token:
// webhook-signature is "v1,<base64 HMAC-SHA256>" of "<webhook-id>.<webhook-
// timestamp>.<body>", keyed with the base64 after "whsec_" of the token.
// The adapter's token is "whsec_" and the base64 of SHA-256 of the
// GitProvider's secret, so ParseEvent needs the secret alone. The plain
// X-Gitlab-Token GitLab also offers is not set: it proves who sent a
// delivery, not that its body is the one sent.
//
// GitLab shows no token it holds, so, as on the other hosts, the URL
// carries ?fingerprint=, the first 12 hex digits of the secret's SHA-256:
// a hook whose URL is the one wanted has the secret wanted.

// hookEvents are the events the hook asks for.
var hookEvents = map[string]bool{"push_events": true, "tag_push_events": true, "issues_events": true,
	"merge_requests_events": true, "note_events": true, "pipeline_events": true, "job_events": true,
	"releases_events": true, "enable_ssl_verification": true}

// signingKey is the HMAC key of secret's deliveries.
func signingKey(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

// signingToken is the signing token GitLab is given for secret.
func signingToken(secret string) string {
	return "whsec_" + base64.StdEncoding.EncodeToString(signingKey(secret))
}

// hookURL is where the hook delivers: hook.URL with the secret's
// fingerprint.
func hookURL(hook ports.EventHook) (string, error) {
	u, err := url.Parse(hook.URL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("gitlab: the receiver's address %q is no URL", hook.URL)
	}
	q := u.Query()
	sum := sha256.Sum256([]byte(hook.Secret))
	q.Set("fingerprint", hex.EncodeToString(sum[:])[:12])
	u.RawQuery = q.Encode()
	return u.String(), nil
}

type hookBody struct {
	ID  int64  `json:"id"`
	URL string `json:"url"`
}

// EnsureEventHook makes the owner's hook deliver to hook.URL, signed with
// hook.Secret: the group's, or each repository's where the group has none.
func (h *host) EnsureEventHook(ctx context.Context, hook ports.EventHook) (bool, error) {
	if hook.Secret == "" {
		return false, errors.New("gitlab: a webhook needs a secret to sign its deliveries")
	}
	want, err := hookURL(hook)
	if err != nil {
		return false, err
	}
	group := "/groups/" + url.PathEscape(h.owner) + "/hooks"
	changed, err := h.ensureHook(ctx, "the webhooks of group "+h.owner, group, want, hook.Secret)
	if !errors.Is(err, errNoGroupHooks) {
		return changed, err
	}
	for _, name := range hook.Repositories {
		repo := h.Repository(name)
		at := projectPath(repo)
		a, err := h.call(ctx, "reading project "+h.owner+"/"+name, http.MethodGet, at, nil, nil, http.StatusOK,
			http.StatusNotFound)
		if err != nil {
			return changed, err
		}
		if a.status == http.StatusNotFound {
			continue
		}
		c, err := h.ensureHook(ctx, "the webhooks of "+h.owner+"/"+name, at+"/hooks", want, hook.Secret)
		if err != nil {
			return changed, err
		}
		changed = changed || c
	}
	return changed, nil
}

// errNoGroupHooks is a group, or a namespace, that holds no webhook.
var errNoGroupHooks = errors.New("gitlab: the owner holds no webhook of its own")

// ensureHook ensures, among the hooks at path, one delivering to want,
// signed with secret's token, and none else to its address's path.
func (h *host) ensureHook(ctx context.Context, what, path, want, secret string) (bool, error) {
	a, err := h.do(ctx, http.MethodGet, path+"?per_page=100", nil)
	if err != nil {
		return false, err
	}
	switch a.status {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusForbidden:
		if strings.HasPrefix(path, "/groups/") {
			return false, errNoGroupHooks
		}
		return false, failed("reading "+what, a)
	default:
		return false, failed("reading "+what, a)
	}
	var hooks []hookBody
	if err := json.Unmarshal(a.data, &hooks); err != nil {
		return false, fmt.Errorf("gitlab: reading %s: unreadable answer", what)
	}
	wantURL, _ := url.Parse(want)
	body := map[string]any{"url": want, "signing_token": signingToken(secret)}
	for k, v := range hookEvents {
		body[k] = v
	}
	var kept *hookBody
	changed := false
	for i := range hooks {
		u, err := url.Parse(hooks[i].URL)
		if err != nil || u.Path != wantURL.Path {
			continue // somebody else's
		}
		if kept == nil && (hooks[i].URL == want || !slicesHasExact(hooks, want)) {
			kept = &hooks[i]
			continue
		}
		if _, err := h.call(ctx, "removing a webhook of "+what, http.MethodDelete,
			path+"/"+strconv.FormatInt(hooks[i].ID, 10), nil, nil, http.StatusNoContent, http.StatusNotFound); err != nil {
			return false, err
		}
	}
	if kept == nil {
		if _, err := h.call(ctx, "making a webhook in "+what, http.MethodPost, path, body, nil,
			http.StatusCreated); err != nil {
			return false, err
		}
		return true, nil
	}
	changed = kept.URL != want
	// Every ensure sets the events and the token again, so what somebody
	// changed in GitLab's pages is put back.
	if _, err := h.call(ctx, "editing a webhook of "+what, http.MethodPut,
		path+"/"+strconv.FormatInt(kept.ID, 10), body, nil, http.StatusOK); err != nil {
		return false, err
	}
	return changed, nil
}

// slicesHasExact says whether one of hooks delivers to want exactly.
func slicesHasExact(hooks []hookBody, want string) bool {
	for _, k := range hooks {
		if k.URL == want {
			return true
		}
	}
	return false
}

// ParseEvent checks a delivery's signature against secret and says what
// it concerns.
func (h *host) ParseEvent(header func(string) string, body, secret []byte) (ports.Event, error) {
	if len(secret) == 0 || !signed(header, body, signingKey(string(secret))) {
		return ports.Event{}, ports.ErrBadSignature
	}
	var d struct {
		ObjectKind string `json:"object_kind"`
		Ref        string `json:"ref"`
		Tag        bool   `json:"tag"`
		Project    struct {
			Path string `json:"path_with_namespace"`
		} `json:"project"`
		Attributes struct {
			IID          int    `json:"iid"`
			SourceBranch string `json:"source_branch"`
			Ref          string `json:"ref"`
			Tag          bool   `json:"tag"`
		} `json:"object_attributes"`
		Issue *struct {
			IID int `json:"iid"`
		} `json:"issue"`
		MergeRequest *struct {
			IID          int    `json:"iid"`
			SourceBranch string `json:"source_branch"`
		} `json:"merge_request"`
	}
	if err := json.Unmarshal(body, &d); err != nil {
		return ports.Event{}, fmt.Errorf("gitlab: an unreadable delivery: %w", err)
	}
	e := ports.Event{Kind: header("X-Gitlab-Event"), Repository: h.repositoryOf(d.Project.Path)}
	switch d.ObjectKind {
	case "issue":
		e.Number = d.Attributes.IID
	case "merge_request":
		e.Number, e.Branch = d.Attributes.IID, d.Attributes.SourceBranch
	case "note":
		switch {
		case d.Issue != nil:
			e.Number = d.Issue.IID
		case d.MergeRequest != nil:
			e.Number, e.Branch = d.MergeRequest.IID, d.MergeRequest.SourceBranch
		}
	case "pipeline":
		switch {
		case d.MergeRequest != nil:
			e.Branch = d.MergeRequest.SourceBranch
		case !d.Attributes.Tag && !strings.HasPrefix(d.Attributes.Ref, "refs/"):
			e.Branch = d.Attributes.Ref
		}
	case "build":
		if !d.Tag && !strings.HasPrefix(d.Ref, "refs/") {
			e.Branch = d.Ref
		}
	case "push":
		e.Branch = strings.TrimPrefix(d.Ref, "refs/heads/")
	}
	return e, nil
}

// repositoryOf is the repository's name under the owner of a project's
// full path; a project in a subgroup of the owner keeps its subgroup.
func (h *host) repositoryOf(full string) string {
	if name, ok := strings.CutPrefix(full, h.owner+"/"); ok {
		return name
	}
	return full
}

// signed says whether one of the delivery's signatures is key's of its id,
// timestamp and body.
func signed(header func(string) string, body, key []byte) bool {
	id, ts := header("webhook-id"), header("webhook-timestamp")
	if id == "" || ts == "" {
		return false
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + ts + "."))
	mac.Write(body)
	want := mac.Sum(nil)
	for sig := range strings.FieldsSeq(header("webhook-signature")) {
		version, value, ok := strings.Cut(sig, ",")
		if !ok || version != "v1" {
			continue
		}
		got, err := base64.StdEncoding.DecodeString(value)
		if err == nil && hmac.Equal(got, want) {
			return true
		}
	}
	return false
}
