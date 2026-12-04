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
	"strings"
	"testing"
	"time"
)

// #308: decision 7's refusals of an outside account, each its own reason:
// the operator's, a Container's bot, another external Agent's; one that
// administers the repository, and one that writes it some way the factory
// did not give. Write access the operator gave is the account's to keep.
func TestOutsideAccountRefusals308(t *testing.T) {
	laptop := OutsideAccount{Agent: "laptop", Account: "outside-dev"}
	for _, tc := range []struct {
		name    string
		account OutsideAccount
		others  []OutsideAccount
		want    string
	}{
		{"#308 an account of its own is taken", laptop, []OutsideAccount{laptop}, ""},
		{"#308 the operator's own account is refused", OutsideAccount{Agent: "laptop", Account: "Thopus"}, nil,
			ReasonAccountIsOperators},
		{"#308 a Container's bot is refused", OutsideAccount{Agent: "laptop", Account: "webshop-orders-api-agent"},
			nil, ReasonAccountInUse},
		{"#308 another external Agent's account is refused", laptop,
			[]OutsideAccount{laptop, {Agent: "cloud", Account: "OUTSIDE-DEV"}}, ReasonAccountInUse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reason, message := AccountClaimed(tc.account, "thopus", "webshop", tc.others)
			if reason != tc.want || (reason != "" && !strings.Contains(message, tc.account.Account)) {
				t.Errorf("AccountClaimed = %q, %q; want %q naming the account", reason, message, tc.want)
			}
		})
	}
	for _, tc := range []struct {
		access string
		given  bool
		want   string
	}{
		{"none", false, ""},
		{"read", false, ""},
		{"write", true, ""},
		{"write", false, ReasonAccountAlreadyWrites},
		{"admin", false, ReasonAccountAdministers},
		{"admin", true, ReasonAccountAdministers},
		{"maintain", false, ReasonAccountAdministers},
	} {
		if reason, _ := AccessRefused(laptop, tc.access, tc.given); reason != tc.want {
			t.Errorf("#308 AccessRefused(%q, given %v) = %q, want %q", tc.access, tc.given, reason, tc.want)
		}
	}
}

// #308: an external Agent's account is one of the factory's, so its review
// is no person's (decision 8); an empty operator names nobody.
func TestFactoryAccountOutside308(t *testing.T) {
	if !FactoryAccount("Outside-Dev", "thopus", "webshop", "outside-dev") {
		t.Error("#308 an external Agent's account is not the factory's")
	}
	if FactoryAccount("ada", "thopus", "webshop", "outside-dev") {
		t.Error("#308 a person is the factory's")
	}
	if FactoryAccount("", "", "webshop") {
		t.Error("#308 an empty operator names the empty login")
	}
}

// #308: the operator's offer names its turn, so a turn offered again after
// an ended run is a run of its own, and a client of #310 still reads it.
func TestOutsideTurnMarker308(t *testing.T) {
	line, err := OutsideTurnMarker("web-12", 1, "web-12-r1-implement-x1", RoleImplementer, "claude", runAgent,
		30*time.Minute, 2*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	comments := []HostComment{hostAt(1, runOperator, 0, line+"\n\n@"+runAgent+" The work order.")}
	run := RunFromMarkers(RunFacts{Comments: comments, Rules: OutsideRules(runOperator, runAgent, 30*time.Minute,
		2*time.Minute), Now: hostAt(0, "", 1, "").Created})
	if m := run.Markers; m == nil || m.Turn() != "web-12-r1-implement-x1" || m.Task() != "web-12" || !m.Unclaimed {
		t.Fatalf("#308 the run reads %+v", run.Markers)
	}
	if o := ReadOutsideOffer(comments, runOperator, runAgent); !o.Named || o.Rules.Lease != 30*time.Minute {
		t.Errorf("#308 the client reads %+v", o)
	}
}

// #308: the loss line is the table's words in order, and the wait says what
// the markers say.
func TestOutsideWords308(t *testing.T) {
	if got, want := OutsideLossLine(), "Outside the cluster: NoFence, OwnModelCredential, NoCheckpoint, "+
		"CostUnreported, OwnCredential, OfferIsAComment."; got != want {
		t.Errorf("#308 OutsideLossLine = %q, want %q", got, want)
	}
	for _, tc := range []struct {
		run  MarkerRun
		want string
	}{
		{MarkerRun{Unclaimed: true}, ReasonWaitingForAgent},
		{MarkerRun{Claim: Claim{Session: "s1"}}, ReasonRunningOutside},
		{MarkerRun{Claim: Claim{Session: "s1"}, DoneWaits: "abc1234"}, ReasonDoneNotHead},
	} {
		if reason, _ := OutsideWaitMessage("laptop", runAgent, tc.run); reason != tc.want {
			t.Errorf("#308 OutsideWaitMessage(%+v) = %q, want %q", tc.run, reason, tc.want)
		}
	}
	msg := OutsideAgentsMessage([]NamedSpot{{Spot: SpotImplementer, Agent: "laptop"}})
	if !strings.Contains(msg, "implementer laptop") || !strings.HasSuffix(msg, OutsideLossLine()) {
		t.Errorf("#308 OutsideAgentsMessage = %q", msg)
	}
}
