package main

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	admission "k8s.io/api/admission/v1beta1"
	corev1 "k8s.io/api/core/v1"
)

const defaultPodLabelsEnv = "DEFAULT_POD_LABELS"

var defaultPodLabels = parseLabels(envOr(defaultPodLabelsEnv, "admission.webhook-demo/mutated=true"))

func envOr(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

// parseLabels parses "k1=v1,k2=v2"; malformed entries are skipped.
func parseLabels(s string) map[string]string {
	labels := map[string]string{}
	for _, kv := range strings.Split(s, ",") {
		parts := strings.SplitN(strings.TrimSpace(kv), "=", 2)
		if len(parts) == 2 && parts[0] != "" {
			labels[parts[0]] = parts[1]
		}
	}
	return labels
}

func decodePod(req *admission.AdmissionRequest) (*corev1.Pod, error) {
	if req.Resource != podResource {
		return nil, nil
	}
	pod := corev1.Pod{}
	if _, _, err := universalDeserializer.Decode(req.Object.Raw, nil, &pod); err != nil {
		return nil, fmt.Errorf("could not deserialize pod object: %v", err)
	}
	return &pod, nil
}

func allContainers(pod *corev1.Pod) []corev1.Container {
	return append(append([]corev1.Container{}, pod.Spec.InitContainers...), pod.Spec.Containers...)
}

func denyIf(violations []string) error {
	if len(violations) == 0 {
		return nil
	}
	return errors.New(strings.Join(violations, "; "))
}

// escapeJSONPointer escapes a map key for use in a JSON patch path (RFC 6901).
func escapeJSONPointer(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}

// addDefaultLabels adds the configured labels to pods that don't already set them.
func addDefaultLabels(req *admission.AdmissionRequest) ([]patchOperation, error) {
	pod, err := decodePod(req)
	if pod == nil || err != nil {
		return nil, err
	}
	if len(pod.Labels) == 0 {
		if len(defaultPodLabels) == 0 {
			return nil, nil
		}
		return []patchOperation{{Op: "add", Path: "/metadata/labels", Value: defaultPodLabels}}, nil
	}

	keys := make([]string, 0, len(defaultPodLabels))
	for k := range defaultPodLabels {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var patches []patchOperation
	for _, k := range keys {
		if _, exists := pod.Labels[k]; !exists {
			patches = append(patches, patchOperation{
				Op:    "add",
				Path:  "/metadata/labels/" + escapeJSONPointer(k),
				Value: defaultPodLabels[k],
			})
		}
	}
	return patches, nil
}

// imageTag returns the tag of an image reference, or "" if it has none.
func imageTag(image string) string {
	name := image[strings.LastIndex(image, "/")+1:]
	if i := strings.LastIndex(name, ":"); i >= 0 {
		return name[i+1:]
	}
	return ""
}

// validateImages denies images that are untagged or use ":latest". Digests are always allowed.
func validateImages(req *admission.AdmissionRequest) ([]patchOperation, error) {
	pod, err := decodePod(req)
	if pod == nil || err != nil {
		return nil, err
	}
	var violations []string
	for _, c := range allContainers(pod) {
		if strings.Contains(c.Image, "@") {
			continue
		}
		switch imageTag(c.Image) {
		case "":
			violations = append(violations, fmt.Sprintf("container %q: image %q has no tag", c.Name, c.Image))
		case "latest":
			violations = append(violations, fmt.Sprintf("container %q: image %q uses the latest tag", c.Name, c.Image))
		}
	}
	return nil, denyIf(violations)
}

// validatePrivileged denies privileged containers, host namespaces and hostPath volumes.
func validatePrivileged(req *admission.AdmissionRequest) ([]patchOperation, error) {
	pod, err := decodePod(req)
	if pod == nil || err != nil {
		return nil, err
	}
	var violations []string
	if pod.Spec.HostNetwork {
		violations = append(violations, "hostNetwork is not allowed")
	}
	if pod.Spec.HostPID {
		violations = append(violations, "hostPID is not allowed")
	}
	if pod.Spec.HostIPC {
		violations = append(violations, "hostIPC is not allowed")
	}
	for _, v := range pod.Spec.Volumes {
		if v.HostPath != nil {
			violations = append(violations, fmt.Sprintf("volume %q: hostPath is not allowed", v.Name))
		}
	}
	for _, c := range allContainers(pod) {
		if sc := c.SecurityContext; sc != nil && sc.Privileged != nil && *sc.Privileged {
			violations = append(violations, fmt.Sprintf("container %q: privileged is not allowed", c.Name))
		}
	}
	return nil, denyIf(violations)
}

// validateResources requires CPU and memory limits on every container.
func validateResources(req *admission.AdmissionRequest) ([]patchOperation, error) {
	pod, err := decodePod(req)
	if pod == nil || err != nil {
		return nil, err
	}
	var violations []string
	for _, c := range allContainers(pod) {
		for _, r := range []corev1.ResourceName{corev1.ResourceCPU, corev1.ResourceMemory} {
			if _, ok := c.Resources.Limits[r]; !ok {
				violations = append(violations, fmt.Sprintf("container %q: %s limit is required", c.Name, r))
			}
		}
	}
	return nil, denyIf(violations)
}
