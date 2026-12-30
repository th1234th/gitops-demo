# GitOps Demo

A dedicated GitOps folder demonstrating a complete CI/CD workflow with:

- GitHub Actions for CI
- Docker image build and registry push
- Argo CD GitOps deployment
- Kubernetes deployment on Minikube/EKS
- Ingress with NGINX + TLS
- Observability with Prometheus, Grafana, and Loki
- Auto rollback using Argo Rollouts

## Layout

- `app.py` - sample Flask app
- `Dockerfile` - build container image
- `requirements.txt` - Python dependencies
- `chart/` - Helm chart for the application and Argo Rollouts
- `k8s/` - Argo CD application and observability manifests
- `webhook-demo/` - admission webhook demo server, image published to GHCR and Docker Hub (see `webhook-demo/README.md`)

## Quick start

1. Install Minikube, kubectl, Helm, Argo CD, and an NGINX ingress controller.
2. Configure Docker Hub secrets in GitHub Actions:
   - `DOCKER_USERNAME`
   - `DOCKER_PASSWORD`
3. Push this repository to GitHub.
4. Enable Argo CD to track `gitops-demo/chart` and deploy the Helm release.
5. Use GitHub Actions to build and publish both `latest` and a short SHA-tagged image.

## Argo CD bootstrap

Use the repository helper to install Argo CD and apply the local Argo CD app manifest:

```bash
chmod +x scripts/setup-argocd.sh
./scripts/setup-argocd.sh
```

If you want to skip Argo CD Image Updater installation, use:

```bash
./scripts/setup-argocd.sh --skip-image-updater
```

## Access Argo CD UI

Once Argo CD is installed and the `argocd-server` service is running, launch a local port-forward to access the UI:

```bash
chmod +x scripts/argocd-port-forward.sh
./scripts/argocd-port-forward.sh
```

Then open:

```text
https://localhost:8080
```

## Local TLS setup

To create and install a self-signed certificate for `ci-cd.local`, run:

```bash
chmod +x scripts/setup-tls.sh
./scripts/setup-tls.sh
```

To apply the preconfigured ingress and resolve the host mapping automatically, run:

```bash
chmod +x scripts/setup-ingress.sh
./scripts/setup-ingress.sh
```

If you want the script to update `/etc/hosts` directly, run it with `sudo`:

```bash
sudo ./scripts/setup-ingress.sh --apply-hosts
```

## Observability

This repo now includes full app observability with Prometheus, Grafana, Loki, and Promtail.

- `app.py` exposes `/metrics` for Prometheus scraping.
- `k8s/prometheus.yaml` scrapes the app on `/metrics`, cluster node metrics from `node-exporter`, and Kubernetes API object metrics from `kube-state-metrics`.
- `k8s/grafana.yaml` is configured to provision Prometheus and Loki datasources.
- `k8s/grafana-provisioning.yaml` provides datasource and dashboard configuration, including kube-state-metrics workload and namespace panels.
- `k8s/promtail.yaml` installs Promtail to ship container logs into Loki.
- `k8s/node-exporter.yaml` deploys a cluster-wide node exporter daemonset for host metrics.
- `k8s/kube-state-metrics.yaml` provides Kubernetes API object metrics for Prometheus.

After deployment, Grafana is available at `http://<grafana-ip>:3000` and should automatically include the Prometheus and Loki datasources.

## Admission control

Seven admission controls, all enforced only in namespaces labelled `admission.webhook-demo/enforce=true`,
except the original pod security defaults:

| # | Control | Type | Source |
|---|---|---|---|
| 1 | Deny untagged or `:latest` images | Validating webhook | `gh-deploy-admission-webhook.yaml` |
| 2 | Deny privileged containers, `hostNetwork`/`hostPID`/`hostIPC`, `hostPath` | Validating webhook | `gh-deploy-admission-webhook.yaml` |
| 3 | Require CPU and memory limits | Validating webhook | `gh-deploy-admission-webhook.yaml` |
| 4 | Add default pod labels | Mutating webhook | `gh-deploy-admission-webhook.yaml` |
| 5 | Deployments need an `app` label and at most 5 replicas | ValidatingAdmissionPolicy (CEL) | `k8s/admission/validating-admission-policy.yaml` |
| 6 | Pod Security Admission `restricted` (enforced in `webhook-demo`, warn/audit in `admission-demo`) | Built-in | namespace labels |
| 7 | Minimum requests and namespace quota | Built-in LimitRange / ResourceQuota | `k8s/admission/limits.yaml` |

Deploy (Kubernetes 1.30+ for the ValidatingAdmissionPolicy):

```bash
# Fill in the TLS secret and every caBundle first (see generate-ca.sh)
kubectl apply -f gh-deploy-admission-webhook.yaml
kubectl apply -f k8s/admission/namespace.yaml -f k8s/admission/validating-admission-policy.yaml -f k8s/admission/limits.yaml

kubectl apply -f k8s/admission/examples/good-pod.yaml      # allowed, labelled
kubectl apply -f k8s/admission/examples/bad-pod.yaml       # denied by webhook
kubectl apply -f k8s/admission/examples/bad-deployment.yaml # denied by CEL policy
kubectl apply -f k8s/admission/examples/under-min-pod.yaml # denied by LimitRange
```

Only the first denial is reported when several controls reject the same object.

## Notes

- Replace `YOUR_DOCKERHUB_USERNAME` and repository URL placeholders before production.
- TLS is configured with a placeholder secret. Create or install a valid certificate for `ci-cd.local`.
