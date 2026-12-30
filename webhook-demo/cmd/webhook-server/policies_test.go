package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	admission "k8s.io/api/admission/v1beta1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

func podRequest(t *testing.T, pod corev1.Pod) *admission.AdmissionRequest {
	t.Helper()
	pod.TypeMeta = metav1.TypeMeta{APIVersion: "v1", Kind: "Pod"}
	raw, err := json.Marshal(pod)
	if err != nil {
		t.Fatal(err)
	}
	return &admission.AdmissionRequest{Resource: podResource, Object: runtime.RawExtension{Raw: raw}}
}

func limits(cpu, mem string) corev1.ResourceRequirements {
	l := corev1.ResourceList{}
	if cpu != "" {
		l[corev1.ResourceCPU] = resource.MustParse(cpu)
	}
	if mem != "" {
		l[corev1.ResourceMemory] = resource.MustParse(mem)
	}
	return corev1.ResourceRequirements{Limits: l}
}

func assertDenied(t *testing.T, err error, wants ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected denial containing %q, got allowed", wants)
	}
	for _, w := range wants {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("denial %q does not contain %q", err, w)
		}
	}
}

func TestValidateImages(t *testing.T) {
	allowed := []string{"nginx:1.27", "localhost:5000/app:v1", "ghcr.io/o/app@sha256:abc"}
	for _, img := range allowed {
		pod := corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "c", Image: img}}}}
		if _, err := validateImages(podRequest(t, pod)); err != nil {
			t.Errorf("%s: unexpected denial: %v", img, err)
		}
	}

	pod := corev1.Pod{Spec: corev1.PodSpec{
		InitContainers: []corev1.Container{{Name: "init", Image: "localhost:5000/app"}},
		Containers:     []corev1.Container{{Name: "app", Image: "nginx:latest"}},
	}}
	_, err := validateImages(podRequest(t, pod))
	assertDenied(t, err, `"init": image "localhost:5000/app" has no tag`, `"app": image "nginx:latest" uses the latest tag`)
}

func TestValidatePrivileged(t *testing.T) {
	ok := corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "c", Image: "x:1"}}}}
	if _, err := validatePrivileged(podRequest(t, ok)); err != nil {
		t.Fatalf("unexpected denial: %v", err)
	}

	privileged := true
	bad := corev1.Pod{Spec: corev1.PodSpec{
		HostNetwork: true,
		HostPID:     true,
		HostIPC:     true,
		Volumes:     []corev1.Volume{{Name: "root", VolumeSource: corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: "/"}}}},
		Containers:  []corev1.Container{{Name: "c", Image: "x:1", SecurityContext: &corev1.SecurityContext{Privileged: &privileged}}},
	}}
	_, err := validatePrivileged(podRequest(t, bad))
	assertDenied(t, err, "hostNetwork", "hostPID", "hostIPC", `volume "root": hostPath`, `container "c": privileged`)
}

func TestValidateResources(t *testing.T) {
	ok := corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "c", Image: "x:1", Resources: limits("100m", "64Mi")}}}}
	if _, err := validateResources(podRequest(t, ok)); err != nil {
		t.Fatalf("unexpected denial: %v", err)
	}

	bad := corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{
		{Name: "a", Image: "x:1", Resources: limits("100m", "")},
		{Name: "b", Image: "x:1"},
	}}}
	_, err := validateResources(podRequest(t, bad))
	assertDenied(t, err, `"a": memory limit`, `"b": cpu limit`, `"b": memory limit`)
	if strings.Contains(err.Error(), `"a": cpu`) {
		t.Errorf("container a has a cpu limit, got %v", err)
	}
}

func TestAddDefaultLabels(t *testing.T) {
	defaultPodLabels = map[string]string{"team": "demo", "example.com/owner": "me"}
	t.Cleanup(func() { defaultPodLabels = parseLabels("admission.webhook-demo/mutated=true") })

	patches, err := addDefaultLabels(podRequest(t, corev1.Pod{}))
	if err != nil || len(patches) != 1 || patches[0].Path != "/metadata/labels" {
		t.Fatalf("unlabeled pod: got %+v, %v", patches, err)
	}

	pod := corev1.Pod{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"team": "keep"}}}
	patches, err = addDefaultLabels(podRequest(t, pod))
	if err != nil || len(patches) != 1 {
		t.Fatalf("labeled pod: got %+v, %v", patches, err)
	}
	if patches[0].Path != "/metadata/labels/example.com~1owner" || patches[0].Value != "me" {
		t.Errorf("unexpected patch %+v", patches[0])
	}
}

func TestParseLabels(t *testing.T) {
	got := parseLabels(" a=1, b=x=y ,bad,=v,")
	if len(got) != 2 || got["a"] != "1" || got["b"] != "x=y" {
		t.Errorf("got %v", got)
	}
}

func TestNonPodIsAllowed(t *testing.T) {
	req := &admission.AdmissionRequest{Resource: metav1.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}}
	for _, f := range []admitFunc{validateImages, validatePrivileged, validateResources, addDefaultLabels} {
		if p, err := f(req); p != nil || err != nil {
			t.Errorf("expected pass-through, got %v, %v", p, err)
		}
	}
}

func TestValidatingResponseHasNoPatch(t *testing.T) {
	review := admission.AdmissionReview{
		TypeMeta: metav1.TypeMeta{APIVersion: "admission.k8s.io/v1", Kind: "AdmissionReview"},
		Request:  podRequest(t, corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "c", Image: "x:1"}}}}),
	}
	body, _ := json.Marshal(review)
	r := httptest.NewRequest(http.MethodPost, "/validate-images", bytes.NewReader(body))
	r.Header.Set("Content-Type", jsonContentType)
	w := httptest.NewRecorder()
	admitFuncHandler(validateImages).ServeHTTP(w, r)

	var resp admission.AdmissionReview
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("bad response %q: %v", w.Body.String(), err)
	}
	if !resp.Response.Allowed || resp.Response.Patch != nil || resp.Response.PatchType != nil {
		t.Errorf("expected allowed without patch, got %+v", resp.Response)
	}
	if resp.APIVersion != "admission.k8s.io/v1" || resp.Kind != "AdmissionReview" {
		t.Errorf("response must echo request TypeMeta, got %+v", resp.TypeMeta)
	}
}
