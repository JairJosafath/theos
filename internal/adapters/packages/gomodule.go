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

package packages

import (
	"fmt"

	"golang.org/x/mod/module"
)

// UnfetchableModule says why go can't fetch, at version, the module that
// declares path from a repository whose module path is want, on a host
// that serves a module from its repository (GitHub, GitLab), or "" when it
// can: go reads such a module from the repository its path names, at the
// tag, and refuses a version the path doesn't allow.
func UnfetchableModule(want, path, version string) string {
	if path == "" {
		return "go.mod declares no module path"
	}
	if canonical := module.CanonicalVersion(version); canonical != version {
		return fmt.Sprintf("tag %s is not a canonical semantic version", version)
	}
	if err := module.Check(path, version); err != nil {
		return err.Error()
	}
	if prefix, _, ok := module.SplitPathVersion(path); !ok || prefix != want {
		return fmt.Sprintf("go.mod declares %s, and go reads a module of this host from the repository its path "+
			"names: the path must be %s", path, want)
	}
	return ""
}
