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

package model

import (
	"testing"
	"time"
)

// TestTokenExpiring81: an agent's token that runs out is minted again once
// it has less than TokenRenewBefore left; one that never runs out never is.
func TestTokenExpiring81(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	tests := []struct {
		name    string
		expires string
		want    bool
	}{
		{"lives until revoked", "", false},
		{"an hour left", at(time.Hour), false},
		{"just over the margin", at(TokenRenewBefore + time.Minute), false},
		{"at the margin", at(TokenRenewBefore), true},
		{"ten minutes left", at(10 * time.Minute), true},
		{"run out", at(-time.Minute), true},
		{"unreadable", "soon", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := TokenExpiring(tt.expires, now); got != tt.want {
				t.Errorf("TokenExpiring(%q) = %v, want %v", tt.expires, got, tt.want)
			}
		})
	}
}

// TestMissingCapabilities81: what a host lacks is named, own runners first.
func TestMissingCapabilities81(t *testing.T) {
	if got := MissingCapabilities(HostCapabilities{OwnRunners: true, PyPI: true}); len(got) != 0 {
		t.Errorf("a host with both lacks %q, want nothing", got)
	}
	got := MissingCapabilities(HostCapabilities{})
	if len(got) != 2 || got[0][:len("own runners")] != "own runners" || got[1][:len("PyPI")] != "PyPI" {
		t.Errorf("a host with neither lacks %q, want own runners, then PyPI", got)
	}
}

// TestProviderURL81: only a github provider has a default address.
func TestProviderURL81(t *testing.T) {
	for _, tt := range []struct{ provider, url, want string }{
		{ProviderGitHub, "", GitHubWeb},
		{ProviderGitHub, "https://ghe.example.com", "https://ghe.example.com"},
		{ProviderGitLab, "", ""},
		{"forgejo", "http://git:3000", "http://git:3000"},
	} {
		if got := ProviderURL(tt.provider, tt.url); got != tt.want {
			t.Errorf("ProviderURL(%q, %q) = %q, want %q", tt.provider, tt.url, got, tt.want)
		}
	}
}

// TestTokenRenewAt418 covers #418: a token that runs out is minted again
// TokenRenewBefore before it does, which is when a running sandbox's
// Task looks again; one that lives until revoked, or whose end doesn't
// parse, has no such time.
func TestTokenRenewAt418(t *testing.T) {
	at, ok := TokenRenewAt("2026-12-04T13:00:00Z")
	if want := time.Date(2026, 12, 4, 12, 15, 0, 0, time.UTC); !ok || !at.Equal(want) {
		t.Errorf("TokenRenewAt = %v, %v; want %v", at, ok, want)
	}
	for _, expires := range []string{"", "soon"} {
		if _, ok := TokenRenewAt(expires); ok {
			t.Errorf("TokenRenewAt(%q) has a time", expires)
		}
	}
}
