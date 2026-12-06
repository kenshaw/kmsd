# D3. The target is a container on Kubernetes

Status: Decided.

The maintainers named the deployment: a container image that runs on
Kubernetes. That decides what the port keeps from vlmcsd and what it drops
(D8), how it is configured (D10), how it reports its health (D11) and how the
image is built (D12).

A feature of vlmcsd that exists only for a host without a supervisor is not
ported.
