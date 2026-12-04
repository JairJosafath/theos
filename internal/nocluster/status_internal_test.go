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

package nocluster

import "testing"

// #319: the line for a refused credential names the repository's URL with no
// user name or password in it.
func TestWithoutUserinfo319(t *testing.T) {
	for raw, want := range map[string]string{
		"https://git.example.com/apps/api":                    "https://git.example.com/apps/api",
		"https://someone:a-password@git.example.com/apps/api": "https://git.example.com/apps/api",
		"https://a-token@git.example.com/apps/api":            "https://git.example.com/apps/api",
		"://not a url": "://not a url",
	} {
		if got := withoutUserinfo(raw); got != want {
			t.Errorf("withoutUserinfo(%q) = %q, want %q", raw, got, want)
		}
	}
}
