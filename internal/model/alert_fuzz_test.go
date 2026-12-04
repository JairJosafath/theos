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
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// alertKeyShape is the shape every alert's Key has: 24 hex digits.
var alertKeyShape = regexp.MustCompile(`^[0-9a-f]{24}$`)

// FuzzParseAlerts feeds the AlertSource parsers bodies an outside sender
// controls (Scorecard Fuzzing, alert 33). A body is an error or alerts,
// never a panic, and every alert has a key and a name; the recorded
// deliveries in testdata/alerts are the seeds, and go test runs them.
func FuzzParseAlerts(f *testing.F) {
	fixtures, err := filepath.Glob(filepath.Join("testdata", "alerts", "*.json"))
	if err != nil || len(fixtures) == 0 {
		f.Fatalf("no recorded deliveries in testdata/alerts: %v", err)
	}
	for _, fixture := range fixtures {
		body, err := os.ReadFile(fixture)
		if err != nil {
			f.Fatal(err)
		}
		for _, typ := range []string{AlertTypeAlertmanager, AlertTypeSentry, AlertTypeGeneric} {
			for _, resource := range []string{SentryResourceIssueAlert, SentryResourceIssue} {
				f.Add(typ, resource, body)
			}
		}
	}
	f.Add(AlertTypeGeneric, "", []byte(`{"name":3,"labels":{"a":[1]},"status":{}}`))
	f.Add(AlertTypeAlertmanager, "", []byte(`{"alerts":[{}],"truncatedAlerts":-5}`))
	f.Fuzz(func(t *testing.T, typ, resource string, body []byte) {
		alerts, more, err := ParseAlerts(typ, resource, body, AlertLabels{})
		if err != nil {
			return
		}
		if more < 0 {
			t.Errorf("more = %d, want 0 or more", more)
		}
		for i, a := range alerts {
			if !alertKeyShape.MatchString(a.Key) {
				t.Errorf("alert %d: Key = %q, want 24 hex digits", i, a.Key)
			}
			if a.Name == "" {
				t.Errorf("alert %d has no name", i)
			}
		}
	})
}
