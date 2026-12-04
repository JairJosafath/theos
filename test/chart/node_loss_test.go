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

package chart

import (
	"reflect"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// What one node's loss costs (#124): ui.replicas spreads the UI over nodes
// with a PodDisruptionBudget, refused with oidc sign-in, whose sessions live
// in a pod's memory; gitea.database moves Gitea's database off its volume to
// a server whose password the pod reads from a Secret, while Gitea stays one
// pod; runners.<label>.replicas runs more of a shared runner.
const (
	giteaDeploymentKey = "Deployment/gitea/gitea"
	uiDeploymentKey    = "Deployment/" + releaseNS + "/" + uiName
	uiPDBKey           = "PodDisruptionBudget/" + releaseNS + "/" + uiName
	giteaDBPassword    = "GITEA__database__PASSWD"
)

func deployment(t *testing.T, objs map[string]runtime.Object, key string) *appsv1.Deployment {
	t.Helper()
	d, ok := objs[key].(*appsv1.Deployment)
	if !ok {
		t.Fatalf("the chart renders no %s", key)
	}
	return d
}

// containerEnv is the env entry name of every container and init container
// of d, by container, or nil where it has none.
func containerEnv(d *appsv1.Deployment, name string) map[string]*corev1.EnvVar {
	out := map[string]*corev1.EnvVar{}
	spec := d.Spec.Template.Spec
	for _, c := range append(append([]corev1.Container{}, spec.InitContainers...), spec.Containers...) {
		out[c.Name] = nil
		for i := range c.Env {
			if c.Env[i].Name == name {
				out[c.Name] = &c.Env[i]
			}
		}
	}
	return out
}

func TestNodeLossDefaultsAreOnePodEach124(t *testing.T) {
	objs := objects(t, mustRender(t, helmBinary(t), "gitea.projects={"+project+"}"))
	ui := deployment(t, objs, uiDeploymentKey)
	if *ui.Spec.Replicas != 1 || ui.Spec.Template.Spec.Affinity != nil {
		t.Errorf("the UI has %d replicas and affinity %v; want 1 and none", *ui.Spec.Replicas, ui.Spec.Template.Spec.Affinity)
	}
	if _, ok := objs[uiPDBKey]; ok {
		t.Errorf("one UI pod has a PodDisruptionBudget %s, which would block every drain", uiPDBKey)
	}
	env := giteaEnv(t, objs)
	if env["GITEA__database__DB_TYPE"] != "sqlite3" || env["GITEA__database__PATH"] != "/var/lib/gitea/data/gitea.db" ||
		env["GITEA__database__SQLITE_JOURNAL_MODE"] != "WAL" {
		t.Errorf("Gitea's database settings are %v; want SQLite in WAL mode on the volume", env)
	}
	if _, ok := env["GITEA__database__HOST"]; ok {
		t.Errorf("SQLite Gitea has a database host %q", env["GITEA__database__HOST"])
	}
	for c, e := range containerEnv(deployment(t, objs, giteaDeploymentKey), giteaDBPassword) {
		if e != nil {
			t.Errorf("Gitea's container %s has %s with SQLite", c, giteaDBPassword)
		}
	}
}

func TestUIReplicasSpreadOverNodes124(t *testing.T) {
	objs := objects(t, mustRender(t, helmBinary(t), "ui.replicas=3"))
	ui := deployment(t, objs, uiDeploymentKey)
	if *ui.Spec.Replicas != 3 {
		t.Errorf("ui.replicas=3 renders %d replicas", *ui.Spec.Replicas)
	}
	labels := ui.Spec.Template.Labels
	aff := ui.Spec.Template.Spec.Affinity
	if aff == nil || aff.PodAntiAffinity == nil ||
		len(aff.PodAntiAffinity.PreferredDuringSchedulingIgnoredDuringExecution) != 1 {
		t.Fatalf("three UI pods have affinity %v; want one preferred anti-affinity term", aff)
	}
	term := aff.PodAntiAffinity.PreferredDuringSchedulingIgnoredDuringExecution[0].PodAffinityTerm
	if term.TopologyKey != corev1.LabelHostname {
		t.Errorf("the UI's anti-affinity spreads over %q, want %s", term.TopologyKey, corev1.LabelHostname)
	}
	for k, v := range term.LabelSelector.MatchLabels {
		if labels[k] != v {
			t.Errorf("the UI's anti-affinity selects %s=%s, which its pods don't carry (%v)", k, v, labels)
		}
	}
	pdb, ok := objs[uiPDBKey].(*policyv1.PodDisruptionBudget)
	if !ok {
		t.Fatalf("three UI pods render no %s", uiPDBKey)
	}
	if pdb.Spec.MinAvailable == nil || pdb.Spec.MinAvailable.IntValue() != 1 {
		t.Errorf("the UI's PodDisruptionBudget keeps %v available, want 1", pdb.Spec.MinAvailable)
	}
	if !reflect.DeepEqual(pdb.Spec.Selector.MatchLabels, ui.Spec.Selector.MatchLabels) {
		t.Errorf("the UI's PodDisruptionBudget selects %v, its Deployment %v",
			pdb.Spec.Selector.MatchLabels, ui.Spec.Selector.MatchLabels)
	}
}

func TestGiteaDatabaseServer124(t *testing.T) {
	for _, typ := range []string{"postgres", "mysql"} {
		objs := objects(t, mustRender(t, helmBinary(t), "gitea.projects={"+project+"}",
			"gitea.database.type="+typ, "gitea.database.host=db.example.com:5432",
			"gitea.database.existingSecret=gitea-db", "gitea.database.sslMode=require"))
		env := giteaEnv(t, objs)
		want := map[string]string{
			"GITEA__database__DB_TYPE":  typ,
			"GITEA__database__HOST":     "db.example.com:5432",
			"GITEA__database__NAME":     "gitea",
			"GITEA__database__USER":     "gitea",
			"GITEA__database__SSL_MODE": "require",
		}
		for k, v := range want {
			if env[k] != v {
				t.Errorf("%s: %s = %q, want %q", typ, k, env[k], v)
			}
		}
		for _, k := range []string{"GITEA__database__PATH", "GITEA__database__SQLITE_JOURNAL_MODE", giteaDBPassword} {
			if v, ok := env[k]; ok {
				t.Errorf("%s: ConfigMap gitea-env has %s = %q", typ, k, v)
			}
		}
		gitea := deployment(t, objs, giteaDeploymentKey)
		for _, c := range []string{"setup", "gitea"} {
			e := containerEnv(gitea, giteaDBPassword)[c]
			if e == nil || e.Value != "" || e.ValueFrom == nil || e.ValueFrom.SecretKeyRef == nil ||
				e.ValueFrom.SecretKeyRef.Name != "gitea-db" || e.ValueFrom.SecretKeyRef.Key != "password" {
				t.Errorf("%s: container %s's %s is %+v; want it from Secret gitea-db, key password", typ, c, giteaDBPassword, e)
			}
		}
		if e := containerEnv(gitea, giteaDBPassword)["credentials"]; e != nil {
			t.Errorf("%s: the credentials container gets the database password", typ)
		}
		// The repositories stay on the ReadWriteOnce volume: still one pod.
		if *gitea.Spec.Replicas != 1 || gitea.Spec.Strategy.Type != appsv1.RecreateDeploymentStrategyType {
			t.Errorf("%s: Gitea has %d replicas, strategy %s; want 1, Recreate",
				typ, *gitea.Spec.Replicas, gitea.Spec.Strategy.Type)
		}
	}
}

func TestGiteaConfigStillOverridesTheDatabase124(t *testing.T) {
	objs := objects(t, mustRender(t, helmBinary(t), "gitea.projects={"+project+"}",
		"gitea.config.GITEA__database__SQLITE_JOURNAL_MODE=DELETE"))
	if got := giteaEnv(t, objs)["GITEA__database__SQLITE_JOURNAL_MODE"]; got != "DELETE" {
		t.Errorf("gitea.config sets the journal mode to DELETE; the chart renders %q", got)
	}
}

func TestSharedRunnerReplicas124(t *testing.T) {
	objs := objects(t, mustRender(t, helmBinary(t), "gitea.projects={"+project+"}", "runners.go.replicas=2"))
	if got := *deployment(t, objs, "Deployment/gitea/gitea-runner-go").Spec.Replicas; got != 2 {
		t.Errorf("runners.go.replicas=2 renders %d replicas", got)
	}
}

func TestNodeLossSettingsRefuseWhatCannotWork124(t *testing.T) {
	helm := helmBinary(t)
	oidc := []string{"ui.actions.enabled=true", "ui.auth.oidc.issuerURL=https://dex.example.com",
		"ui.auth.oidc.clientID=thopus-ui", "ui.auth.oidc.existingSecret=thopus-ui-oidc"}
	pg := []string{"gitea.database.type=postgres", "gitea.database.host=db:5432", "gitea.database.existingSecret=gitea-db"}
	for _, c := range []struct {
		sets []string
		want string
	}{
		{append([]string{"ui.replicas=2"}, oidc...), "ui.replicas above 1 needs ui.auth without oidc"},
		{[]string{"ui.replicas=-1"}, "ui.replicas"},
		{[]string{"gitea.database.type=sqlite"}, "gitea.database.type"},
		{pg[:2], "gitea.database.existingSecret is required"},
		{[]string{pg[0], pg[2]}, "gitea.database.host is required"},
		{append(append([]string{}, pg...), "gitea.database.sslMode=prefer"), "gitea.database.sslMode"},
	} {
		out, err := renderChat(helm, append([]string{"gitea.projects={" + project + "}"}, c.sets...)...)
		if err == nil {
			t.Errorf("helm template --set %v renders; the chart must refuse it", c.sets)
			continue
		}
		if !strings.Contains(string(out), c.want) {
			t.Errorf("helm template --set %v fails with %q, want it to name %s", c.sets, out, c.want)
		}
	}
}
