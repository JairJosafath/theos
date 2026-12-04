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
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/gitlab/gitlabtest"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/contract"
)

// eventSecret is the secret the deliveries of TestParseEvent299 are signed with.
const eventSecret = "s3cret"

type listener struct {
	srv *httptest.Server
	mu  sync.Mutex
	got []contract.Delivery
}

func listen(t *testing.T) *listener {
	t.Helper()
	l := &listener{}
	l.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		header := r.Header.Clone()
		l.mu.Lock()
		l.got = append(l.got, contract.Delivery{URL: "http://" + r.Host + r.URL.RequestURI(), Header: header.Get,
			Body: body})
		l.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(l.srv.Close)
	return l
}

func (l *listener) bases() [2]string {
	return [2]string{l.srv.URL, strings.Replace(l.srv.URL, "127.0.0.1", "localhost", 1)}
}

func (l *listener) received() []contract.Delivery {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.got)
}

// #299: the owner's webhook is its group's: one hook, its URL and token
// changed in place, deliveries for issues, merge requests and commit
// statuses read to their project, number and branch, signed as Standard
// Webhooks sign, and a wrong secret, a changed body or no signature
// refused.
func TestEventsContract299(t *testing.T) {
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	contract.Events(t, contract.EventsEnv{
		New: func(t *testing.T) ports.GitHost { return clusterHost(t, gl) },
		Receiver: func(t *testing.T, _ ports.GitHost) contract.Receiver {
			l := listen(t)
			return contract.Receiver{Bases: l.bases(), Received: l.received}
		},
		Hooks: func(_ *testing.T, h ports.GitHost) []string { return gl.Hooks(h.Repository("any").Owner) },
	})
	if calls := gl.Unserved(); len(calls) > 0 {
		t.Errorf("the adapter made calls the fake GitLab doesn't serve: %q", calls)
	}
}

// #299: where the group holds no webhook (GitLab's free tier), each
// repository the operator works in that exists gets its own, and no other.
func TestEventsWithoutGroupHooks299(t *testing.T) {
	ctx := context.Background()
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	gl.NoGroupHooks()
	h := clusterHost(t, gl)
	for _, name := range []string{"shop", "other"} {
		if _, err := h.EnsureRepository(ctx, name, ""); err != nil {
			t.Fatal(err)
		}
	}
	l := listen(t)
	hook := ports.EventHook{URL: l.bases()[0] + "/git-events/p", Secret: "s3cret",
		Repositories: []string{"shop", "not-made-yet"}}
	for i, want := range []bool{true, false} {
		if changed, err := h.EnsureEventHook(ctx, hook); err != nil || changed != want {
			t.Fatalf("EnsureEventHook() #%d = %t, %v; want %t", i+1, changed, err, want)
		}
	}
	if got := gl.Hooks(h.owner + "/shop"); len(got) != 1 || !strings.HasPrefix(got[0], hook.URL+"?fingerprint=") {
		t.Errorf("shop's hooks = %q, want one to %s", got, hook.URL)
	}
	if got := gl.Hooks(h.owner + "/other"); len(got) != 0 {
		t.Errorf("other's hooks = %q, want none: the operator doesn't work there", got)
	}
	repo := h.Repository("shop")
	issue, err := h.CreateIssue(ctx, repo, "An issue", "", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := l.received()
	if len(got) == 0 {
		t.Fatal("no delivery came")
	}
	e, err := h.ParseEvent(got[len(got)-1].Header, got[len(got)-1].Body, []byte("s3cret"))
	if err != nil || e.Repository != "shop" || e.Number != issue.Number {
		t.Errorf("ParseEvent() = %+v, %v; want shop's issue %d", e, err, issue.Number)
	}
}

// #299: what each of GitLab's events concerns, as docs.gitlab.com's
// webhook events page shapes them, cut down to what names it; signed as
// Standard Webhooks sign.
func TestParseEvent299(t *testing.T) {
	h := &host{owner: "acme"}
	const secret = eventSecret
	for _, c := range []struct {
		kind, body string
		want       ports.Event
	}{
		{"Issue Hook", `{"object_kind":"issue","project":{"path_with_namespace":"acme/shop"},"object_attributes":{"iid":3}}`,
			ports.Event{Repository: "shop", Number: 3}},
		{"Merge Request Hook", `{"object_kind":"merge_request","project":{"path_with_namespace":"acme/shop"},` +
			`"object_attributes":{"iid":4,"source_branch":"task/a"}}`, ports.Event{Repository: "shop", Number: 4,
			Branch: "task/a"}},
		{"Note Hook", `{"object_kind":"note","project":{"path_with_namespace":"acme/shop"},"issue":{"iid":5}}`,
			ports.Event{Repository: "shop", Number: 5}},
		{"Note Hook", `{"object_kind":"note","project":{"path_with_namespace":"acme/shop"},` +
			`"merge_request":{"iid":6,"source_branch":"task/b"}}`, ports.Event{Repository: "shop", Number: 6,
			Branch: "task/b"}},
		{"Pipeline Hook", `{"object_kind":"pipeline","project":{"path_with_namespace":"acme/shop"},` +
			`"object_attributes":{"ref":"main","tag":false}}`, ports.Event{Repository: "shop", Branch: "main"}},
		{"Pipeline Hook", `{"object_kind":"pipeline","project":{"path_with_namespace":"acme/shop"},` +
			`"object_attributes":{"ref":"refs/merge-requests/4/head"},"merge_request":{"iid":4,"source_branch":"task/a"}}`,
			ports.Event{Repository: "shop", Branch: "task/a"}},
		{"Pipeline Hook", `{"object_kind":"pipeline","project":{"path_with_namespace":"acme/shop"},` +
			`"object_attributes":{"ref":"v1.0.0","tag":true}}`, ports.Event{Repository: "shop"}},
		{"Job Hook", `{"object_kind":"build","ref":"task/c","tag":false,"project":{"path_with_namespace":"acme/shop"}}`,
			ports.Event{Repository: "shop", Branch: "task/c"}},
		{"Push Hook", `{"object_kind":"push","ref":"refs/heads/main","project":{"path_with_namespace":"acme/shop"}}`,
			ports.Event{Repository: "shop", Branch: "main"}},
		{"Tag Push Hook", `{"object_kind":"tag_push","ref":"refs/tags/v1","project":{"path_with_namespace":"acme/shop"}}`,
			ports.Event{Repository: "shop"}},
		{"Release Hook", `{"object_kind":"release","project":{"path_with_namespace":"acme/shop"}}`,
			ports.Event{Repository: "shop"}},
	} {
		header := signedHeader(c.kind, "1700000000", c.body)
		c.want.Kind = c.kind
		if got, err := h.ParseEvent(header, []byte(c.body), []byte(secret)); err != nil || got != c.want {
			t.Errorf("ParseEvent(%s %s) = %+v, %v; want %+v", c.kind, c.body, got, err, c.want)
		}
	}
	body := `{"object_kind":"issue"}`
	for what, header := range map[string]func(string) string{
		"a signature of another id": func(k string) string {
			if k == "webhook-id" {
				return "msg_2"
			}
			return signedHeader("Issue Hook", "1", body)(k)
		},
		"a v2 signature": func(k string) string {
			if k == "webhook-signature" {
				return strings.ReplaceAll(signedHeader("Issue Hook", "1", body)(k), "v1,", "v2,")
			}
			return signedHeader("Issue Hook", "1", body)(k)
		},
		"the plain token alone": func(k string) string { return map[string]string{"X-Gitlab-Token": secret}[k] },
	} {
		if _, err := h.ParseEvent(header, []byte(body), []byte(secret)); !errors.Is(err, ports.ErrBadSignature) {
			t.Errorf("ParseEvent() of %s = %v, want ErrBadSignature", what, err)
		}
	}
}

// signedHeader is the headers of a delivery of body as GitLab signs it
// with signingToken(secret).
func signedHeader(kind, ts, body string) func(string) string {
	const id, secret = "msg_1", eventSecret
	key, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(signingToken(secret), "whsec_"))
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + ts + "." + body))
	h := map[string]string{"X-Gitlab-Event": kind, "webhook-id": id, "webhook-timestamp": ts,
		"webhook-signature": "v1,bogus v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))}
	return func(k string) string { return h[k] }
}
