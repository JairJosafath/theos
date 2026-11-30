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
	"strings"
	"testing"
)

// #269: the provider of github.com and gitlab.com is read from the address,
// and another provider under either is refused; any other address takes the
// provider a person names, never one guessed from its name.
func TestCheckAddressProvider269(t *testing.T) {
	for _, tc := range []struct {
		name, hostname, provider string
		// wantErr holds what the refusal says, or "" for none.
		wantErr string
	}{
		{"#269 github.com as GitHub", "github.com", "github", ""},
		{"#269 github.com under another provider", "github.com", "forgejo", `provider "forgejo" is another host's`},
		{"#269 github.com with no provider", "github.com", "", "write provider: github"},
		{"#269 gitlab.com under another provider", "gitlab.com", "github", "gitlab.com is gitlab's address"},
		{"#269 gitlab.com as GitLab, not worked on yet", "gitlab.com", "gitlab", "does not work on gitlab yet"},
		{"#269 a self-run host under any provider", "git.example.com", "github", ""},
		{"#269 a name that looks like GitHub's is not GitHub's", "github.example.com", "forgejo", ""},
		{"#269 a subdomain of github.com is not github.com", "gist.github.com", "forgejo", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckAddressProvider(tc.hostname, tc.provider)
			switch {
			case tc.wantErr == "" && err != nil:
				t.Errorf("CheckAddressProvider(%q, %q) = %v, want nil", tc.hostname, tc.provider, err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Errorf("CheckAddressProvider(%q, %q) = %v, want it to say %q", tc.hostname, tc.provider, err,
					tc.wantErr)
			}
		})
	}
	for hostname, provider := range map[string]string{"github.com": "github", "gitlab.com": "gitlab"} {
		if got, ok := AddressProvider(hostname); !ok || got != provider {
			t.Errorf("#269 AddressProvider(%q) = %q, %v; want %q", hostname, got, ok, provider)
		}
	}
	if got, ok := AddressProvider("git.example.com"); ok {
		t.Errorf("#269 AddressProvider of a self-run host = %q; want none", got)
	}
}
