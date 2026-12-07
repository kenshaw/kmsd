# Deploy

This guide says how to run kmsd on Kubernetes, and how a Windows or Office
client finds it. D12 holds the decisions behind the image and the manifests.

Use kmsd only for copies that your organization licensed for volume
activation. Do not expose port 1688 to the internet: KMS has no
authentication.

## The image

CI publishes the image `docker.io/kenshaw/kmsd` for `linux/amd64` and
`linux/arm64`:

| Tag | When CI publishes it |
| --- | --- |
| `edge` | on each push to the default branch, and once a week |
| `1.2.3`, `1.2` and `latest` | on the version tag `v1.2.3` |

The image holds two binaries. `/usr/local/bin/kmsd` is the entry point.
`/usr/local/bin/kmsc` is a client that tests a server. The image runs as the
user 65532, which is not root, and needs no capability and no writable file
system.

To run it on one host, with podman or docker:

```bash
podman run -d --name kmsd --read-only --cap-drop ALL -p 1688:1688 -p 9688:9688 docker.io/kenshaw/kmsd:latest
```

## The manifests

`deploy/base` is a Kustomize base. It holds a Deployment of two replicas, a
Service of type ClusterIP for the KMS port and the operations port, a
PodDisruptionBudget, and a NetworkPolicy that admits the two ports and denies
all egress. To apply it to the namespace of your context:

```bash
kubectl apply -k deploy/base
```

The replicas keep no state (D9), so a Service can send a client to any of
them. Each replica answers with the same ePIDs only when the ePIDs are fixed:
set them with `--epid` or the INI file, or set `--randomization-level=0`.
With the default level 1, each replica makes its own random ePIDs at start.

## Expose kmsd to the clients

The clients are usually outside the cluster. `deploy/overlays/loadbalancer`
changes the Service to the type LoadBalancer with `externalTrafficPolicy`
set to `Local`, so that kmsd sees the address of each client:

```bash
kubectl apply -k deploy/overlays/loadbalancer
```

Give the load balancer an address on the network of the clients only.

## Let the clients find kmsd

A Windows client finds a KMS host by the DNS SRV record `_vlmcs._tcp` in its
own domain. That record lives in the DNS that the clients use, which is
usually not the DNS of the cluster. Publish it there, with the address of
the load balancer as the target and 1688 as the port:

```text
_vlmcs._tcp.corp.example.com. 3600 IN SRV 0 0 1688 kms.corp.example.com.
kms.corp.example.com.         3600 IN A   10.0.0.50
```

external-dns can write both records from annotations on the Service. A
client can also name the server itself, with
`slmgr /skms kms.corp.example.com:1688` for Windows.

## Configure kmsd

Each setting is a flag, an environment variable or a key of an INI file in
the format of `vlmcsd.ini`. A flag wins over the variable, and the variable
wins over the INI file (D10, D22). `kmsd --help` lists the flags. The
variable is the name of the flag in upper case, with the prefix `KMSD_` and
an underscore for each hyphen.

In Kubernetes, set the variables in the Deployment, or mount an INI file
from a ConfigMap and name it with `KMSD_INI`:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: kmsd
data:
  vlmcsd.ini: |
    RandomizationLevel = 0
    Windows = 06401-00206-271-392041-03-1033-17763.0000-2652018
    WhiteListingLevel = 1
```

```yaml
# in the container of the Deployment
env:
  - name: KMSD_INI
    value: /etc/kmsd/vlmcsd.ini
volumeMounts:
  - name: config
    mountPath: /etc/kmsd
    readOnly: true
# in the spec of the Pod
volumes:
  - name: config
    configMap:
      name: kmsd
```

kmsd refuses an INI key that it does not know, and a key of vlmcsd that it
drops, such as `PIDFile`. The error names the key and the reason.

## Watch kmsd

The operations port, 9688, serves three paths (D11):

- `/healthz` answers 200 while the process runs. The liveness probe reads
  it.
- `/readyz` answers 200 while kmsd accepts connections, and 503 from the
  start of a shutdown. The readiness probe reads it.
- `/metrics` answers in the Prometheus text format: requests by protocol
  version, product and result, responses by status, binds by transfer
  syntax, and the open, accepted, refused and closed connections.

kmsd logs JSON to standard error. A log line holds the address or the CMID
of a client only at the debug level, which `--verbose` turns on.

On SIGTERM, kmsd fails readiness, stops accepting, and waits up to
`--drain-timeout` for the open connections, 10 seconds by default. The
Deployment gives it 30 seconds.

## Test a server

`kmsc` sends activation requests and checks each response as strictly as
vlmcs does. To test the Service from inside the cluster:

```bash
kubectl run kmsc --rm -it --restart=Never --image=docker.io/kenshaw/kmsd:latest --command -- /usr/local/bin/kmsc -6 kmsd:1688
```
