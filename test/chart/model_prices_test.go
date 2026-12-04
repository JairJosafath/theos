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
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// TestModelPrices checks manager.modelPrices (docs/plans/harnesses.md,
// decision 7, #58): none by default, and each entry one --model-price flag the
// manager parses to the price it was given, a missing cache price as 0.
func TestModelPrices(t *testing.T) {
	helm := helmBinary(t)
	out, err := exec.Command(helm, "template", release, chartDir, "--namespace", releaseNS).Output()
	if err != nil {
		t.Fatalf("helm template: %v", err)
	}
	if got := managerArgs(t, "the chart", out, "--model-price="); len(got) != 0 {
		t.Errorf("the chart's manager has %q by default, want no price", got)
	}

	values := filepath.Join(t.TempDir(), "values.yaml")
	if err := os.WriteFile(values, []byte(`manager:
  modelPrices:
    gpt-5.1-codex: {input: 1.25, output: 10, cacheRead: 0.125}
    qwen3:32b: {input: 0, output: 0}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err = exec.Command(helm, "template", release, chartDir, "--namespace", releaseNS, "-f", values).Output()
	if err != nil {
		t.Fatalf("helm template with prices: %v", err)
	}
	got := model.Prices{}
	for _, a := range managerArgs(t, "the chart with prices", out, "--model-price=") {
		name, price, err := model.ParsePrice(strings.TrimPrefix(a, "--model-price="))
		if err != nil {
			t.Errorf("the manager would refuse %s: %v", a, err)
		}
		got[name] = price
	}
	want := model.Prices{"gpt-5.1-codex": {Input: 1.25, Output: 10, CacheRead: 0.125}, "qwen3:32b": {}}
	if got.String() != want.String() {
		t.Errorf("the chart's manager has prices %s, want %s", got, want)
	}
}

// managerArgs returns every argument of the manager container starting with
// prefix.
func managerArgs(t *testing.T, where string, manifests []byte, prefix string) []string {
	t.Helper()
	var args []string
	for line := range strings.SplitSeq(string(manifests), "\n") {
		a, ok := strings.CutPrefix(strings.TrimSpace(line), "- "+prefix)
		if ok {
			args = append(args, prefix+a)
		}
	}
	if managerArg(t, where, manifests, "--leader-elect") == "" {
		t.Fatalf("%s: the manager has no --leader-elect, so this is not its Deployment", where)
	}
	return slices.Clip(args)
}
