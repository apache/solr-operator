Solr Operator
=============

The Solr Operator is designed to allow easy deployment Solr Clouds and other Solr Resources to Kubernetes.

Documentation around using the Solr Operator can be found at it's [official site](https://solr.apache.org/operator) or [source repo](https://github.com/apache/solr-operator).

[Tutorials](https://solr.apache.org/operator/resources.html#tutorials) have been provided for both basic and advanced usage of the Solr Operator.

## Upgrade Notes

Before upgrading your Solr Operator to a newer version, **please refer to the [Upgrade Notes](https://solr.apache.org/guide/operator/latest/upgrade-notes/upgrade-notes.html)**.
There may be breaking changes between the version you are running and the version you want to upgrade to.

## Using the Helm Chart

### Installing the Zookeeper Operator

Before installing the Solr Operator, we need to install the [Zookeeper Operator](https://github.com/pravega/zookeeper-operator).
This is because the Solr Operator, in most instances, relies on the Zookeeper Operator to create the Zookeeper clusters that Solr coordinates through.

The Solr Operator helm chart has a conditional dependency on the [official Zookeeper Operator helm chart](https://github.com/pravega/zookeeper-operator/tree/v0.2.15/charts/zookeeper-operator#installing-the-chart),
which is enabled **by default**.

If you wish to manage the installation of the Zookeeper Operator yourself, set:
- `zookeeper-operator.install: false`
- `zookeeper-operator.use: true`

If you do not wish to use the Zookeeper Operator, set:
- `zookeeper-operator.install: false`
- `zookeeper-operator.use: false`


### Monitoring the Solr Operator

The Solr Operator serves Prometheus metrics about itself and the resources it manages on the `metrics` (8080) port of its pods, under `/metrics`. By default the pods carry `prometheus.io/*` scrape annotations, controlled by `prometheus.scrapeAnnotations.enable`. Set `prometheus.podMonitor.enable` to `true` to create a PodMonitor for a Prometheus run by the [Prometheus Operator](https://github.com/prometheus-operator/prometheus-operator), with the labels its `podMonitorSelector` looks for:

```bash
helm install solr-operator apache-solr/solr-operator --set prometheus.podMonitor.enable=true --set prometheus.podMonitor.labels.release=mon
```

See the [Solr Operator Metrics documentation](https://solr.apache.org/guide/operator/latest/getting-started/operator-metrics.html) for the metrics that are exposed.


### Installing the Chart

The Solr Operator Helm chart is published as an OCI artifact to the GitHub Container Registry, and the Helm repository at `https://solr.apache.org/charts` lists the same chart.
Both are supported, see [Where the Helm charts are published](https://solr.apache.org/guide/operator/latest/upgrade-notes/upgrade-notes.html#where-the-helm-charts-are-published).
The charts are signed, and can be verified when installing, see [Verifying the Helm charts](https://solr.apache.org/guide/operator/latest/upgrade-notes/upgrade-notes.html#verifying-the-helm-charts).

Install the CRDs first. Helm does not install the `ZookeeperCluster` CRD, so this step is required whichever chart source you use:

```bash
kubectl create -f https://solr.apache.org/operator/downloads/crds/v0.11.0-prerelease/all-with-dependencies.yaml
```

#### OCI Charts

No repository needs to be added, and no credentials are required.

```bash
helm install solr-operator oci://ghcr.io/apache/solr-operator/helm/solr-operator --version 0.11.0-prerelease
```

#### Charts Repo

This requires Helm 3.8 or later.

```bash
helm repo add apache-solr https://solr.apache.org/charts
helm install solr-operator apache-solr/solr-operator --version 0.11.0-prerelease
```

The command deploys the solr-operator on the Kubernetes cluster with the default configuration.
The [configuration](#chart-values) section lists the parameters that can be configured during installation.

_Note that the Helm chart version does not contain a `v` prefix, which the downloads version does. The Helm chart version is the only part of the Solr Operator release that does not use the `v` prefix._

### Upgrading the Solr Operator

If you are upgrading your Solr Operator deployment, you should always use a specific version of the chart and pre-install the Solr CRDS.

Upgrade the CRDs first. Helm does not update CRDs that are already installed, so this step is required whichever chart source you use:

```bash
kubectl replace -f https://solr.apache.org/operator/downloads/crds/v0.11.0-prerelease/all-with-dependencies.yaml
```

Then upgrade the chart.

#### OCI Charts

```bash
helm upgrade solr-operator oci://ghcr.io/apache/solr-operator/helm/solr-operator --version 0.11.0-prerelease
```

#### Charts Repo

```bash
helm repo update
helm upgrade solr-operator apache-solr/solr-operator --version 0.11.0-prerelease
```

#### Namespaces

If you want to specify the namespace for the installation, use the `--namespace` flag.
All resources will be deployed to the given namespace.

```bash
helm install solr-operator oci://ghcr.io/apache/solr-operator/helm/solr-operator --version 0.11.0-prerelease --namespace solr
```

If you want to only watch that namespace, or others, then you will have to provide the `watchNamespaces` option.

```bash
# Watch the namespace where the operator is deployed to (just pass the boolean true)
helm install solr-operator oci://ghcr.io/apache/solr-operator/helm/solr-operator --version 0.11.0-prerelease --namespace solr --set watchNamespaces=true

# Watch a single namespace different than the one being deployed to
helm install solr-operator oci://ghcr.io/apache/solr-operator/helm/solr-operator --version 0.11.0-prerelease --namespace solr --set watchNamespaces=other

# Watch multiple namespaces (commas must be escaped in the set string)
helm install solr-operator oci://ghcr.io/apache/solr-operator/helm/solr-operator --version 0.11.0-prerelease --namespace solr --set watchNamespaces="team1\,team2\,team3"
```

Note: Passing `false` or `""` to the `watchNamespaces` variable will both result in the operator watchting all namespaces in the Kube cluster.

### Managing CRDs

Helm 3 automatically installs the Solr CRDs in the /crds directory, so no further action is needed when first installing the Operator.

If you have solr operator installations in multiple namespaces that are managed separately, you will likely want to skip installing CRDs when installing the chart.
This can be done with the `--skip-crds` helm option.

#### OCI Charts

```bash
helm install solr-operator oci://ghcr.io/apache/solr-operator/helm/solr-operator --version 0.11.0-prerelease --skip-crds --namespace solr
```

#### Charts Repo

```bash
helm install solr-operator apache-solr/solr-operator --version 0.11.0-prerelease --skip-crds --namespace solr
```

**Helm will not upgrade CRDs once they have been installed.
Therefore, if you are upgrading from a previous Solr Operator version, be sure to install the most recent CRDs first.**

You can update the released Solr CRDs with the following URL:
```bash
kubectl replace -f "https://solr.apache.org/operator/downloads/crds/<version>/<name>.yaml"
```

Examples:
- `https://solr.apache.org/operator/downloads/crds/v0.3.0/all.yaml`  
  Includes all Solr CRDs in the `v0.3.0` release
- `https://solr.apache.org/operator/downloads/crds/v0.2.7/all-with-dependencies.yaml`  
  Includes all Solr CRDs and dependency CRDs in the `v0.2.7` release
- `https://solr.apache.org/operator/downloads/crds/v0.2.8/solrclouds.yaml`  
  Just the SolrCloud CRD in the `v0.2.8` release

#### The ZookeeperCluster CRD

If you use the provided Zookeeper Cluster in the SolrCloud Spec, it is important to make sure you have the correct `ZookeeperCluster` CRD installed as well.

The Zookeeper Operator Helm chart includes its CRDs when installing, however the way the CRDs are managed can be considered risky.
If we let the Zookeeper Operator Helm chart manage the Zookeeper CRDs, then users could see outages when [uninstalling the chart](#uninstalling-the-chart).
Therefore, by default, we tell the Zookeeper Operator to not install the Zookeeper CRDs.
You can override this, assuming the risks, by setting `zookeeper-operator.crd.create: true`.

For manual installation of the ZookeeperCluster CRD, you can find the file in the [zookeeper-operator repo](https://github.com/pravega/zookeeper-operator/blob/master/deploy/crds/zookeeper.pravega.io_zookeeperclusters_crd.yaml), for the correct release,
or use the convenience download locations provided below.
The Solr CRD releases have bundled the ZookeeperCluster CRD required in each version.

```bash
# Install all Solr CRDs as well as the dependency CRDS (ZookeeperCluster) for the given version of the Solr Operator
kubectl create -f "https://solr.apache.org/operator/downloads/crds/<solr operator version>/all-with-dependencies.yaml"

# Install *just* the ZookeeperCluster CRD used in the given version of the Solr Operator
kubectl create -f "https://solr.apache.org/operator/downloads/crds/<solr operator version>/zookeeperclusters.yaml"
```

Examples:
- `https://solr.apache.org/operator/downloads/crds/v0.3.0/all-with-dependencies.yaml`  
  Includes all Solr CRDs and dependency CRDs, including `ZookeeperCluster`, in the `v0.3.0` Solr Operator release
- `https://solr.apache.org/operator/downloads/crds/v0.2.8/zookeeperclusters.yaml`  
  Just the ZookeeperCluster CRD required in the `v0.2.8` Solr Operator release

### Uninstalling the Chart

To uninstall/delete the Solr Operator, run:

```bash
helm uninstall solr-operator
```

The command removes all the Kubernetes components associated with the chart and deletes the release, except for the Solr CRDs.

**NOTE: If you are using the Zookeeper Operator helm chart as a dependency and have set `zookeeper-operator.crds.install: true`, this will also delete the ZookeeperCluster CRD, thus deleting all Zookeeper instances in the Kubernetes Cluster.**


## Chart Values

### Configuring the Solr Operator

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| watchNamespaces | string | `""` | A comma-separated list of namespaces that the solr operator should watch. If empty, the solr operator will watch all namespaces in the cluster. If set to `true`, this will be populated with the namespace that the operator is deployed to. |
| zookeeper-operator.install | boolean | `true` | This option installs the Zookeeper Operator as a helm dependency |
| zookeeper-operator.use | boolean | `false` | This option enables the use of provided Zookeeper instances for SolrClouds via the Zookeeper Operator, without installing the Zookeeper Operator as a dependency. If `zookeeper-operator.install`=`true`, then this option is ignored. |
| leaderElection.enable | boolean | `true` | Enable leader election for the Solr Operator. Will work across multiple `watchNamespaces`, as long as all deployments have the same list for `watchNamespaces`. |
| metrics.enable | boolean | `true` | Enable metrics for the Solr Operator. Will be available via the "metrics"/8080 port on the solr operator pods under the "/metrics" path. |
| prometheus.scrapeAnnotations.enable | boolean | `true` | Put `prometheus.io/scrape`, `prometheus.io/port` and `prometheus.io/path` annotations on the Solr Operator pods, for a Prometheus that discovers pods to scrape through annotations. |
| prometheus.podMonitor.enable | boolean | `false` | Create a PodMonitor for the Solr Operator pods, for a Prometheus run by the Prometheus Operator. Requires the `monitoring.coreos.com` CRDs. |
| prometheus.podMonitor.labels | map[string]string | `{}` | Labels to put on the PodMonitor, matched by the `podMonitorSelector` of your Prometheus, e.g. `release: mon`. |
| prometheus.podMonitor.interval | string | `""` | How often Prometheus should scrape the Solr Operator, e.g. `30s`. Defaults to the interval of the Prometheus. |
| prometheus.podMonitor.scrapeTimeout | string | `""` | Timeout for scraping the Solr Operator, e.g. `10s`. Must not be longer than the interval. |
| mTLS.clientCertSecret | string | `""` | Name of a Kubernetes TLS secret, in the same namespace, that contains a Client certificate to load into the operator. If provided, this is used when communicating with Solr. |
| mTLS.caCertSecretKey | string | `""` | Name of a Kubernetes secret, in the same namespace, that contains PEM encoded Root CA Certificate to use when connecting to Solr with Client Auth. |
| mTLS.caCertSecret | string | `""` | Name of the key in the `caCertSecret` that contains the Root CA Cert as a value. |
| mTLS.insecureSkipVerify | boolean | `true` | Skip server certificate and hostname verification when connecting to Solr with ClientAuth. |
| mTLS.watchForUpdates | boolean | `true` | Watch for updates to the mTLS certificate to reload the HTTP client used to call Solr pods with an updated client certificate. |

### Running the Solr Operator

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| global.imagePullSecrets | []object/string | `[]` | Secrets for pulling images from private registries. Accepts both Kubernetes-native format (`[{name: "secret"}]`) and plain strings (`["secret"]`). |
| image.repository | string | `"apache/solr-operator"` | The repository of the Solr Operator image |
| image.tag | string | `"v0.11.0-prerelease"` | The tag/version of the Solr Operator to run |
| image.pullPolicy | string | `"IfNotPresent"` |  |
| image.imagePullSecret | string | `""` | PullSecret for the Solr Operator image |
| fullnameOverride | string | `""` | A custom name for the Solr Operator Deployment |
| nameOverride | string | `""` |  |
| replicaCount | int | `1` | The number of Solr Operator pods to run |
| rbac.create | boolean | `true` | Create the necessary RBAC rules, whether cluster-wide or namespaced, for the Solr Operator. |
| serviceAccount.create | boolean | `true` | Create a serviceAccount to be used for this operator. This serviceAccount will be given the permissions specified in the operator's RBAC rules. |
| serviceAccount.name | string | `""` | If `serviceAccount.create` is set to `false`, the name of an existing serviceAccount in the target namespace **must** be provided to run the Solr Operator with. This serviceAccount with be given the operator's RBAC rules. |
| resources.limits | map[string]string |  | Provide Resource limits for the Solr Operator container |
| resources.requests | map[string]string |  | Provide Resource requests for the Solr Operator container |
| securityContext | object | `allowPrivilegeEscalation: false, runAsNonRoot: true` | Provide a security context for the Solr Operator container |
| podSecurityContext | object | | Provide a security context for the Solr Operator pod |
| labels | map[string]string |  | Custom labels to add to the Solr Operator pod |
| annotations | map[string]string |  | Custom annotations to add to the Solr Operator pod |
| nodeSelector | map[string]string |  | Add a node selector for the Solr Operator pod, to specify where it can be scheduled |
| affinity | object |  | Add Kubernetes affinity information for the Solr Operator pod |
| tolerations | []object |  | Specify a list of Kubernetes tolerations for the Solr Operator pod |
| priorityClassName | string | `""` | Give a priorityClassName for the Solr Operator pod |
| sidecarContainers | []object |  | An optional list of additional containers to run along side the Solr Operator in its pod |
| logger.level | string |  | Overrides the log level. Can be one of `debug`, `info`, `error`, or any integer value > 0 which corresponds to custom debug levels of increasing verbosity|
| logger.encoder | string | | Overrides the log format. Use `console` or `json`. |
| logger.stacktraceLevel | string | | Overrides the level for stackTrace logging. |
| development | boolean | `false` | Enables development mode. This will change logging to `console` encoder and `debug` level |

### Configuring the Zookeeper Operator

If you have `zookeeper-operator.install` set to `true`, which is the default behavior, then you can use the [Zookeeper Operator Chart values](https://github.com/pravega/zookeeper-operator/tree/v0.2.15/charts/zookeeper-operator#configuration).
You must prefix every Zookeeper Operator configuration with `zookeeper-operator.`, in order for it to be used.

For example:
```yaml
zookeeper-operator:
  rbac:
    create: false
  watchNamespace: test-namespace
```
