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
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// The fake's side of a named account's access to a repository (#306,
// docs/plans/external-agents.md, decision 7). Each call answers as GitHub
// documents it (/rest/collaborators/collaborators and
// /rest/collaborators/invitations):
//
//	GET    /users/{login}                                an account, 404 without it
//	GET    /repos/{o}/{r}/collaborators/{u}/permission   permission, the legacy base role (admin, write, read or none),
//	                                                     and role_name, the role itself; 404 for an account it lacks
//	PUT    /repos/{o}/{r}/collaborators/{u}              a collaborator's new permission (pull, triage, push, maintain or
//	                                                     admin), 204; otherwise an invitation, 201, which gives nothing
//	                                                     until AcceptInvitation; 404 for an account it lacks
//	DELETE /repos/{o}/{r}/collaborators/{u}              remove a collaborator, 204, an invitation staying as it was;
//	                                                     404 for an account it lacks
//	GET    /repos/{o}/{r}/invitations                    the invitations not yet accepted
//	DELETE /repos/{o}/{r}/invitations/{id}               take one back, 204
//
// New's user administers every repository, AddUser's write every one, and
// AddAccount's have nothing until they are given it.

var (
	userPath         = regexp.MustCompile(`^/api/v3/users/([^/]+)$`)
	collaboratorPath = regexp.MustCompile(`^/collaborators/([^/]+)(/permission)?$`)
	invitationPath   = regexp.MustCompile(`^/invitations/([0-9]+)$`)
)

// The roles of a collaborator the fake names more than once; read and
// write are apps.go's levelRead and levelWrite.
const (
	roleAdmin  = "admin"
	roleTriage = "triage"
	roleNone   = "none"
)

// invitation is an account invited to a repository as a collaborator, with
// the role it is offered.
type invitation struct {
	id          int64
	login, role string
}

// AddAccount makes an account with no token and no access of its own: one
// that is given access, and reads its repositories through it.
func (s *Server) AddAccount(login string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.accounts == nil {
		s.accounts = map[string]bool{}
	}
	s.accounts[login] = true
}

// SetCollaborator makes login a collaborator of owner/name with role, as a
// repository's administrator would: any role, a custom one too, whose base
// role GitHub reports as write.
func (s *Server) SetCollaborator(owner, name, login, role string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if kept := s.repos[owner+"/"+name]; kept != nil {
		kept.collaborators()[login] = role
	}
}

// AcceptInvitation accepts login's invitation to owner/name, as the account
// does on GitHub, and reports whether there was one.
func (s *Server) AcceptInvitation(owner, name, login string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.repos[owner+"/"+name]
	if kept == nil {
		return false
	}
	for i, inv := range kept.invitations {
		if strings.EqualFold(inv.login, login) {
			kept.collaborators()[inv.login] = inv.role
			kept.invitations = append(kept.invitations[:i], kept.invitations[i+1:]...)
			return true
		}
	}
	return false
}

func (r *repo) collaborators() map[string]string {
	if r.collabs == nil {
		r.collabs = map[string]string{}
	}
	return r.collabs
}

// knownAccount is the login GitHub has under login, which it matches without
// case, and whether it has one.
func (s *Server) knownAccount(login string) (string, bool) {
	for known := range s.accounts {
		if strings.EqualFold(known, login) {
			return known, true
		}
	}
	for _, known := range s.tokens {
		if strings.EqualFold(known, login) {
			return known, true
		}
	}
	return "", false
}

// role is login's role on kept: a collaborator's own, admin for New's user,
// write for AddUser's, none otherwise.
func (s *Server) role(kept *repo, login string) string {
	if role, ok := kept.collabs[login]; ok {
		return role
	}
	switch {
	case login == s.admin:
		return roleAdmin
	case s.hasToken(login):
		return levelWrite
	}
	return roleNone
}

func (s *Server) hasToken(login string) bool {
	for _, known := range s.tokens {
		if known == login {
			return true
		}
	}
	return false
}

// baseRole is the legacy permission GitHub reports for role.
func baseRole(role string) string {
	switch role {
	case roleAdmin, levelRead, roleNone, levelWrite:
		return role
	case roleTriage:
		return levelRead
	}
	return levelWrite // maintain, and a custom role on a base of write
}

// roleOfPermission is the role PUT's permission names.
var roleOfPermission = map[string]string{"pull": levelRead, roleTriage: roleTriage, "push": levelWrite,
	"maintain": "maintain", roleAdmin: roleAdmin}

// serveUser answers GET /users/{login}.
func (s *Server) serveUser(w http.ResponseWriter, login string) {
	if known, ok := s.knownAccount(login); ok {
		reply(w, http.StatusOK, struct {
			Login string `json:"login"`
		}{known})
		return
	}
	reply(w, http.StatusNotFound, message("Not Found"))
}

// accountsAPI serves a repository's collaborators and invitations, and says
// whether rest was one of their calls.
func (s *Server) accountsAPI(w http.ResponseWriter, r *http.Request, kept *repo, rest string) bool {
	if m := collaboratorPath.FindStringSubmatch(rest); m != nil {
		login, ok := s.knownAccount(m[1])
		switch {
		case !ok:
			reply(w, http.StatusNotFound, message("Not Found"))
		case m[2] != "" && r.Method == http.MethodGet:
			role := s.role(kept, login)
			reply(w, http.StatusOK, struct {
				Permission string `json:"permission"`
				RoleName   string `json:"role_name"`
			}{baseRole(role), role})
		case m[2] == "" && r.Method == http.MethodPut:
			s.invite(w, r, kept, login)
		case m[2] == "" && r.Method == http.MethodDelete:
			delete(kept.collabs, login)
			w.WriteHeader(http.StatusNoContent)
		default:
			s.notServed(w, r)
		}
		return true
	}
	switch m := invitationPath.FindStringSubmatch(rest); {
	case rest == "/invitations" && r.Method == http.MethodGet:
		type invitee struct {
			Login string `json:"login"`
		}
		out := []struct {
			ID      int64   `json:"id"`
			Invitee invitee `json:"invitee"`
		}{}
		for _, inv := range kept.invitations {
			out = append(out, struct {
				ID      int64   `json:"id"`
				Invitee invitee `json:"invitee"`
			}{inv.id, invitee{inv.login}})
		}
		reply(w, http.StatusOK, out)
	case m != nil && r.Method == http.MethodDelete:
		id, _ := strconv.ParseInt(m[1], 10, 64)
		for i, inv := range kept.invitations {
			if inv.id == id {
				kept.invitations = append(kept.invitations[:i], kept.invitations[i+1:]...)
				w.WriteHeader(http.StatusNoContent)
				return true
			}
		}
		reply(w, http.StatusNotFound, message("Not Found"))
	default:
		return false
	}
	return true
}

// invite answers PUT /collaborators/{u}: a collaborator's role changes, any
// other account is invited, or its invitation offers the new role.
func (s *Server) invite(w http.ResponseWriter, r *http.Request, kept *repo, login string) {
	var body struct {
		Permission string `json:"permission"`
	}
	if r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			reply(w, http.StatusUnprocessableEntity, message("Problems parsing JSON"))
			return
		}
	}
	if body.Permission == "" {
		body.Permission = "push"
	}
	role, ok := roleOfPermission[body.Permission]
	if !ok {
		reply(w, http.StatusUnprocessableEntity, message("Validation Failed"))
		return
	}
	if _, ok := kept.collabs[login]; ok {
		kept.collabs[login] = role
		w.WriteHeader(http.StatusNoContent)
		return
	}
	for _, inv := range kept.invitations {
		if inv.login == login {
			inv.role = role
			reply(w, http.StatusCreated, struct {
				ID int64 `json:"id"`
			}{inv.id})
			return
		}
	}
	s.nextID++
	kept.invitations = append(kept.invitations, &invitation{id: s.nextID, login: login, role: role})
	reply(w, http.StatusCreated, struct {
		ID int64 `json:"id"`
	}{s.nextID})
}
