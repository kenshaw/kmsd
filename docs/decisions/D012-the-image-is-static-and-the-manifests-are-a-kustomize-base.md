# D12. The image is static, and the manifests are a Kustomize base

Status: Decided.

The image:

- The binary builds with `CGO_ENABLED=0`, so it is static.
- The base image is `gcr.io/distroless/static:nonroot`.
- The process runs as a user that is not root, with a read only root file
  system, every capability dropped and the `RuntimeDefault` seccomp profile.
  Port 1688 is above 1024, so binding it needs no capability.
- `deploy/Containerfile` builds it.
- It holds both binaries. `kmsd` is the entry point, and `kmsc` is there to
  test a server from inside the cluster. This answers open question O6.
- Its name is `docker.io/kenshaw/kmsd`. CI builds it for `linux/amd64` and
  `linux/arm64`, and publishes it on each push to the default branch, on each
  version tag, and once a week so that the base image stays current. This
  answers open question O5.

The manifests are a Kustomize base in `deploy/`:

- A Deployment with two replicas, resource requests and limits, a topology
  spread over nodes, and `automountServiceAccountToken` set to false.
- A PodDisruptionBudget.
- A Service of type ClusterIP for TCP 1688.
- A NetworkPolicy that admits the KMS port and the operations port only.

An overlay adds a Service of type LoadBalancer. It sets
`externalTrafficPolicy` to `Local`, so that kmsd sees the address of the
client, which the protection against public addresses reads.

A client finds a KMS server through the DNS SRV record `_vlmcs._tcp` in its
own domain. That record lives in the DNS that the clients use, which is
usually not the DNS of the cluster. The deployment guide says how to publish
it, by hand or with external-dns.

Do not expose port 1688 to the internet. KMS has no authentication.
