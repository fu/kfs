# kfs demo

A namespace to record kfs in: `das-asoziale-netzwerk`, with a bit of everything
kfs shows.

| kind | what | shows in kfs |
|---|---|---|
| Deployment `das-asoziale-netzwerk` | 1 replica, two containers: `kleinkuenstler` (nginx, serves the page) and `kaenguru` (polls the app, logs every 3 s) | deployments, its ReplicaSet, a pod with a container sub-row, logs of either container |
| StatefulSet `eckkneipe` | 1 replica, redis with a 1 Gi volume claim | the second pod, claims and volumes |
| Services `wenzel-r-r-skowronek`, `bier-und-schnaps-ein-euro-also-jeweils` | ClusterIP and headless | services, linked to their pods (and on to the Deployment) |
| IngressRoute `es-steigt-hier-besser-jmd-aus` | Traefik, `das-asoziale-netzwerk.localhost` | ingressroutes, linked to the service |
| ConfigMaps `elf-freunde-muesst-ihr-sein`, `das-boot-ist-voll--noah-sohn-des-lamech`, `tresen` | mounted, env and envFrom | configmaps, linked to the pods using them |
| Secrets `comandante`, `hauptmann`, `amazonenkoenigin` | env and envFrom | secrets (masked), linked to the pods using them |

## A toy cluster

[k3d](https://k3d.io) is the easiest: it brings Traefik (for the IngressRoute),
a storage provisioner (for the claim) and metrics-server (for CPU/MEM).

```bash
k3d cluster create kfs-demo -p "8080:80@loadbalancer"
kubectl apply -k demo
kfs -n das-asoziale-netzwerk
```

The page is then at http://das-asoziale-netzwerk.localhost:8080. With kind or
minikube, drop `kleinkuenstler-ingressroute.yaml` from `kustomization.yaml`
unless Traefik is installed, and install metrics-server for CPU/MEM.

Flux: point a Kustomization at this folder (`path: ./demo`), and the gitops
section shows it as the app deploying `das-asoziale-netzwerk`.

## Scenes

`demo/scenes.sh` makes the interesting things happen, one at a time
(it refuses to run against anything but a local cluster):

| scene | what kfs shows |
|---|---|
| `rollout`, `back` | a new image: new ReplicaSet, the old one scaled down, "rollout nginx:1.27-alpine → nginx:1.26-alpine" |
| `crash` | the sidecar exits: CrashLoopBackOff, restarts, red on the rail, the exit explained |
| `oom` | the sidecar runs out of memory: "OOMKilled — out of memory, hit its memory limit" |
| `stuck` | a pod that cannot be scheduled: Pending, FailedScheduling, the rollout turns red after a minute |
| `probe` | readiness fails: the pod is not ready, Unhealthy warnings |
| `scale` | 3 pods for 20 s, then 1 |
| `config`, `rotate` | a configmap / a secret changes: "data updated" |
| `kill` | the pod is deleted and replaced |
| `up` | back to the manifests after any scene |
| `down` | delete the namespace |

A recording could go: start kfs, select the Deployment (everything it
touches lights up), `rollout`, `config`, `crash` (watch the rail turn red,
read the change log), `up`, open the sidecar's logs, port-forward the app.
