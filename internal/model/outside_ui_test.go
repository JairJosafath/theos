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
	"encoding/json"
	"os"
	"testing"
)

// TestOutsideLossesAreTheUIs312 holds OutsideLosses to the file the UI's
// copy is held to (ui/src/model/outside.test.ts), so the words on the UI's
// outside mark are the operator's (#312).
func TestOutsideLossesAreTheUIs312(t *testing.T) {
	raw, err := os.ReadFile("../../ui/src/model/testdata/outside/losses.json")
	if err != nil {
		t.Fatal(err)
	}
	var want []struct {
		Reason string
		Says   string
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	got := OutsideLosses()
	if len(got) != len(want) {
		t.Fatalf("OutsideLosses has %d losses, losses.json %d", len(got), len(want))
	}
	for i, l := range got {
		if l.Reason != want[i].Reason || l.Says != want[i].Says {
			t.Errorf("loss %d: %q %q, losses.json has %q %q", i, l.Reason, l.Says, want[i].Reason, want[i].Says)
		}
	}
}
