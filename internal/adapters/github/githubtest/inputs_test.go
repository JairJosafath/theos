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

package githubtest

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// TestRefusedInputs: the fake hands git and the disk no name, ref or
// argument a request could turn into an option or a path out of its root
// (#398, CodeQL's command and path injection alerts on this file).
func TestRefusedInputs(t *testing.T) {
	names := []struct {
		name string
		ok   bool
	}{
		{"shop", true}, {"orders-api", true}, {"a.b_c-d", true}, {".github", true},
		{"", false}, {".", false}, {"..", false}, {"../escape", false}, {"a/b", false},
		{"-x", true}, // a directory under the root, never an option: dir is always after -C
		{"a b", false}, {"a\nb", false}, {"..x", false}, {`a\b`, false},
	}
	for _, tt := range names {
		if got := safeName.MatchString(tt.name); got != tt.ok {
			t.Errorf("safeName %q = %v, want %v", tt.name, got, tt.ok)
		}
	}

	refs := []struct {
		ref string
		ok  bool
	}{
		{"main", true}, {"refs/heads/feature/x", true}, {"v1.2.0", true},
		{"0123456789abcdef0123456789abcdef01234567", true}, {"heads/main", true},
		{"", false}, {"-x", false}, {"--upload-pack=touch /tmp/x", false}, {"--output=/tmp/x", false},
		{"a..b", false}, {"refs/../../x", false}, {"../x", false}, {".hidden", false},
		{"refs/heads/", false}, {"a b", false}, {"a\nb", false}, {"a^{commit}", false},
	}
	for _, tt := range refs {
		if got := validRef(tt.ref); got != tt.ok {
			t.Errorf("validRef %q = %v, want %v", tt.ref, got, tt.ok)
		}
	}

	s := &Server{root: t.TempDir()}
	for _, bad := range [][2]string{{"..", "x"}, {"o", ".."}, {"../../etc", "x"}, {"o", "../../x"}, {"o/p", "x"}} {
		got := s.dir(bad[0], bad[1])
		if got != filepath.Join(s.root, "invalid", "invalid.git") {
			t.Errorf("dir(%q, %q) = %s, want the root's invalid directory", bad[0], bad[1], got)
		}
	}
	if got := s.dir("o", "p"); got != filepath.Join(s.root, "o", "p.git") {
		t.Errorf("dir(o, p) = %s", got)
	}

	for _, args := range [][]string{
		{"rev-parse", "--upload-pack=touch /tmp/x"},
		{"rev-parse", "-c"},
		{"log", "--output=/tmp/x"},
		{"cat-file", "-e", "-x"},
		{"cat-file", "-e", "a\x00b"},
		{"update-ref", "refs/heads/x\nmore", "sha"},
	} {
		if _, err := s.gitIn("o", "p", args...); err == nil || !strings.Contains(err.Error(), "refused") {
			t.Errorf("gitIn %q: %v, want refused", args, err)
		}
	}
}

// TestRefusedRequests: the routes that take a name or a ref answer a bad
// one with GitHub's own errors before git or the disk sees it (#398).
func TestRefusedRequests(t *testing.T) {
	s := New(t, "ada", "token")
	call := func(method, path, body string) int {
		t.Helper()
		req, err := http.NewRequest(method, s.URL()+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer token")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	if code := call(http.MethodPost, "/api/v3/user/repos", `{"name":"shop","auto_init":false}`); code != http.StatusCreated {
		t.Fatalf("creating shop: %d", code)
	}
	for _, tt := range []struct {
		what, method, path, body string
		want                     int
	}{
		{"a repository named ..", http.MethodPost, "/api/v3/user/repos", `{"name":".."}`, http.StatusUnprocessableEntity},
		{"a repository out of the root", http.MethodPost, "/api/v3/user/repos", `{"name":"../escape"}`, http.StatusUnprocessableEntity},
		{"a repository with a slash", http.MethodPost, "/api/v3/user/repos", `{"name":"a/b"}`, http.StatusUnprocessableEntity},
		{"a branch like an option", http.MethodGet, "/api/v3/repos/ada/shop/branches/--upload-pack=x", "", http.StatusNotFound},
		{"a commit like an option", http.MethodGet, "/api/v3/repos/ada/shop/commits/--output=x", "", http.StatusUnprocessableEntity},
		{"a commit with ..", http.MethodGet, "/api/v3/repos/ada/shop/commits/main..x", "", http.StatusUnprocessableEntity},
		{"a ref like an option", http.MethodPost, "/api/v3/repos/ada/shop/git/refs",
			`{"ref":"refs/heads/x","sha":"--upload-pack=x"}`, http.StatusUnprocessableEntity},
		{"a ref with ..", http.MethodPost, "/api/v3/repos/ada/shop/git/refs",
			`{"ref":"refs/../../x","sha":"0123456789abcdef0123456789abcdef01234567"}`, http.StatusUnprocessableEntity},
		{"deleting a ref with ..", http.MethodDelete, "/api/v3/repos/ada/shop/git/refs/heads/..", "", http.StatusUnprocessableEntity},
		{"a tag with a newline", http.MethodPost, "/api/v3/repos/ada/shop/git/tags",
			`{"tag":"v1\ntagger x","message":"m","object":"main","type":"commit"}`, http.StatusUnprocessableEntity},
	} {
		if got := call(tt.method, tt.path, tt.body); got != tt.want {
			t.Errorf("%s: %d, want %d", tt.what, got, tt.want)
		}
	}
}
