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

package controller

import (
	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// briefPrompts returns the Brief's prompts where its status counts them:
// every prompt written, the retired ones empty (model.PlacedPrompts).
func briefPrompts(brief *c4v1beta1.Brief) []string {
	return model.PlacedPrompts(int(brief.Spec.PromptsRetired), brief.Spec.Prompts)
}

// takenPrompts returns the prompts the running or last round took that the
// last applied round hadn't planned.
func takenPrompts(brief *c4v1beta1.Brief) []string {
	prompts := briefPrompts(brief)
	return model.RoundPrompts(prompts[:min(max(int(brief.Status.RoundPrompts), 0), len(prompts))],
		int(brief.Status.PromptsPlanned))
}
