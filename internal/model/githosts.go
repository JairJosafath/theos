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
// self-managed GitLab or a Forgejo, whose provider a person names: thopus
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
		return fmt.Errorf("%s is %s's address, and thopus does not work on %s yet; the providers it knows are %s",
			hostname, named, named, joinAnd(Hosts()))
	}
	return nil
}

// ProviderURL is a GitProvider's address: url as given, or, for a github
// provider that names none, github.com (#81). Only github has a default:
// every other host is one someone runs, at an address they name.
func ProviderURL(provider, url string) string {
	if url == "" && provider == ProviderGitHub {
		return GitHubWeb
	}
	return url
}

// HostCapabilities are the optional capabilities of a Git host the factory
// uses where a host has them (docs/plans/github-host.md, decision 3).
type HostCapabilities struct {
	// OwnRunners: the operator keeps a pool of the project's own CI runners
	// registered to the owner (spec.ci).
	OwnRunners bool
	// PyPI: there is a Python package index, the host's own or one
	// spec.packages.pypi names.
	PyPI bool
}

// MissingCapabilities names, in a sentence each, the optional capabilities c
// lacks and what follows from it, in a fixed order; none when it has all.
func MissingCapabilities(c HostCapabilities) []string {
	var missing []string
	if !c.OwnRunners {
		missing = append(missing, "own runners: the host's runners take the jobs, so spec.ci keeps no pool of the "+
			"project's own")
	}
	if !c.PyPI {
		missing = append(missing, "PyPI: the host has no Python package index, so name one in spec.packages.pypi "+
			"or Python packages aren't published")
	}
	return missing
}
