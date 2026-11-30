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
	"fmt"
	"slices"
)

// The providers of the Git hosts whose address names one, as a
// GitProvider's spec.provider spells them.
const (
	ProviderGitHub = "github"
	ProviderGitLab = "gitlab"
)

// addressHosts are the Git hosts whose provider their address alone names,
// by host name: one company runs each, at that one address
// (docs/plans/no-cluster.md, decision 11). Any other address is a host
// someone runs themselves, such as a GitHub Enterprise Server, a
// self-managed GitLab or a Forgejo, whose provider a person names: theos
// never guesses it from the name.
var addressHosts = map[string]string{
	"github.com": ProviderGitHub,
	"gitlab.com": ProviderGitLab,
}

// AddressProvider is the provider a Git host's address names, and whether
// it names one: hostname is the host in lower case, its port left out.
func AddressProvider(hostname string) (provider string, ok bool) {
	provider, ok = addressHosts[hostname]
	return provider, ok
}

// CheckAddressProvider refuses a GitProvider on hostname, in lower case
// with its port left out, whose provider is not the one the address names,
// and one on such a host whose provider the factory knows no CI system of
// yet (#269). An address that names no provider takes any provider; HostCI
// checks it is one the factory knows.
func CheckAddressProvider(hostname, provider string) error {
	named, ok := AddressProvider(hostname)
	if !ok {
		return nil
	}
	if provider != named {
		return fmt.Errorf("%s is %s's address; provider %q is another host's: write provider: %s", hostname,
			named, provider, named)
	}
	if !slices.Contains(Hosts(), named) {
		return fmt.Errorf("%s is %s's address, and theos does not work on %s yet; the providers it knows are %s",
			hostname, named, named, joinAnd(Hosts()))
	}
	return nil
}
