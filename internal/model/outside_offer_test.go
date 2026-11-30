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

package model

import (
	"testing"
	"time"
)

// outsideOffer is the operator's offer of web-12's round 1 to account, with
// lease and grace in minutes, or t fails.
func outsideOffer(t *testing.T, account string, lease, grace int) string {
	t.Helper()
	line, err := OutsideOfferMarker("web-12", 1, RoleImplementer, "claude", account,
		time.Duration(lease)*time.Minute, time.Duration(grace)*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return line + "\n\n@" + account + " The work order."
}

// #310: what an outside agent's client reads of an issue's comments: the
// operator's offer naming its account, the lease and the grace that offer
// states, and whether the offer is open to claim.
func TestReadOutsideOffer310(t *testing.T) {
	m := runMarkers{t}
	offer := hostAt(1, runOperator, 0, outsideOffer(t, runAgent, 30, 2))
	claim := hostAt(2, runAgent, 1, m.session(MarkerClaim, "s1", ""))
	type want struct {
		named, open bool
		lease       time.Duration
		holder      string
	}
	for _, tc := range []struct {
		name     string
		comments []HostComment
		at       int
		want     want
	}{
		{"#310 no offer: nothing named, nothing open", nil, 1, want{lease: ClaimLease}},
		{"#310 an unclaimed offer naming the account is open, with its lease", []HostComment{offer}, 1,
			want{named: true, open: true, lease: 30 * time.Minute}},
		{"#310 an offer from any other account counts for nothing", []HostComment{
			hostAt(1, "mallory", 0, outsideOffer(t, runAgent, 30, 2))}, 1, want{lease: ClaimLease}},
		{"#310 the account's own offer counts for nothing", []HostComment{
			hostAt(1, runAgent, 0, outsideOffer(t, runAgent, 30, 2))}, 1, want{lease: ClaimLease}},
		{"#310 an offer naming another account is not this client's", []HostComment{
			hostAt(1, runOperator, 0, outsideOffer(t, "someone-else", 30, 2))}, 1, want{lease: 30 * time.Minute}},
		{"#310 an offer naming no account is not this client's", []HostComment{
			hostAt(1, runOperator, 0, m.offer(RoleImplementer))}, 1, want{lease: ClaimLease}},
		{"#310 a live claim holds the offer", []HostComment{offer, claim}, 20,
			want{named: true, lease: 30 * time.Minute, holder: "s1"}},
		{"#310 the offer's lease, not the default, ends the claim", []HostComment{offer, claim}, 33,
			want{named: true, open: true, lease: 30 * time.Minute, holder: "s1"}},
		{"#310 a done answers the offer", []HostComment{offer, claim,
			hostAt(3, runAgent, 5, m.done("s1", runHead, "", "Did it."))}, 40,
			want{named: true, lease: 30 * time.Minute, holder: "s1"}},
		{"#310 an ended closes the offer", []HostComment{offer, claim,
			hostAt(3, runOperator, 40, m.ended(EndSilent))}, 41,
			want{named: true, lease: 30 * time.Minute, holder: "s1"}},
		{"#310 a released offer is open again", []HostComment{offer, claim,
			hostAt(3, runAgent, 5, m.session(MarkerRelease, "s1", ""))}, 6,
			want{named: true, open: true, lease: 30 * time.Minute}},
		{"#310 the next round's offer is open again", []HostComment{offer, claim,
			hostAt(3, runAgent, 5, m.done("s1", runHead, "", "Did it.")),
			hostAt(4, runOperator, 50, outsideOffer(t, runAgent, 30, 2))}, 51,
			want{named: true, open: true, lease: 30 * time.Minute}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := ReadOutsideOffer(tc.comments, runOperator, runAgent)
			got := want{named: o.Named, open: o.Open(hostAt(0, "", tc.at, "").Created), lease: o.Rules.Lease,
				holder: o.Claim.Session}
			if got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

// #310: an offer's lease and grace out of decision 10's bounds are read as
// the defaults, and OutsideOfferMarker refuses to write them.
func TestOutsideOfferBounds310(t *testing.T) {
	for _, c := range []struct{ lease, grace int }{{9, 5}, {1441, 5}, {60, 0}, {60, 61}} {
		if _, err := OutsideOfferMarker("web-12", 1, RoleImplementer, "claude", runAgent,
			time.Duration(c.lease)*time.Minute, time.Duration(c.grace)*time.Minute); err == nil {
			t.Errorf("lease %d, grace %d written; want refused", c.lease, c.grace)
		}
	}
	if _, err := OutsideOfferMarker("web-12", 1, RoleImplementer, "claude", "", ClaimLease, ClaimGrace); err == nil {
		t.Error("an offer naming no account written; want refused")
	}
	line := "<!-- theos:offer account=" + runAgent + " agent=claude grace=0 lease=5000 role=implement round=1 " +
		"task=web-12 -->"
	o := ReadOutsideOffer([]HostComment{hostAt(1, runOperator, 0, line)}, runOperator, runAgent)
	if !o.Named || o.Rules.Lease != ClaimLease || o.Rules.Grace != ClaimGrace {
		t.Errorf("read %+v, want the default lease and grace", o.Rules)
	}
}
