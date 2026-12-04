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

package scaffold

import (
	"bufio"
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/model"
)

// Identity is the content of .thopus.yaml: which Container a repository is.
// The Session client reads it to register Sessions on the right Container.
type Identity struct {
	Project        string   `yaml:"project"`
	SoftwareSystem string   `yaml:"softwareSystem"`
	Container      string   `yaml:"container"`
	Type           string   `yaml:"type"`
	ScaffoldedFrom []string `yaml:"scaffoldedFrom"`
	// Checks is when CI ran the full check as the Standard's files were
	// scaffolded: EveryChange or BeforeRelease. Only a Container with a Standard
	// has it.
	Checks string `yaml:"checks,omitempty"`
	// License is the SPDX id of the LICENSE the operator wrote, when a
	// license was set as the repository was scaffolded.
	License string `yaml:"license,omitempty"`
}

const identityHeader = "# Written once by thopus when this repository was scaffolded.\n" +
	"# The Session client reads it to find this repository's Container.\n"

// Marshal returns the identity file's content.
func (id Identity) Marshal() ([]byte, error) {
	data, err := yaml.Marshal(id)
	if err != nil {
		return nil, err
	}
	return append([]byte(identityHeader), data...), nil
}

// ParseIdentity reads an identity file.
func ParseIdentity(data []byte) (Identity, error) {
	var id Identity
	if err := yaml.Unmarshal(data, &id); err != nil {
		return Identity{}, fmt.Errorf("parse %s: %w", IdentityPath, err)
	}
	if id.Project == "" || id.Container == "" {
		return Identity{}, fmt.Errorf("parse %s: project and container are required", IdentityPath)
	}
	return id, nil
}

// Commit trailers that mark the operator's own initial commit.
const (
	trailerContainer    = "thopus-Container"
	trailerFrom         = "Scaffolded-From"
	trailerRelationship = "Applied-Relationship"
	trailerBundle       = "Scaffolded-Bundle"
	trailerDomain       = "Scaffolded-Domain"
	trailerCIImageGo    = "Scaffolded-CI-Image-Go"
	trailerCIImageBase  = "Scaffolded-CI-Image-Base"
)

// Author of the initial commit.
const (
	AuthorName  = "thopus"
	AuthorEmail = "factory@factory.thopus.io"
)

// CommitMessage is the message of the single initial commit. Its trailers let the
// operator recognise its own commit when it retries, and recover what it recorded.
func CommitMessage(in Input, scaffoldedFrom []string, relationships []model.AppliedRelationship) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Scaffold %s\n\n", in.Container)
	fmt.Fprintf(&b, "Created by thopus for Container %s in SoftwareSystem %s.\n", in.Container, in.SoftwareSystem)
	b.WriteString("Scaffolding happens once; from here on the repository is yours.\n\n")
	fmt.Fprintf(&b, "%s: %s/%s\n", trailerContainer, in.Project, in.Container)
	for _, from := range scaffoldedFrom {
		fmt.Fprintf(&b, "%s: %s\n", trailerFrom, from)
	}
	for _, rel := range relationships {
		fmt.Fprintf(&b, "%s: %s\n", trailerRelationship, rel)
	}
	if checks := scaffoldedChecks(in); checks != "" {
		fmt.Fprintf(&b, "%s: %s\n", trailerChecks, checks)
	}
	if in.Standard != "" {
		// #287: the images the Standard's files were rendered with, which a
		// recovered scaffold records.
		images := in.CIImages.OrDefault()
		fmt.Fprintf(&b, "%s: %s\n", trailerCIImageGo, images.Go)
		fmt.Fprintf(&b, "%s: %s\n", trailerCIImageBase, images.Base)
	}
	if in.Bundle != "" {
		fmt.Fprintf(&b, "%s: %s\n", trailerBundle, scaffoldedBundle(in))
	}
	for _, d := range in.Domains {
		fmt.Fprintf(&b, "%s: %s\n", trailerDomain, d)
	}
	return b.String()
}

// CommitInfo is what the operator reads back from its own commit.
type CommitInfo struct {
	// Container is project/container.
	Container      string
	ScaffoldedFrom []string
	// Relationships are the Relationships whose Connectors were applied. Commits
	// made before targets were recorded give only their names.
	Relationships []model.AppliedRelationship
	// Checks is when CI runs the full check as the Standard's files were
	// scaffolded; commits made before it was recorded, or of a Container without
	// a Standard, leave it empty.
	Checks string
	// Bundle is the Bundle the Container's entries were expanded from, as they
	// were at the scaffold; nil for a Container naming its sides, or a commit
	// made before it was recorded.
	Bundle *model.Bundle
	// Domains are the Domains the scaffold wrote, by name, sorted; empty for a
	// Container whose system named none.
	Domains []string
	// CIImages are the toolchain images the Standard's files were rendered
	// with (#287); nil for a Container without a Standard, or a commit made
	// before they were recorded, which was rendered with
	// model.LegacyCIImages.
	CIImages *model.CIImages
}

// ErrNotOurs means a commit wasn't made by the operator.
var ErrNotOurs = errors.New("commit was not made by thopus")

// ParseCommitMessage reads the trailers of an initial commit, or returns ErrNotOurs.
func ParseCommitMessage(msg string) (CommitInfo, error) {
	var info CommitInfo
	scanner := bufio.NewScanner(strings.NewReader(msg))
	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), ": ")
		if !ok {
			continue
		}
		switch key {
		case trailerContainer:
			info.Container = strings.TrimSpace(value)
		case trailerFrom:
			info.ScaffoldedFrom = append(info.ScaffoldedFrom, strings.TrimSpace(value))
		case trailerRelationship:
			info.Relationships = append(info.Relationships, model.ParseAppliedRelationship(value))
		case trailerChecks:
			info.Checks = strings.TrimSpace(value)
		case trailerBundle:
			bundle := model.ParseBundle(value)
			info.Bundle = &bundle
		case trailerDomain:
			info.Domains = append(info.Domains, strings.TrimSpace(value))
		case trailerCIImageGo:
			info.ciImages().Go = strings.TrimSpace(value)
		case trailerCIImageBase:
			info.ciImages().Base = strings.TrimSpace(value)
		}
	}
	if info.Container == "" {
		return CommitInfo{}, ErrNotOurs
	}
	return info, nil
}

// ciImages is info's CI images, made on first use.
func (info *CommitInfo) ciImages() *model.CIImages {
	if info.CIImages == nil {
		info.CIImages = &model.CIImages{}
	}
	return info.CIImages
}

// RenderedCIImages are the toolchain images the Standard's files in the
// scaffold commit were rendered with: its trailers', each one missing
// model.LegacyCIImages', as a commit without them was scaffolded at 0.32.0
// (#287).
func (info CommitInfo) RenderedCIImages() model.CIImages {
	if info.CIImages == nil {
		return model.LegacyCIImages()
	}
	return info.CIImages.OrLegacy()
}

// scaffoldedChecks is when CI runs the full check as in's Standard files
// render, or "" for a Container without a Standard.
func scaffoldedChecks(in Input) string {
	if in.Standard == "" {
		return ""
	}
	return model.StandardVersion{Checks: in.Checks}.Normal().Checks
}

// scaffoldedBundle is the Bundle in's entries were expanded from, as the
// commit records it.
func scaffoldedBundle(in Input) model.Bundle {
	return model.Bundle{Name: in.Bundle, Framework: in.Framework, Standard: in.Standard,
		Compute: in.Compute, Deployment: in.Deployment}
}
