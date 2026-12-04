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
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/yaml"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/nocluster"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/fake"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// webshopFile is a file of the webshop sample (config/samples/webshop),
// its Project named ns and its GitProvider's owner ns, so the sample's
// repositories are its own on the suite's shared fake host.
func webshopFile(ns, file string) []byte {
	GinkgoHelper()
	data, err := os.ReadFile(filepath.Join("..", "..", "config", "samples", "webshop", file))
	Expect(err).NotTo(HaveOccurred())
	s := string(data)
	switch file {
	case "project.yaml":
		Expect(strings.Count(s, "\n  name: webshop\n")).To(Equal(1))
		s = strings.Replace(s, "\n  name: webshop\n", "\n  name: "+ns+"\n", 1)
	case "factory.yaml":
		Expect(strings.Count(s, "\n  owner: webshop\n")).To(Equal(1))
		s = strings.Replace(s, "\n  owner: webshop\n", "\n  owner: "+ns+"\n", 1)
	}
	return []byte(s)
}

// joinFiles is files as one stream of documents.
func joinFiles(files ...[]byte) []byte {
	return bytes.Join(files, []byte("\n---\n"))
}

// applySample creates each object of stream in ns but the Project, whose
// spec it puts on the Project newProjectNamespace made. The Containers come
// last, once every object they read is there: thopus scaffold reads the
// whole model at once, while a Relationship created after its Container
// may miss the scaffold (AddedAfterScaffold), which is no drift.
func applySample(ns string, stream []byte) {
	GinkgoHelper()
	var containers []*unstructured.Unstructured
	defer func() {
		for _, u := range containers {
			Expect(k8sClient.Create(ctx, u)).To(Succeed(), "creating Container %s", u.GetName())
		}
	}()
	reader := utilyaml.NewYAMLReader(bufio.NewReader(bytes.NewReader(stream)))
	for {
		doc, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return
		}
		Expect(err).NotTo(HaveOccurred())
		var obj map[string]any
		Expect(yaml.Unmarshal(doc, &obj)).To(Succeed())
		if obj == nil {
			continue
		}
		u := &unstructured.Unstructured{Object: obj}
		if u.GetKind() == "Project" {
			var sample c4v1beta1.Project
			Expect(yaml.Unmarshal(doc, &sample)).To(Succeed())
			var project c4v1beta1.Project
			Expect(k8sClient.Get(ctx, key(ns, ns), &project)).To(Succeed())
			Expect(patch(&project, func() { project.Spec = sample.Spec })).To(Succeed())
			continue
		}
		u.SetNamespace(ns)
		if u.GetKind() == "Container" {
			containers = append(containers, u)
			continue
		}
		Expect(k8sClient.Create(ctx, u)).To(Succeed(), "creating %s %s", u.GetKind(), u.GetName())
	}
}

// serveSampleTemplates registers on each host the templates the sample's
// catalog pins, as this checkout's templates/ holds them, so both sides
// fetch the same trees at the sample's refs.
func serveSampleTemplates(objs modelfacts.Objects, hosts ...*fake.Git) {
	GinkgoHelper()
	for _, entry := range modelfacts.Catalog(objs) {
		Expect(entry.TemplatePath).To(BeEmpty(), "the sample names no template path")
		tree, err := scaffold.ReadTree(os.DirFS(filepath.Join("..", "..", "templates", path.Base(entry.TemplateURL))))
		Expect(err).NotTo(HaveOccurred())
		for _, host := range hosts {
			host.AddTemplate(entry.TemplateURL, entry.TemplateRef, tree)
		}
	}
}

// fakeHosts gives each GitProvider its view of one fake host.
type fakeHosts struct{ git *fake.Git }

func (h fakeHosts) GitHost(cfg ports.Config) (ports.GitHost, error) { return h.git.For(cfg), nil }

// #317 (docs/plans/no-cluster.md, step 7): thopus scaffold and the Container
// reconciler scaffold the same repositories. The webshop sample, applied,
// is scaffolded by the operator on the suite's fake host; the same files,
// decoded as model files with the suite operator's flags in
// model/settings.yaml, are scaffolded by thopus scaffold on a second fake.
// Each Container's repository holds the same tree under the same first
// commit message on both, and main the same rule.
var _ = Describe("thopus scaffold beside the Container reconciler", func() {
	It("pushes the tree, the first commit and the rule the operator does, on the webshop sample (#317)", func() {
		ns := newProjectNamespace()
		token := rand.Text()
		story := joinFiles(webshopFile(ns, "project.yaml"), webshopFile(ns, "story.yaml"))
		setup := joinFiles(webshopFile(ns, "factory.yaml"), webshopFile(ns, "bundle.yaml"))
		// The suite's ContainerReconciler runs with --session-feature local
		// and no --session-binary-url, --ci-image-go or --ci-image-base
		// (setupReconcilers); thopus scaffold reads the same here.
		settings := []byte("operator:\n  sessionFeature: local\n")
		m, err := nocluster.Decode(story, setup, settings)
		Expect(err).NotTo(HaveOccurred())
		Expect(m.Containers).NotTo(BeEmpty())

		cli := fake.New()
		serveSampleTemplates(m.Objects, gitFake, cli)

		By("scaffolding the sample with thopus scaffold on a fake of its own")
		provider := m.Objects.GitProviders[0]
		host, err := url.Parse(provider.Spec.URL)
		Expect(err).NotTo(HaveOccurred())
		var out bytes.Buffer
		env := nocluster.Env{Hosts: fakeHosts{cli}, Templates: cli, Out: &out, Now: time.Now,
			CredentialHost: func(context.Context) (nocluster.Bound, error) {
				return nocluster.Bound{Host: host.Host, HTTP: host.Scheme == "http", From: "the spec"}, nil
			},
			Credential: func(context.Context, nocluster.Bound, string) (ports.Credentials, error) {
				return ports.Credentials{Username: "c4admin", Token: token}, nil
			}}
		Expect(nocluster.Scaffold(ctx, env, m)).To(Succeed(), out.String())

		By("applying the sample and letting the operator scaffold it on the suite's fake")
		mustCreate(&corev1.Secret{ObjectMeta: objectMeta(ns, provider.Spec.CredentialsSecretRef.Name),
			StringData: map[string]string{"username": "c4admin", "token": token}})
		applySample(ns, joinFiles(setup, story))
		for _, c := range m.Containers {
			eventuallyContainer(ns, c.Name, c4v1beta1.ContainerReady)
		}

		for _, c := range m.Containers {
			By("comparing " + c.Name)
			op, tool := gitFake.Repo(ns, c.Name), cli.Repo(ns, c.Name)
			Expect(tool.Commits).To(HaveLen(1), "thopus scaffold pushes one first commit")
			Expect(op.Commits).NotTo(BeEmpty())
			Expect(tool.Commits[0].Message).To(Equal(op.Commits[0].Message),
				"%s's first commit message differs", c.Name)
			Expect(op.Commits).To(HaveLen(1), "the operator pushed after its first commit to %s", c.Name)
			Expect(tool.Files).To(Equal(op.Files), "%s's tree differs", c.Name)
			Eventually(func(g Gomega) {
				opRule, opTags := gitFake.BranchRule(ns, c.Name)
				toolRule, toolTags := cli.BranchRule(ns, c.Name)
				g.Expect(toolRule).To(Equal(opRule), "%s's rule on main differs", c.Name)
				g.Expect(toolTags).To(Equal(opTags), "%s's protected tags differ", c.Name)
				g.Expect(cli.ProtectedBranches(ns, c.Name)).To(Equal(gitFake.ProtectedBranches(ns, c.Name)))
			}).Should(Succeed())
		}
	})
})
