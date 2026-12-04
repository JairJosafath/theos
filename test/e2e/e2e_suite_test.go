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

package e2e

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"

	c4v1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/test/e2e/standin"
)

// Four specs on the hello-html page and stand-in agents, against the Kind
// cluster that make e2e builds: Gitea seeded, the operator deployed and the
// fixture in testdata/apps applied. They need no model keys and never touch
// another cluster: a Container is scaffolded, a Brief plans it, a Task goes two
// rounds to a merge, and a Standard bump reaches main.

var (
	ctx        context.Context
	cancel     context.CancelFunc
	k8s        client.Client
	kubeCtx    string
	giteaURL   string
	giteaToken string
	forward    *exec.Cmd
)

func TestE2E(t *testing.T) {
	RegisterFailHandler(Fail)
	_, _ = fmt.Fprintf(GinkgoWriter, "Starting thopus e2e suite\n")
	RunSpecs(t, "thopus e2e")
}

var _ = BeforeSuite(func() {
	By("checking every Agent in the fixture runs on the stand-in")
	agents, err := standin.Agents("testdata/apps")
	Expect(err).NotTo(HaveOccurred())
	Expect(agents).NotTo(BeEmpty())
	Expect(standin.Check(agents)).To(Succeed())

	ctx, cancel = context.WithCancel(context.Background())
	cluster := os.Getenv("KIND_CLUSTER")
	if cluster == "" {
		cluster = "thopus"
	}
	kubeCtx = "kind-" + cluster

	By("connecting to the Kind cluster " + cluster)
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		clientcmd.NewDefaultClientConfigLoadingRules(),
		&clientcmd.ConfigOverrides{CurrentContext: kubeCtx},
	).ClientConfig()
	Expect(err).NotTo(HaveOccurred())
	scheme := runtime.NewScheme()
	Expect(clientgoscheme.AddToScheme(scheme)).To(Succeed())
	Expect(c4v1beta1.AddToScheme(scheme)).To(Succeed())
	k8s, err = client.New(cfg, client.Options{Scheme: scheme})
	Expect(err).NotTo(HaveOccurred())

	By("checking the operator is running")
	Eventually(func(g Gomega) {
		var d appsv1.Deployment
		g.Expect(k8s.Get(ctx, types.NamespacedName{
			Namespace: "thopus-system", Name: "thopus-controller-manager",
		}, &d)).To(Succeed())
		g.Expect(d.Status.AvailableReplicas).To(BeEquivalentTo(1))
	}).WithTimeout(2 * time.Minute).Should(Succeed())

	By("forwarding a local port to Gitea")
	port := freePort()
	forward = exec.Command("kubectl", "--context", kubeCtx, "-n", "gitea",
		"port-forward", "svc/gitea", fmt.Sprintf("%d:3000", port))
	Expect(forward.Start()).To(Succeed())
	giteaURL = fmt.Sprintf("http://127.0.0.1:%d", port)
	Eventually(func() error {
		resp, err := http.Get(giteaURL + "/api/healthz")
		if err == nil {
			_ = resp.Body.Close()
		}
		return err
	}).WithTimeout(30 * time.Second).Should(Succeed())

	var secret corev1.Secret
	Expect(k8s.Get(ctx, types.NamespacedName{Namespace: apps, Name: "gitea-credentials"}, &secret)).To(Succeed())
	giteaToken = string(secret.Data["token"])
})

var _ = AfterSuite(func() {
	if forward != nil && forward.Process != nil {
		_ = forward.Process.Kill()
	}
	cancel()
})

func freePort() int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	Expect(err).NotTo(HaveOccurred())
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port
}
