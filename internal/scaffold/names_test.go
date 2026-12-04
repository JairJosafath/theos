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

package scaffold

import (
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// TestWritesThopusNames checks the names the scaffold writes into an
// application's repository after the rename to thopus (#400): the identity
// file is .thopus.yaml, a template's inputs sit under .thopus/ and are never
// copied, the commit is thopus's, and the fence protects the identity file.
func TestWritesThopusNames(t *testing.T) {
	res, err := Build(ordersAPI, webshopLayers(), Options{})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	msg := CommitMessage(ordersAPI, res.ScaffoldedFrom, nil)
	info, err := ParseCommitMessage(msg)
	if err != nil {
		t.Fatalf("ParseCommitMessage() error = %v", err)
	}
	tests := []struct {
		name string
		got  bool
	}{
		{"#400: the identity file is .thopus.yaml", IdentityPath == ".thopus.yaml"},
		{"#400: the scaffold writes .thopus.yaml", res.Files[IdentityPath].Data != nil},
		{"#400: the identity file says thopus wrote it",
			strings.HasPrefix(string(res.Files[IdentityPath].Data), "# Written once by thopus ")},
		{"#400: a template's inputs are under .thopus/", metaDir == ".thopus/"},
		{"#400: no file under .thopus/ is copied", !slices.ContainsFunc(res.Files.Paths(),
			func(p string) bool { return strings.HasPrefix(p, metaDir) })},
		{"#400: the commit's trailer is thopus-Container",
			strings.Contains(msg, "\nthopus-Container: webshop/orders-api\n")},
		{"#400: the trailer reads back", info.Container == "webshop/orders-api"},
		{"#400: the commit's author is thopus", AuthorName == "thopus"},
		{"#400: agents never change the identity file", slices.Contains(model.AgentNeverPaths, IdentityPath)},
		{"#400: the operator owns the identity file", slices.Contains(model.OperatorPaths, IdentityPath)},
	}
	for _, tt := range tests {
		if !tt.got {
			t.Error(tt.name)
		}
	}
}
