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
	"os"
	"path/filepath"
	"reflect"
	"testing"

	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
)

// TestAdmissionPoliciesAreConfigs: the chart's admission policies are kept by
// hand beside config/policy's, which envtest runs (#309). Each policy and
// binding there renders in the chart, named after the release, with the same
// spec.
func TestAdmissionPoliciesAreConfigs(t *testing.T) {
	helm := helmBinary(t)
	chart := objects(t, mustRender(t, helm))
	files, err := filepath.Glob(filepath.Join("..", "..", "config", "policy", "*_policy.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no config/policy/*_policy.yaml")
	}
	prefix := release + "-"
	for _, file := range files {
		manifests, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for key, obj := range objects(t, manifests) {
			switch want := obj.(type) {
			case *admissionregistrationv1.ValidatingAdmissionPolicy:
				k := "ValidatingAdmissionPolicy/" + releaseNS + "/" + prefix + want.Name
				got, ok := chart[k].(*admissionregistrationv1.ValidatingAdmissionPolicy)
				if !ok {
					t.Errorf("%s: %s has no copy in the chart (want %s)", file, key, k)
					continue
				}
				if !reflect.DeepEqual(got.Spec, want.Spec) {
					t.Errorf("%s: the chart's %s differs from it:\nchart:  %+v\nconfig: %+v", file, k, got.Spec, want.Spec)
				}
			case *admissionregistrationv1.ValidatingAdmissionPolicyBinding:
				k := "ValidatingAdmissionPolicyBinding/" + releaseNS + "/" + prefix + want.Name
				got, ok := chart[k].(*admissionregistrationv1.ValidatingAdmissionPolicyBinding)
				if !ok {
					t.Errorf("%s: %s has no copy in the chart (want %s)", file, key, k)
					continue
				}
				spec := want.Spec
				spec.PolicyName = prefix + spec.PolicyName
				if !reflect.DeepEqual(got.Spec, spec) {
					t.Errorf("%s: the chart's %s differs from it:\nchart:  %+v\nconfig: %+v", file, k, got.Spec, spec)
				}
			}
		}
	}
}
