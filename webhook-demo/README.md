# Admission webhook demo image

Rebuild of [stackrox/admission-controller-webhook-demo](https://github.com/stackrox/admission-controller-webhook-demo)
from its current source (commit `1981b54`, which added `admission.k8s.io/v1` support).

The upstream Docker Hub image `stackrox/admission-controller-webhook-demo:latest` was pushed in 2019,
before that fix. It returns an `AdmissionReview` without `apiVersion`/`kind`, so it only works with
`admissionReviewVersions: ["v1beta1"]`. This image works with `["v1"]`.

## Published images

The workflow [`.github/workflows/webhook-demo-image.yml`](../.github/workflows/webhook-demo-image.yml)
builds `linux/amd64` and `linux/arm64` images on every push to `main` that touches `webhook-demo/`,
and can also be started manually (**Actions → Webhook demo image → Run workflow**).

| Registry | Image | Tags |
|---|---|---|
| GitHub Container Registry | `ghcr.io/th1234th/admission-controller-webhook-demo` | `latest`, `v1`, `sha-<short>` |
| Docker Hub | `docker.io/<DOCKER_USERNAME>/admission-controller-webhook-demo` | `latest`, `v1`, `sha-<short>` |

Pull requests build the image without pushing it.

Requirements:

- Docker Hub: the repository secrets `DOCKER_USERNAME` and `DOCKER_PASSWORD` (an access token with
  write permission), the same ones used by the GitOps CI workflow.
- GHCR: nothing to configure, the workflow uses `GITHUB_TOKEN`. After the first push, make the package
  public so clusters can pull it without credentials: GitHub profile → **Packages** →
  `admission-controller-webhook-demo` → **Package settings** → **Change visibility** → **Public**.

## Build locally

```bash
cd webhook-demo
docker build -t admission-controller-webhook-demo:dev .
```

## Use in Kubernetes

In the webhook Deployment and MutatingWebhookConfiguration:

```yaml
        image: ghcr.io/th1234th/admission-controller-webhook-demo:v1
...
    admissionReviewVersions: ["v1"]
```

The server listens on `:8443` and reads `tls.crt` and `tls.key` from `/run/secrets/tls`.
The image runs as UID 65532 by default; a pod `securityContext.runAsUser` overrides it.

## Behaviour

| Endpoint | Webhook type | Scope |
|---|---|---|
| `/mutate` | Mutating | All namespaces except `kube-system` and `kube-public` |
| `/mutate-labels` | Mutating | Namespaces labelled `admission.webhook-demo/enforce=true` |
| `/validate-images` | Validating | Namespaces labelled `admission.webhook-demo/enforce=true` |
| `/validate-privileged` | Validating | Namespaces labelled `admission.webhook-demo/enforce=true` |
| `/validate-resources` | Validating | Namespaces labelled `admission.webhook-demo/enforce=true` |
| `/healthz` | Readiness probe | - |

`/mutate`, for pods created outside `kube-system` and `kube-public`:

| Pod spec | Result |
|---|---|
| `runAsNonRoot` not set | Adds `runAsNonRoot` (`true` unless `runAsUser: 0`) and, if unset, `runAsUser: 1234` |
| `runAsNonRoot: true` with `runAsUser: 0` | Rejected |
| Anything else | Allowed unchanged |

The other endpoints, for pods (init containers included):

| Endpoint | Result |
|---|---|
| `/mutate-labels` | Adds the labels from `DEFAULT_POD_LABELS` (`k1=v1,k2=v2`, default `admission.webhook-demo/mutated=true`) that the pod doesn't already set |
| `/validate-images` | Rejects images without a tag or with `:latest`; digests (`@sha256:...`) are allowed |
| `/validate-privileged` | Rejects `privileged: true`, `hostNetwork`, `hostPID`, `hostIPC` and `hostPath` volumes |
| `/validate-resources` | Rejects containers without both a CPU and a memory limit |

Run the tests:

```bash
cd webhook-demo
go test ./...
```

## License

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
