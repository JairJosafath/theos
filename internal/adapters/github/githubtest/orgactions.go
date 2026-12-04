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
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"golang.org/x/crypto/nacl/box"
)

// An organization's Actions variables and secrets (#418), as
// https://docs.github.com/en/rest/actions/variables and
// /rest/actions/secrets document them:
//
//	POST   /orgs/{org}/actions/variables             make one; 409 when it exists
//	PATCH  /orgs/{org}/actions/variables/{name}      set one's value and visibility; 404 without it
//	DELETE /orgs/{org}/actions/variables/{name}      remove one; 404 without it
//	GET    /orgs/{org}/actions/secrets/public-key    the key a secret is sealed with
//	PUT    /orgs/{org}/actions/secrets/{name}        make one (201) or replace it (204), sealed with that key
//	DELETE /orgs/{org}/actions/secrets/{name}        remove one; 404 without it
//
// A name is kept in upper case. Each answers 404 for an owner that is no
// organization, and 403 to a token that administers nothing. The fake opens
// each secret with its private key, so OrgSecret reads back what a workflow
// would get, and refuses one sealed with another key.

var orgActionsPath = regexp.MustCompile(`^/api/v3/orgs/([^/]+)/actions/(variables|secrets)(?:/([^/]+))?$`)

// orgActions is an organization's Actions: its variables and secrets by
// name, each with its visibility.
type orgActions struct {
	variables map[string]orgEntry
	secrets   map[string]orgEntry
}

// orgEntry is a variable's or a secret's value, a secret's opened, and who
// sees it ("all", "private" or "selected").
type orgEntry struct {
	value, visibility string
}

// actionsKeyID names the fake's one public key.
const actionsKeyID = "568250167242549743"

// OrgVariable returns the organization's variable name, and whether it has
// one, with its visibility.
func (s *Server) OrgVariable(org, name string) (value, visibility string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.orgActionsOf(org).variables[strings.ToUpper(name)]
	return e.value, e.visibility, ok
}

// OrgSecret returns the organization's secret name, opened, and whether it
// has one, with its visibility.
func (s *Server) OrgSecret(org, name string) (value, visibility string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.orgActionsOf(org).secrets[strings.ToUpper(name)]
	return e.value, e.visibility, ok
}

// SetOrgVariable sets the organization's variable name as a person would in
// its settings, visible to all its repositories.
func (s *Server) SetOrgVariable(org, name, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orgActionsOf(org).variables[strings.ToUpper(name)] = orgEntry{value: value, visibility: "all"}
}

// orgActionsOf is org's Actions, made on first use.
func (s *Server) orgActionsOf(org string) *orgActions {
	if s.orgActions == nil {
		s.orgActions = map[string]*orgActions{}
	}
	a := s.orgActions[org]
	if a == nil {
		a = &orgActions{variables: map[string]orgEntry{}, secrets: map[string]orgEntry{}}
		s.orgActions[org] = a
	}
	return a
}

// actionsKeys is the fake's key pair, made on first use.
func (s *Server) actionsKeys() (public, private *[32]byte) {
	if s.actionsPublic == nil {
		pub, priv, err := box.GenerateKey(rand.Reader)
		if err != nil {
			panic(err)
		}
		s.actionsPublic, s.actionsPrivate = pub, priv
	}
	return s.actionsPublic, s.actionsPrivate
}

// serveOrgActions serves an organization's Actions variables and secrets,
// reporting whether the path was one of theirs.
func (s *Server) serveOrgActions(w http.ResponseWriter, r *http.Request) bool {
	m := orgActionsPath.FindStringSubmatch(r.URL.Path)
	if m == nil {
		return false
	}
	org, kind, name := m[1], m[2], strings.ToUpper(m[3])
	switch {
	case !s.orgs[org]:
		reply(w, http.StatusNotFound, message("Not Found"))
	case s.acting != s.admin:
		reply(w, http.StatusForbidden, message("Must have admin rights to Repository."))
	case kind == "variables":
		s.orgVariablesAPI(w, r, s.orgActionsOf(org), name)
	default:
		s.orgSecretsAPI(w, r, s.orgActionsOf(org), m[3])
	}
	return true
}

type orgActionsBody struct {
	Name           string `json:"name"`
	Value          string `json:"value"`
	Visibility     string `json:"visibility"`
	EncryptedValue string `json:"encrypted_value"`
	KeyID          string `json:"key_id"`
}

func readOrgActions(w http.ResponseWriter, r *http.Request) (orgActionsBody, bool) {
	var b orgActionsBody
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		reply(w, http.StatusUnprocessableEntity, message("Validation Failed"))
		return b, false
	}
	switch b.Visibility {
	case "all", "private", "selected":
		return b, true
	}
	reply(w, http.StatusUnprocessableEntity, message("Validation Failed: visibility is required"))
	return b, false
}

func (s *Server) orgVariablesAPI(w http.ResponseWriter, r *http.Request, a *orgActions, name string) {
	_, exists := a.variables[name]
	switch {
	case name == "" && r.Method == http.MethodPost:
		b, ok := readOrgActions(w, r)
		if !ok {
			return
		}
		b.Name = strings.ToUpper(b.Name)
		if !variableName.MatchString(b.Name) || strings.HasPrefix(b.Name, "GITHUB_") {
			reply(w, http.StatusUnprocessableEntity, message("Invalid variable name"))
			return
		}
		if _, taken := a.variables[b.Name]; taken {
			reply(w, http.StatusConflict, message("Already exists - Variable already exists"))
			return
		}
		a.variables[b.Name] = orgEntry{value: b.Value, visibility: b.Visibility}
		reply(w, http.StatusCreated, nil)
	case name != "" && r.Method == http.MethodPatch:
		b, ok := readOrgActions(w, r)
		if !ok {
			return
		}
		if !exists {
			reply(w, http.StatusNotFound, message("Not Found"))
			return
		}
		a.variables[name] = orgEntry{value: b.Value, visibility: b.Visibility}
		reply(w, http.StatusNoContent, nil)
	case name != "" && r.Method == http.MethodDelete && exists:
		delete(a.variables, name)
		reply(w, http.StatusNoContent, nil)
	case name != "" && r.Method == http.MethodDelete:
		reply(w, http.StatusNotFound, message("Not Found"))
	default:
		s.notServed(w, r)
	}
}

func (s *Server) orgSecretsAPI(w http.ResponseWriter, r *http.Request, a *orgActions, raw string) {
	public, private := s.actionsKeys()
	if raw == "public-key" && r.Method == http.MethodGet {
		reply(w, http.StatusOK, struct {
			KeyID string `json:"key_id"`
			Key   string `json:"key"`
		}{actionsKeyID, base64.StdEncoding.EncodeToString(public[:])})
		return
	}
	name := strings.ToUpper(raw)
	_, exists := a.secrets[name]
	switch {
	case name != "" && r.Method == http.MethodPut:
		b, ok := readOrgActions(w, r)
		if !ok {
			return
		}
		if !variableName.MatchString(name) || strings.HasPrefix(name, "GITHUB_") {
			reply(w, http.StatusUnprocessableEntity, message("Invalid secret name"))
			return
		}
		sealed, err := base64.StdEncoding.DecodeString(b.EncryptedValue)
		var opened []byte
		ok = err == nil && b.KeyID == actionsKeyID
		if ok {
			opened, ok = box.OpenAnonymous(nil, sealed, public, private)
		}
		if !ok {
			reply(w, http.StatusUnprocessableEntity, message("Bad request - the secret is not sealed with the key key_id names"))
			return
		}
		a.secrets[name] = orgEntry{value: string(opened), visibility: b.Visibility}
		if exists {
			reply(w, http.StatusNoContent, nil)
		} else {
			reply(w, http.StatusCreated, nil)
		}
	case name != "" && r.Method == http.MethodDelete && exists:
		delete(a.secrets, name)
		reply(w, http.StatusNoContent, nil)
	case name != "" && r.Method == http.MethodDelete:
		reply(w, http.StatusNotFound, message("Not Found"))
	default:
		s.notServed(w, r)
	}
}

// A repository's own Actions secrets (#418), as /rest/actions/secrets
// documents them:
//
//	GET    /repos/{owner}/{repo}/actions/secrets/public-key    the key a secret is sealed with
//	PUT    /repos/{owner}/{repo}/actions/secrets/{name}        make one (201) or replace it (204)
//
// to the repository's administrator; 403 to an installation token, 404 for
// a repository that isn't there.
var repoSecretsPath = regexp.MustCompile(`^/api/v3/repos/([^/]+)/([^/]+)/actions/secrets/([^/]+)$`)

// RepoSecret returns the repository's own secret name, opened, and whether
// it has one.
func (s *Server) RepoSecret(owner, repo, name string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.repoSecrets[owner+"/"+repo][strings.ToUpper(name)]
	return value, ok
}

// serveRepoSecrets serves a repository's own Actions secrets.
func (s *Server) serveRepoSecrets(w http.ResponseWriter, r *http.Request) {
	m := repoSecretsPath.FindStringSubmatch(r.URL.Path)
	key := m[1] + "/" + m[2]
	public, private := s.actionsKeys()
	switch {
	case s.repos[key] == nil:
		reply(w, http.StatusNotFound, message("Not Found"))
	case s.grant != nil || s.acting != s.admin:
		reply(w, http.StatusForbidden, message("Resource not accessible by integration"))
	case m[3] == "public-key" && r.Method == http.MethodGet:
		reply(w, http.StatusOK, struct {
			KeyID string `json:"key_id"`
			Key   string `json:"key"`
		}{actionsKeyID, base64.StdEncoding.EncodeToString(public[:])})
	case r.Method == http.MethodPut:
		var b orgActionsBody
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			reply(w, http.StatusUnprocessableEntity, message("Validation Failed"))
			return
		}
		name := strings.ToUpper(m[3])
		sealed, err := base64.StdEncoding.DecodeString(b.EncryptedValue)
		var opened []byte
		ok := err == nil && b.KeyID == actionsKeyID && variableName.MatchString(name)
		if ok {
			opened, ok = box.OpenAnonymous(nil, sealed, public, private)
		}
		if !ok {
			reply(w, http.StatusUnprocessableEntity, message("Bad request - the secret is not sealed with the key key_id names"))
			return
		}
		if s.repoSecrets == nil {
			s.repoSecrets = map[string]map[string]string{}
		}
		if s.repoSecrets[key] == nil {
			s.repoSecrets[key] = map[string]string{}
		}
		_, exists := s.repoSecrets[key][name]
		s.repoSecrets[key][name] = string(opened)
		if exists {
			reply(w, http.StatusNoContent, nil)
		} else {
			reply(w, http.StatusCreated, nil)
		}
	default:
		s.notServed(w, r)
	}
}
