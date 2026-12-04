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

package chart

import (
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/jira"
	"github.com/JairJosafath/thopus/internal/adapters/linear"
	"github.com/JairJosafath/thopus/internal/adapters/slack"
)

// The addresses of Slack, Linear and Jira (docs/plans/done/requests-and-chat.md,
// step 13, #164): chat.slack.apiURL, requests.linear.apiURL and
// requests.jira.apiURL, each the operator's flag, with the default the flag
// has.
var hostAddresses = []struct{ value, flag, def string }{
	{"chat.slack.apiURL", "--chat-slack-api-url=", slack.DefaultAddress},
	{"requests.linear.apiURL", "--linear-api-url=", linear.APIURL},
	{"requests.jira.apiURL", "--jira-api-url=", jira.APIURL},
}

// TestHostAddressesDefaultToTheFlags: the default chart gives the operator
// each address, the one its flag defaults to, whether or not chat is on.
func TestHostAddressesDefaultToTheFlags(t *testing.T) {
	helm := helmBinary(t)
	for _, sets := range [][]string{nil, {chatOn}} {
		out := mustRender(t, helm, sets...)
		for _, h := range hostAddresses {
			if got := managerArg(t, "the chart", out, h.flag); got != h.flag+h.def {
				t.Errorf("--set %v: the manager has %q, want %q", sets, got, h.flag+h.def)
			}
		}
	}
}

// TestHostAddressesAreSettings: each value sets its flag, and an empty one
// leaves the flag out, so the operator's own default holds.
func TestHostAddressesAreSettings(t *testing.T) {
	helm := helmBinary(t)
	for _, h := range hostAddresses {
		url := "https://proxy.example.com/" + strings.Split(h.value, ".")[1]
		out := mustRender(t, helm, h.value+"="+url)
		if got := managerArg(t, "the chart", out, h.flag); got != h.flag+url {
			t.Errorf("%s=%s: the manager has %q, want %q", h.value, url, got, h.flag+url)
		}
		out = mustRender(t, helm, h.value+"=")
		if got := managerArg(t, "the chart", out, h.flag); got != "" {
			t.Errorf("%s empty: the manager has %q, want no such flag", h.value, got)
		}
	}
}

// TestHostAddressesRefuse: an address the operator would refuse fails the
// render, and Jira's token never goes over http.
func TestHostAddressesRefuse(t *testing.T) {
	helm := helmBinary(t)
	for _, set := range []string{
		"chat.slack.apiURL=slack.com/api",
		"chat.slack.apiURL=https://slack.com/api?x=1",
		"requests.linear.apiURL=ftp://api.linear.app",
		"requests.linear.apiURL=https://ada:secret@api.linear.app/graphql",
		"requests.jira.apiURL=http://api.atlassian.com",
		"requests.jira.apiURL=https://api.atlassian.com#x",
	} {
		if out, err := renderChat(helm, set); err == nil {
			t.Errorf("helm template --set %s renders (%d bytes); the chart must refuse it", set, len(out))
		}
	}
	if out, err := renderChat(helm, "chat.slack.apiURL=http://slack.internal:8080/api"); err != nil {
		t.Errorf("an http address for Slack is refused: %v\n%s", err, out)
	}
}
