

# otel-add-on

![Version: v0.1.6](https://img.shields.io/badge/Version-v0.1.6-informational?style=flat-square) ![Type: application](https://img.shields.io/badge/Type-application-informational?style=flat-square) ![AppVersion: v0.1.6](https://img.shields.io/badge/AppVersion-v0.1.6-informational?style=flat-square)

[![Artifact Hub](https://img.shields.io/endpoint?url=https://artifacthub.io/badge/repository/otel-add-on)](https://artifacthub.io/packages/search?repo=otel-add-on)

A Helm chart for KEDA otel-add-on

```
:::^.     .::::^:     :::::::::::::::    .:::::::::.                   .^.
7???~   .^7????~.     7??????????????.   :?????????77!^.              .7?7.
7???~  ^7???7~.       ~!!!!!!!!!!!!!!.   :????!!!!7????7~.           .7???7.
7???~^7????~.                            :????:    :~7???7.         :7?????7.
7???7????!.           ::::::::::::.      :????:      .7???!        :7??77???7.
7????????7:           7???????????~      :????:       :????:      :???7?5????7.
7????!~????^          !77777777777^      :????:       :????:     ^???7?#P7????7.
7???~  ^????~                            :????:      :7???!     ^???7J#@J7?????7.
7???~   :7???!.                          :????:   .:~7???!.    ~???7Y&@#7777????7.
7???~    .7???7:      !!!!!!!!!!!!!!!    :????7!!77????7^     ~??775@@@GJJYJ?????7.
7???~     .!????^     7?????????????7.   :?????????7!~:      !????G@@@@@@@@5??????7:
::::.       :::::     :::::::::::::::    .::::::::..        .::::JGGGB@@@&7:::::::::
        _       _               _     _                               ?@@#~
   ___ | |_ ___| |     __ _  __| | __| |     ___  _ __                P@B^
  / _ \| __/ _ \ |    / _` |/ _` |/ _` |___ / _ \| '_ \             :&G:
 | (_) | ||  __/ |   | (_| | (_| | (_| |___| (_) | | | |            !5.
  \___/ \__\___|_|    \__,_|\__,_|\__,_|    \___/|_| |_|            ,
                                                                    .
```

**Homepage:** <https://github.com/kedify/otel-add-on>

## Usage

Check available version in OCI repo:
```bash
crane ls ghcr.io/kedify/charts/otel-add-on | grep -E '^v?[0-9]'
```

Install specific version:
```bash
helm upgrade -i keda-otel-scaler oci://ghcr.io/kedify/charts/otel-add-on --version=0.1.7
```

Advanced stuff:
```bash
# check /examples dir in project root
find ./../../examples -name '*-values.yaml'
```

## Source Code

* <https://github.com/kedify/otel-add-on>
* <https://github.com/open-telemetry/opentelemetry-helm-charts>

## Requirements

Kubernetes: `>= 1.19.0-0`

| Repository | Name | Version |
|------------|------|---------|
| https://open-telemetry.github.io/opentelemetry-helm-charts | otelCollector(opentelemetry-collector) | 0.184.3 |
| https://open-telemetry.github.io/opentelemetry-helm-charts | otelOperator(opentelemetry-operator) | 0.93.0 |

## OTel Collector Sub-Chart

This helm chart, when enabled by `--set otelCollector.enabled=true`, installs the OTel collector using
its upstream [helm chart](https://github.com/open-telemetry/opentelemetry-helm-charts/tree/main/charts/opentelemetry-collector).

To check all the possible values for this dependent helm chart, consult [values.yaml](https://github.com/open-telemetry/opentelemetry-helm-charts/blob/main/charts/opentelemetry-collector/values.yaml)
or [docs](https://github.com/open-telemetry/opentelemetry-helm-charts/blob/main/charts/opentelemetry-collector/README.md).

All these values go under the `otelCollector` section.

Example:

```yaml
settings:
  metricStore:
    retentionSeconds: 60
otelCollector:
  enabled: true
  # <HERE>
  alternateConfig:
    receivers:
    ...
```

## OTel Operator Sub-Chart
Using the `otelCollector` sub-chart (described in the previous section) we can install one instance of OTel collector. However, all
the helm chart values needs to be passed in advance including the OTel collector configuration section. One limitation of Helm is the absence
of templating the helm chart values itself. This would be very useful, because some things in the OTel configuration are dynamic (addresses etc.)

We can achieve that by using the upstream OTel [Operator](https://opentelemetry.io/docs/platforms/kubernetes/operator/) and render[^fn1] its CRDs using this helm chart.

Configuration of `OpenTelemetryCollector` CR is driven by:
- `.otelOperatorCrDefaultTemplate` (defaults)
- `.otelOperatorCrs` (overrides)

> [!TIP]
> If there is a default set on `.otelOperatorCrDefaultTemplate` level, say:
>    ```yaml
>    otelOperatorCrDefaultTemplate:
>      alternateExporters:
>        otlp/central:
>          protocols:
>            grpc:
>              endpoint: external-backup:4317
>    ```
> and we want to make the field `alternateExporters` empty, we can do that by:
>    ```yaml
>    otelOperatorCrDefaultTemplate:
>      alternateExporters:
>        otlp/central:
>          protocols:
>            grpc:
>              endpoint: external-backup:4317
>    otelOperatorCrs:
>      - enabled: true
>        name: "nonDefault"
>        alternateExporters: null
>    ```
> Otherwise, the behavior of the config merge is as expected ([code](https://github.com/kedify/otel-add-on/blob/v0.0.13/helmchart/otel-add-on/templates/_helpers.tpl#L64-L79)).
> Also if the `alternateExporters` field in the merged config is empty, we will create an implicit exporter that will feed the metrics into KEDA OTel scaler with preconfigured service name.
> If from any reason you would like to disable all the exporters for the OTel collector, add only a dummy `debug` exporter:
>    ```bash
>    noglob helm template oci://ghcr.io/kedify/charts/otel-add-on --version=0.1.7 \
>       --set otelOperatorCrs[0].alternateExporters.debug.verbosity=basic \
>       --set otelOperatorCrs[0].enabled=true
>    ```

So one can deploy whole metric pipeline including multiple OTel collectors with different settings as one helm release using this chart.
You can check the description for `otelOperatorCrDefaultTemplate` in Values [section](#values) for such example.

For:
 - receivers
 - exporters
 - processors
 - extensions
 - pipelines
You can use the `alternate{Receivers,Exporters,Processors,Extensions,Pipelines}` config options on both CR level and default-template level to
tweak the OTel collector config. This has the benefit that it will also enable it under the `.service.pipelines` option so there is no need to
repeat yourself. However, if you want to provide the full OTel collector configuration, you can do that by putting it under `alternateOtelConfig` (again CR level or default template).
When `alternateOtelConfig` is set, all the `alternate{Receivers,Exporters,Processors,Extensions,Pipelines}` are ignored.

## TLS profiles

When enabling TLS on either scaler gRPC listener, choose a profile supported by its peers. The same profile applies to both listeners. Installations without TLS credentials use the existing plaintext transport.

| `settings.tls.profile` | Requirement |
| --- | --- |
| `mlkem1024` (default) | TLS 1.3 with standalone ML-KEM-1024 or SecP384r1MLKEM1024. Existing signing certificates can be used. Clients must offer a matching group. |
| `mldsa87` | TLS 1.3 and ML-DSA-87 server certificates, including supplied intermediates. OTLP mutual TLS also requires a verified ML-DSA-87 client chain. ECDHE P-384 is available alongside the two ML-KEM groups. Use a dedicated ML-DSA-87 root and enable server-name verification on clients. The hardened image uses Go Cryptographic Module v1.0.0, which does not support this profile. |
| `compatible` | Go and gRPC TLS defaults for existing peers. Classical key exchange and certificates are permitted. |

TLS-enabled upgrades require a matching scaler image. The chart passes the profile as a startup argument so an older binary fails visibly. Stock Collector images that cannot offer either ML-KEM-1024 group can use the [ML-DSA example](../../examples/pipelines-tls/) with compatible certificates, or set `compatible` while migrating. The profiles cover the scaler's OTLP and KEDA listeners. REST and internal metrics use HTTP.

## High availability

HA is disabled by default. Enable active-active replicas with:

```bash
helm upgrade --install keda-otel-scaler ./helmchart/otel-add-on -n keda \
  --set settings.ha.enabled=true \
  --set settings.ha.replicas=3
```

When testing the source chart before a release, set `image.tag` to an image built
with HA support. The default image continues to follow `Chart.appVersion`.

HA replaces the scaler Deployment with a StatefulSet; `settings.ha.replicas`
(default `3`) controls its size instead of `replicaCount`. It creates two Services:

| Service | Ports | Readiness |
| --- | --- | --- |
| Existing name | KEDA gRPC `4318`, metrics `8080`, REST `9090`, optional profiler | Selects ready Pods |
| Existing name plus `-h` | OTLP/gRPC `4317` | Headless; `publishNotReadyAddresses: true` |

The existing Service name uses `service.name`, then `fullnameOverride`, then the
release name. Port and namespace overrides continue to apply. For release
`keda-otel-scaler` in namespace `keda`, the three ingestion endpoints are
`keda-otel-scaler-{0,1,2}.keda-otel-scaler-h.keda.svc:4317`. KEDA keeps its existing
`scalerAddress: keda-otel-scaler.keda.svc:4318`. Service balancing happens when
connections are established; an existing gRPC connection can stay on one replica.

For automatic fanout, use the same exporter ID in the exporter definition and
metrics pipeline. The bundled Collector supports both `otlp` and `otlp_grpc`.
Its subchart rewrites `otlp` exporter IDs and pipeline references to `otlp_grpc`
by default. For older images that require `otlp`, set
`otelCollector.rewriteDeprecatedComponentNames` to `false`. Operator-managed
Collectors use `otlp/keda`.

Each replica gets its own exporter, asynchronous queue and retries. The chart
copies TLS, authentication, compression, timeouts, and queue/retry tuning from
the original exporter. TLS uses the original endpoint hostname unless an explicit
`tls.server_name_override` or gRPC `authority` is supplied. HA enables
queues and retries and disables waiting/blocking on queue overflow, so an
unavailable replica does not block delivery to its peers. Queues remain bounded.
Unrelated exporters and pipelines, including forwarding Collectors, are preserved.
For external Collectors or an existing Collector ConfigMap, configure one exporter
per StatefulSet replica and enable all of them in the metrics pipeline yourself.

HA requires eager metric series and aggregates: leave `settings.metricStore.lazySeries`
and `lazyAggregates` disabled. The chart rejects lazy collection with HA because
queries on one replica cannot subscribe the others to the same data.

HA uses `/readyz` to probe metric readiness. With an enabled `otelOperatorCrs`
entry, `/pod-readyz` starts with the `/info` check so Helm and GitOps can run the
Collector hook. After applying the Collectors, the hook writes a readiness marker
for that configuration to a mounted ConfigMap. Once Kubernetes projects the
update, the probe switches to `/readyz` behavior and later replacements wait for
metric history from startup. A change to the Collector configuration or scaler
fan-out starts a new bootstrap. The KEDA Service can route to cold replicas
during bootstrap. Liveness uses `/info`.

Metric readiness requires fresh ingestion, distinct sample timestamps, and a
warmup period. `settings.ha.warmupSeconds: 0` uses
`settings.metricStore.retentionSeconds`, which defaults to `90`. An explicit
positive warmup value overrides it.
`settings.ha.makeReadyAfterSeconds` defaults to `105` and limits how long the Pod
probe waits for the first warmup. The deadline runs from scaler startup, even
when no metrics arrive. Set it to `0` to wait for warm metric history indefinitely.
The KEDA gRPC listener opens after full warmup or after both the deadline and
the first fresh sample. Losing history drains and closes the listener so existing
clients can reconnect through the Service. OTLP ingestion stays open. After a
replica first warms, losing fresh samples, clearing the store, or
garbage-collecting its last series starts a new warmup when ingestion resumes.

On a replica accepting KEDA connections, three operations can return values
before full warmup. For each matching series, `last_one` needs one fresh sample,
`rate` needs two fresh samples with distinct timestamps, and `irate` needs the
two newest distinct timestamps to be fresh. Other time operations,
including the counter total `increase`, wait for both the replica and the
matching series to warm up. Aggregations such as `sum` and
`count` across series use the series the replica has received so far.

KEDA metric and activation calls return `Unavailable` when history is insufficient
or a query finds no matching data during warmup. Once a replica has warmed, a
query with no fresh matching data returns
`settings.metricStore.valueIfNotFound` or an error if
`settings.metricStore.errIfNotFound` is enabled. These checks also apply to
existing gRPC connections. An activation stream ends with an error if the history
it needs becomes unavailable.

Each replica holds its own in-memory history; it recovers by receiving fresh metrics.
Switching between Deployment and StatefulSet replaces the workload controller and
does not transfer history. Use `affinity` to spread scaler Pods across nodes and
keep the Collector path redundant too; see [the OTLP push example](../../examples/ha/scaler-ha-values.yaml).
When HA is disabled, the Deployment, Services, collector configuration and probes
render exactly as before.

## Garbage collection

`settings.gcStaleAfterMinutes` defaults to `10`. Set it with, for example,
`--set settings.gcStaleAfterMinutes=5`; `0` disables background garbage collection.
A shared routine checks once per minute and removes:

- Idle `keda_otel_scaler_metric_value` and `keda_otel_scaler_metric_value_clamped`
  records from `/metrics`. Activity is tracked per exported label set: REST
  `POST /memstore/query` and KEDA gRPC queries refresh the records they address,
  including valid queries that return no data or an evaluation error.
  Scraping `/metrics` does not refresh them. A later query recreates an expired record.
- In-memory metric series with no received writes for that many minutes, including
  series in families that nobody reads. Other active series in the same family
  are preserved; empty families are removed. Reads do not extend this deadline.

This idle timeout is independent of `settings.metricStore.retentionSeconds`, which
still controls the sample-retention/query window. Idle deletion happens on the
first sweep after the timeout, so it can take up to one additional minute.

## Values

<table>
     <thead>
          <th>Key</th>
          <th width="100px;">Description</th>
          <th>Default</th>
     </thead>
     <tbody>
          <tr>
               <td id="image--repository">
<a href="./values.yaml#L10">image.repository</a><br/>

(Type: string)</td>
               <td>
               Image to use for the Deployment
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
"ghcr.io/kedify/otel-add-on"
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="image--pullPolicy">
<a href="./values.yaml#L12">image.pullPolicy</a><br/>
<br/>
(Type: <a target="_blank" href="https://kubernetes.io/docs/concepts/containers/images/#image-pull-policy">image-pull-policy</a>)</td>
               <td>
               image pull policy for KEDA OTel Scaler pod
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
"Always"
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="image--tag">
<a href="./values.yaml#L14">image.tag</a><br/>

(Type: string)</td>
               <td>
               Image version to use for the Deployment, if not specified, it defaults to <code>.Chart.AppVersion</code>
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
""
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--ha--enabled">
<a href="./values.yaml#L19">settings.ha.enabled</a><br/>

(Type: bool)</td>
               <td>
               Deploy active-active scaler replicas as a StatefulSet and broadcast metrics to every replica.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
false
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--ha--replicas">
<a href="./values.yaml#L21">settings.ha.replicas</a><br/>

(Type: int)</td>
               <td>
               Number of scaler replicas when HA is enabled; replicaCount is ignored in HA mode.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
3
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--ha--warmupSeconds">
<a href="./values.yaml#L23">settings.ha.warmupSeconds</a><br/>

(Type: int)</td>
               <td>
               HA-only warmup after fresh metrics first arrive; 0 uses settings.metricStore.retentionSeconds.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
0
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--ha--makeReadyAfterSeconds">
<a href="./values.yaml#L25">settings<br/>.ha<br/>.makeReadyAfterSeconds</a><br/>

(Type: int)</td>
               <td>
               Maximum seconds to wait for the first metric warmup before making the Pod ready. Set to 0 to wait for metrics indefinitely.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
105
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--gcStaleAfterMinutes">
<a href="./values.yaml#L33">settings.gcStaleAfterMinutes</a><br/>

(Type: int)</td>
               <td>
               Idle timeout in minutes for both exported query-value metrics and in-memory metric-store series; 0 disables background GC. Removes keda_otel_scaler_metric_value and keda_otel_scaler_metric_value_clamped records after no queries (REST POST /memstore/query or KEDA gRPC) address that record for this long. Also removes each in-memory series with no writes for this long, even when nobody reads it; reads do not extend the write deadline. Independent of metricStore.retentionSeconds, which controls the sample-retention/query window. Cleanup runs once per minute.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
10
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--metricStore--retentionSeconds">
<a href="./values.yaml#L37">settings<br/>.metricStore<br/>.retentionSeconds</a><br/>

(Type: int)</td>
               <td>
               How long to retain metric samples in memory, in seconds. Sets METRIC_STORE_RETENTION_SECONDS.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
90
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--metricStore--lazySeries">
<a href="./values.yaml#L41">settings<br/>.metricStore<br/>.lazySeries</a><br/>

(Type: bool)</td>
               <td>
               if enabled, no metrics will be stored until there is a request for such metric from KEDA operator.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
false
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--metricStore--lazyAggregates">
<a href="./values.yaml#L45">settings<br/>.metricStore<br/>.lazyAggregates</a><br/>

(Type: bool)</td>
               <td>
               Calculate only the time operations requested for each metric. By default, the store computes last_one, min, max, avg, count, count_distinct, rate, irate and increase.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
false
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--metricStore--errIfNotFound">
<a href="./values.yaml#L48">settings<br/>.metricStore<br/>.errIfNotFound</a><br/>

(Type: bool)</td>
               <td>
               when enabled, the scaler will be returning error to KEDA's <code>GetMetrics()</code> call
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
false
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--metricStore--valueIfNotFound">
<a href="./values.yaml#L51">settings<br/>.metricStore<br/>.valueIfNotFound</a><br/>

(Type: float)</td>
               <td>
               default value, that is reported in case of error or if the value is not in the mem store
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
0
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--isActivePollingIntervalMilliseconds">
<a href="./values.yaml#L54">settings<br/>.isActivePollingIntervalMilliseconds</a><br/>

(Type: int)</td>
               <td>
               how often (in milliseconds) should the IsActive method be tried
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
500
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--internalMetricsPort">
<a href="./values.yaml#L57">settings.internalMetricsPort</a><br/>

(Type: int)</td>
               <td>
               internal (mostly golang) metrics will be exposed on <code>:8080/metrics</code>
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
8080
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--restApiPort">
<a href="./values.yaml#L60">settings.restApiPort</a><br/>

(Type: int)</td>
               <td>
               port where rest api should be listening
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
9090
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--profiling--enabled">
<a href="./values.yaml#L64">settings.profiling.enabled</a><br/>

(Type: bool)</td>
               <td>
               Enable profiling for OTel scaler
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
false
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--profiling--port">
<a href="./values.yaml#L66">settings.profiling.port</a><br/>

(Type: int)</td>
               <td>
               Expose profiling on a specific port
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
8081
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--logs--logLvl">
<a href="./values.yaml#L71">settings.logs.logLvl</a><br/>

(Type: string)</td>
               <td>
               Can be one of 'debug', 'info', 'error', or any integer value > 0 which corresponds to custom debug levels of increasing verbosity
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
"info"
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--logs--stackTracesLvl">
<a href="./values.yaml#L74">settings.logs.stackTracesLvl</a><br/>

(Type: string)</td>
               <td>
               one of: info, error, panic
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
"error"
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--logs--noColor">
<a href="./values.yaml#L77">settings.logs.noColor</a><br/>

(Type: bool)</td>
               <td>
               if anything else than 'false', the log will not contain colors
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
false
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--logs--noBanner">
<a href="./values.yaml#L80">settings.logs.noBanner</a><br/>

(Type: bool)</td>
               <td>
               if anything else than 'false', the log will not print the ascii logo
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
false
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--tls--profile">
<a href="./values.yaml#L84">settings.tls.profile</a><br/>

(Type: string)</td>
               <td>
               Policy for both TLS-enabled scaler gRPC listeners. mlkem1024 requires TLS 1.3 with standalone ML-KEM-1024 or the P-384 hybrid (Go 1.26+ for the hybrid). mldsa87 requires ML-DSA-87 identities and also permits P-384 key exchange. compatible uses the Go/gRPC defaults for older peers.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
"mlkem1024"
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--tls--caFile">
<a href="./values.yaml#L86">settings.tls.caFile</a><br/>

(Type: optional)</td>
               <td>
               path to CA certificate. When provided, the client certificate will be verified using this CA where "client" ~ another OTLP exporter.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
""
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--tls--certFile">
<a href="./values.yaml#L88">settings.tls.certFile</a><br/>

(Type: optional)</td>
               <td>
               path to TLS certificate that will be used for OTLP receiver
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
""
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--tls--keyFile">
<a href="./values.yaml#L90">settings.tls.keyFile</a><br/>

(Type: optional)</td>
               <td>
               path to TLS key that will be used for OTLP receiver
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
""
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--tls--reloadInterval">
<a href="./values.yaml#L93">settings.tls.reloadInterval</a><br/>

(Type: optional)</td>
               <td>
               interval for reloading the OTLP and KEDA server certificates on new TLS connections. This is useful when using the CertManager for rotating the certs mounted as Secrets.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
"5m"
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--tls--keda--certFile">
<a href="./values.yaml#L97">settings.tls.keda.certFile</a><br/>

(Type: optional)</td>
               <td>
               path to TLS certificate that will be used for KEDA gRPC server. If empty, defaults to <code>settings.tls.certFile</code>
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
""
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--tls--keda--keyFile">
<a href="./values.yaml#L99">settings.tls.keda.keyFile</a><br/>

(Type: optional)</td>
               <td>
               path to TLS key that will be used for KEDA gRPC server. If empty, defaults to <code>settings.tls.keyFile</code>
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
""
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="settings--tls--secrets">
<a href="./values.yaml#L102">settings.tls.secrets</a><br/>

(Type: optional)</td>
               <td>
               list of secrets that will be mounted to deployment's pod. One entry in this list, will create one volume and one volumeMount for pod. This is a convenient way for mounting the certs for TLS, but using <code>.volumes & .volumeMounts</code> for anything advanced will also work.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
[]
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="deploymentStrategy">
<a href="./values.yaml#L109">deploymentStrategy</a><br/>
<br/>
(Type: <a target="_blank" href="https://kubernetes.io/docs/concepts/workloads/controllers/deployment/#strategy">strategy</a>)</td>
               <td>
               one of: RollingUpdate, Recreate
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
"RollingUpdate"
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="deployScaler">
<a href="./values.yaml#L112">deployScaler</a><br/>

(Type: bool)</td>
               <td>
               when disabled, the deployment with KEDA Scaler will not be rendered
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
true
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="validatingAdmissionPolicy--enabled">
<a href="./values.yaml#L116">validatingAdmissionPolicy<br/>.enabled</a><br/>

(Type: bool)</td>
               <td>
               whether the ValidatingAdmissionPolicy and ValidatingAdmissionPolicyBinding resources should be also rendered
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
false
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="asciiArt">
<a href="./values.yaml#L120">asciiArt</a><br/>

(Type: bool)</td>
               <td>
               should the ascii logo be printed when this helm chart is installed
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
true
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="imagePullSecrets">
<a href="./values.yaml#L123">imagePullSecrets</a><br/>
<br/>
(Type: <a target="_blank" href="https://kubernetes.io/docs/concepts/containers/images/#specifying-imagepullsecrets-on-a-pod">specifying-imagepullsecrets-on-a-pod</a>)</td>
               <td>
               imagePullSecrets for KEDA OTel Scaler pod
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
[]
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="serviceAccount--create">
<a href="./values.yaml#L129">serviceAccount.create</a><br/>

(Type: bool)</td>
               <td>
               should the service account be also created and linked in the deployment
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
true
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="serviceAccount--annotations">
<a href="./values.yaml#L132">serviceAccount.annotations</a><br/>

(Type: object)</td>
               <td>
               further custom annotation that will be added on the service account
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
{}
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="serviceAccount--name">
<a href="./values.yaml#L134">serviceAccount.name</a><br/>

(Type: string)</td>
               <td>
               name of the service account, defaults to <code>otel-add-on.fullname</code> ~ release name if not overriden
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
""
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="podAnnotations">
<a href="./values.yaml#L137">podAnnotations</a><br/>

(Type: object)</td>
               <td>
               additional custom pod annotations that will be used for pod
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
{}
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="podLabels">
<a href="./values.yaml#L140">podLabels</a><br/>

(Type: object)</td>
               <td>
               additional custom pod labels that will be used for pod
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
{}
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="podSecurityContext">
<a href="./values.yaml#L143">podSecurityContext</a><br/>
<br/>
(Type: <a target="_blank" href="https://kubernetes.io/docs/concepts/security/pod-security-standards">pod-security-standards</a>)</td>
               <td>
               securityContext for KEDA OTel Scaler pod
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
{}
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="securityContext">
<a href="./values.yaml#L147">securityContext</a><br/>
<br/>
(Type: <a target="_blank" href="https://kubernetes.io/docs/concepts/security/pod-security-standards">pod-security-standards</a>)</td>
               <td>
               securityContext for KEDA OTel Scaler container
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="yaml">
capabilities:
    drop:
        - ALL
readOnlyRootFilesystem: true
runAsNonRoot: true
runAsUser: 1000

</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="service--type">
<a href="./values.yaml#L157">service.type</a><br/>
<br/>
(Type: <a target="_blank" href="https://kubernetes.io/docs/concepts/services-networking/service/#publishing-services-service-types">publishing-services-service-types</a>)</td>
               <td>
               Under this service, the otel add on needs to be reachable by KEDA operator and OTel collector
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
"ClusterIP"
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="service--otlpReceiverPort">
<a href="./values.yaml#L159">service.otlpReceiverPort</a><br/>

(Type: int)</td>
               <td>
               OTLP receiver will be opened on this port. OTel exporter configured in the OTel collector needs to have this value set.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
4317
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="service--kedaExternalScalerPort">
<a href="./values.yaml#L161">service.kedaExternalScalerPort</a><br/>

(Type: int)</td>
               <td>
               KEDA external scaler will be opened on this port. ScaledObject's <code>.spec.triggers[].metadata.scalerAddress</code> needs to be set to this svc and this port.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
4318
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="service--name">
<a href="./values.yaml#L164">service.name</a><br/>

(Type: string)</td>
               <td>
               name under which the scaler should be exposed, if left empty, it will try .Values.fullnameOverride and if this is empty, name of the release is used this should handle the case when one needs to install multiple instances of this chart into one cluster and at the same time provide a way to specify a stable address
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
""
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="resources">
<a href="./values.yaml#L168">resources</a><br/>
<br/>
(Type: <a target="_blank" href="https://kubernetes.io/docs/concepts/configuration/manage-resources-containers">manage-resources-containers</a>)</td>
               <td>
               resources for the OTel Scaler pod
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="yaml">
limits:
    cpu: 500m
    memory: 256Mi
requests:
    cpu: 500m
    memory: 128Mi

</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="nodeSelector">
<a href="./values.yaml#L188">nodeSelector</a><br/>
<br/>
(Type: <a target="_blank" href="https://kubernetes.io/docs/concepts/scheduling-eviction/assign-pod-node/#nodeselector">nodeselector</a>)</td>
               <td>
               node selector for KEDA OTel Scaler pod
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
{}
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="tolerations">
<a href="./values.yaml#L191">tolerations</a><br/>
<br/>
(Type: <a target="_blank" href="https://kubernetes.io/docs/concepts/scheduling-eviction/taint-and-toleration">taint-and-toleration</a>)</td>
               <td>
               tolerations for KEDA OTel Scaler pod
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
[]
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="affinity">
<a href="./values.yaml#L194">affinity</a><br/>
<br/>
(Type: <a target="_blank" href="https://kubernetes.io/docs/concepts/scheduling-eviction/assign-pod-node/#affinity-and-anti-affinity">affinity-and-anti-affinity</a>)</td>
               <td>
               affinity for KEDA OTel Scaler pod
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
{}
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="kubectlImage">
<a href="./values.yaml#L198">kubectlImage</a><br/>

(Type: yaml)</td>
               <td>
               helper container image that creates the OpenTelemetryCollector CR as post-install helm hook
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="yaml">
tag: "v1.36.6"
repository: ghcr.io/kedify/kubectl
pullPolicy: Always
pullSecrets: []

</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrDefaultTemplate">
<a href="./values.yaml#L302">otelOperatorCrDefaultTemplate</a><br/>

(Type: raw)</td>
               <td>
              
**This field defines the default template for `OpenTelemetryCollector` CR**

Vast majority of the fields has its counterpart described in OpenTelemetryCollector CRD.
In order to check their description, install the CRD and run:
```bash
 kubectl explain otelcol.spec
```
These defaults are then used as a base layer of configuration for all the items in the `.otelOperatorCrs` list.
So given we have this values:

```yaml
otelOperatorCrDefaultTemplate:
  mode: deployment
otelOperatorCrs:
  - enabled: true
    name: "foo"
    mode: "daemonset"
  - enabled: true
    name: "bar"
```
It will render[^fn1] two OpenTelemetryCollector CRs called `foo` and `bar` where `foo` will have the `.spec.mode` set to
`daemonset` and `foo` will inherit the default mode from `.otelOperatorCrDefaultTemplate.mode` => `deployment`
[^fn1]: Well in fact it doesn't render the OpenTelemetryCollector CRs directly, but nested as part of a ConfigMap. Then this
CM is read durin post-install hook and CR is created. This is because we can't render CRD and its instances in one helm command.

 > [!NOTE]
 > When specifying custom receivers, processors, exporters or extensions. Use `alternate{Receivers,Processors,Exporters,Extensions}`.
 > And there is no need to enable these under pipeline section. This is done automagically [here](https://github.com/kedify/otel-add-on/blob/main/helmchart/otel-add-on/templates/install-otc/otc-configmap.yaml).

 > [!TIP]
 > For overriding the whole OTel config, use the `.alternateOtelConfig` field.

Advanced example:
<details>
<summary>Expand</summary>

`values.yaml:`
```yaml
otelOperator:
  enabled: true
otelOperatorCrDefaultTemplate:
  mode: deployment
  alternateReceivers:
    otlp:
      protocols:
        grpc:
          endpoint: 0.0.0.0:4317
  alternateExporters:
    otlp:
      endpoint: col-fanout-collector:4317
      tls:
        insecure: true
otelOperatorCrs:
  - enabled: true
    name: "col-in-1"
  - enabled: true
    name: "col-in-2"
  - enabled: true
    name: "col-fanout"
    alternateExporters:
      otlp/external:
        endpoint: external-collector:4317
      otlp/keda:
        endpoint: keda-otel-scaler.keda.svc:4317
        tls:
          insecure: true
    alternateConnectors:
      routing:
        default_pipelines: [metrics/all]
        table:
          - context: metric
            condition: metric.name == "http_requests_total"
            pipelines: [metrics/keda]
    alternatePipelines:
      metrics/in:
        receivers: [otlp]
        exporters: [routing]
      metrics/keda:
        receivers: [routing]
        exporters: [otlp/keda]
      metrics/all:
        receivers: [routing]
        exporters: [otlp/external]
```
 resulting architecture:
```mermaid
graph TD;
    A[col-in-1] -- metrics --> C{col-fanout}
    B[col-in-2] -- metrics, traces --> C{col-fanout}
    C -- one metric --> D(KEDA Scaler)
    C -- all --> E((external-col))
```

</details>
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="tpl/yaml">

</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrDefaultTemplate--debug">
<a href="./values.yaml#L304">otelOperatorCrDefaultTemplate<br/>.debug</a><br/>

(Type: bool)</td>
               <td>
               container image for post-install helm hook that help with OpenTelemetryCollector CR installation
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
false
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrDefaultTemplate--mode">
<a href="./values.yaml#L308">otelOperatorCrDefaultTemplate<br/>.mode</a><br/>

(Type: string)</td>
               <td>
               how the otel collector should be deployed: sidecar, statefulset, deployment, daemonset note: make sure the CertManager is installed and admission webhooks are enabled for the OTel operator when using mode=sidecar
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
"deployment"
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrDefaultTemplate--targetAllocatorEnabled">
<a href="./values.yaml#L311">otelOperatorCrDefaultTemplate<br/>.targetAllocatorEnabled</a><br/>

(Type: bool)</td>
               <td>
               whether TargetAllocator feature (Prometheus Custom Resources for service discovery) should be enabled (<a href="https://github.com/open-telemetry/opentelemetry-operator?tab=readme-ov-file#target-allocator">details</a>) make sure the mode is not set to <code>sidecar</code> when this is enabled
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
false
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrDefaultTemplate--targetAllocatorClusterRoles">
<a href="./values.yaml#L313">otelOperatorCrDefaultTemplate<br/>.targetAllocatorClusterRoles</a><br/>

(Type: list)</td>
               <td>
               list of existing cluster roles that will be bound to the service account (in order to be able to work with <code>{Pod,Service}Monitor</code> CRD)
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
[
  "kube-prometheus-stack-operator",
  "kube-prometheus-stack-prometheus"
]
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrDefaultTemplate--targetAllocator--prometheusCR--serviceMonitorSelector">
<a href="./values.yaml#L322">otelOperatorCrDefaultTemplate<br/>.targetAllocator<br/>.prometheusCR<br/>.serviceMonitorSelector</a><br/>

(Type: object)</td>
               <td>
               further narrow the ServiceMonitor CRs (labels)
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
{}
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrDefaultTemplate--targetAllocator--prometheusCR--podMonitorSelector">
<a href="./values.yaml#L326">otelOperatorCrDefaultTemplate<br/>.targetAllocator<br/>.prometheusCR<br/>.podMonitorSelector</a><br/>

(Type: object)</td>
               <td>
               further narrow the PodMonitor CRs
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
{}
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrDefaultTemplate--tls">
<a href="./values.yaml#L338">otelOperatorCrDefaultTemplate<br/>.tls</a><br/>

(Type: object)</td>
               <td>
               TLS settings for OTel collector's exporter that feeds the metrics to KEDA OTel scaler it is not in scope of this helm chart to create the secrets with certificate, however this is a convenient way of configuring volumes and volumeMounts for each secret with cert. It has the same structure as tls settings for the scaler (check .Values.tls). One significant difference is that here we specify a client cert for OTLP exporter, while .Values.tls specify the server cert for OTLP receiver
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
{}
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrDefaultTemplate--resources">
<a href="./values.yaml#L366">otelOperatorCrDefaultTemplate<br/>.resources</a><br/>
<br/>
(Type: <a target="_blank" href="https://kubernetes.io/docs/concepts/configuration/manage-resources-containers">manage-resources-containers</a>)</td>
               <td>
               resources for the OTel collector container
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="yaml">
limits:
    cpu: 400m
    memory: 128Mi
requests:
    cpu: 200m
    memory: 64Mi

</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrDefaultTemplate--alternateOtelConfig">
<a href="./values.yaml#L375">otelOperatorCrDefaultTemplate<br/>.alternateOtelConfig</a><br/>

(Type: object)</td>
               <td>
               free form OTel configuration that will be used for the OpenTelemetryCollector CR (no checks) this is mutually exclusive w/ all the following options
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
{}
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrDefaultTemplate--prometheusScrapeConfigs">
<a href="./values.yaml#L379">otelOperatorCrDefaultTemplate<br/>.prometheusScrapeConfigs</a><br/>

(Type: list)</td>
               <td>
               static targets for prometheus receiver, this needs to take into account the deployment mode of the collector (127.0.0.1 in case of a sidecar mode will mean something else than for statefulset mode)
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
[
  {
    "job_name": "otel-collector",
    "scrape_interval": "3s",
    "static_configs": [
      {
        "targets": [
          "0.0.0.0:8080"
        ]
      }
    ]
  }
]
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrDefaultTemplate--alternateReceivers">
<a href="./values.yaml#L385">otelOperatorCrDefaultTemplate<br/>.alternateReceivers</a><br/>

(Type: object)</td>
               <td>
               mutually exclusive with prometheusScrapeConfigs option
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
{}
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrDefaultTemplate--includeMetrics">
<a href="./values.yaml#L389">otelOperatorCrDefaultTemplate<br/>.includeMetrics</a><br/>

(Type: list)</td>
               <td>
               if not empty, only following metrics will be sent. This translates to filter/metrics processor. Empty array means include all.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
[]
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrs">
<a href="./values.yaml#L440">otelOperatorCrs</a><br/>

(Type: yaml)</td>
               <td>
               create also OpenTelemetryCollector CRs that will be reconciled by OTel Operator it takes all the default settings defined in <code>otelOperatorCrDefaultTemplate</code> and allows overriding them here
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="yaml">
# -- if enabled, the OpenTelemetryCollector CR will be created using post-install hook job_name
- enabled: false
  # -- name of the OpenTelemetryCollector CR. If left empty, the release name will be used.
  name: ""
  # -- in what k8s namespace the OpenTelemetryCollector CR should be created. If left empty, the release namespace will be used.
  namespace: ""
- name: target-allocator
  enabled: false
  targetAllocatorEnabled: true
  mode: deployment

</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrs[0]">
<a href="./values.yaml#L442">otelOperatorCrs[0]</a><br/>

(Type: object)</td>
               <td>
               if enabled, the OpenTelemetryCollector CR will be created using post-install hook job_name
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
{
  "enabled": false,
  "name": "",
  "namespace": ""
}
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrs[0]--name">
<a href="./values.yaml#L444">otelOperatorCrs[0].name</a><br/>

(Type: string)</td>
               <td>
               name of the OpenTelemetryCollector CR. If left empty, the release name will be used.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
""
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperatorCrs[0]--namespace">
<a href="./values.yaml#L446">otelOperatorCrs[0].namespace</a><br/>

(Type: string)</td>
               <td>
               in what k8s namespace the OpenTelemetryCollector CR should be created. If left empty, the release namespace will be used.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
""
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelOperator">
<a href="./values.yaml#L457">otelOperator</a><br/>

(Type: yaml)</td>
               <td>
               values for OTel operator helm chart - these values overrides the defaults defined <a href="https://github.com/open-telemetry/opentelemetry-helm-charts/blob/opentelemetry-operator-0.92.3/charts/opentelemetry-operator/values.yaml">here</a> by default the operator is <code>disabled</code>
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="yaml">
enabled: false
fullnameOverride: otel-operator
manager:
    collectorImage:
        #      repository: otel/opentelemetry-collector-k8s
        repository: otel/opentelemetry-collector-contrib
    env:
        ENABLE_WEBHOOKS: "false"
    serviceAccount:
        name: otel-operator
admissionWebhooks:
    create: false

</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelCollector">
<a href="./values.yaml#L475">otelCollector</a><br/>

(Type: yaml)</td>
               <td>
               values for OTel collector helm chart - these values overrides the defaults defined <a href="https://github.com/open-telemetry/opentelemetry-helm-charts/tree/opentelemetry-collector-0.184.3/charts/opentelemetry-collector/values.yaml">here</a> by default the collector is <code>disabled</code>
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="yaml">
# -- If enabled, the OTel collector sub-chart will be rendered
enabled: false
# -- Valid values are "daemonset", "deployment", and "statefulset". For "sidecar" injection, enable otelOperator and its webhooks (see enable-operator-hooks-values.yaml); install cert-manager for the default webhook TLS configuration, or configure an alternative TLS option.
mode: deployment
image:
    #    repository: otel/opentelemetry-collector-k8s
    repository: otel/opentelemetry-collector-contrib
    # -- Container image - OTel collector distribution
fullnameOverride: otelcol
#  ports:
#    opencensus:
#      enabled: true
#      containerPort: 55678
#      servicePort: 55678
#      hostPort: 55678
#      protocol: TCP
# -- Configuration for OTel collector that will be installed
# @notationType -- yaml
alternateConfig:
    receivers: {}
    processors:
        resourcedetection/env:
            detectors: [env]
            timeout: 2s
            override: false
        transform:
            metric_statements:
                - context: datapoint
                  statements:
                    - set(attributes["namespace"], resource.attributes["k8s.namespace.name"])
                    - set(attributes["pod"], resource.attributes["k8s.pod.name"])
                    - set(attributes["deployment"], resource.attributes["k8s.deployment.name"])
    exporters:
        otlp:
            # make sure this is the same hostname and port as .service (when using different namespace)
            endpoint: keda-otel-scaler.keda.svc:4317
            compression: "none"
            tls:
                insecure: true
        debug:
            verbosity: detailed
    service:
        extensions:
            - health_check
        pipelines:
            metrics:
                receivers: []
                processors: [resourcedetection/env, transform]
                exporters: [debug, otlp]
    extensions:
        health_check:
            endpoint: ${env:MY_POD_IP}:13133

</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelCollector--enabled">
<a href="./values.yaml#L477">otelCollector.enabled</a><br/>

(Type: bool)</td>
               <td>
               If enabled, the OTel collector sub-chart will be rendered
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
false
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelCollector--mode">
<a href="./values.yaml#L479">otelCollector.mode</a><br/>

(Type: string)</td>
               <td>
               Valid values are "daemonset", "deployment", and "statefulset". For "sidecar" injection, enable otelOperator and its webhooks (see enable-operator-hooks-values.yaml); install cert-manager for the default webhook TLS configuration, or configure an alternative TLS option.
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="json">
"deployment"
</pre>
</div>
               </td>
          </tr>
          <tr>
               <td id="otelCollector--alternateConfig">
<a href="./values.yaml#L494">otelCollector.alternateConfig</a><br/>

(Type: yaml)</td>
               <td>
               Configuration for OTel collector that will be installed
               </td>
               <td>
                    <div style="max-width: 200px;">
<pre lang="yaml">
receivers: {}
processors:
    resourcedetection/env:
        detectors: [env]
        timeout: 2s
        override: false
    transform:
        metric_statements:
            - context: datapoint
              statements:
                - set(attributes["namespace"], resource.attributes["k8s.namespace.name"])
                - set(attributes["pod"], resource.attributes["k8s.pod.name"])
                - set(attributes["deployment"], resource.attributes["k8s.deployment.name"])
exporters:
    otlp:
        # make sure this is the same hostname and port as .service (when using different namespace)
        endpoint: keda-otel-scaler.keda.svc:4317
        compression: "none"
        tls:
            insecure: true
    debug:
        verbosity: detailed
service:
    extensions:
        - health_check
    pipelines:
        metrics:
            receivers: []
            processors: [resourcedetection/env, transform]
            exporters: [debug, otlp]
extensions:
    health_check:
        endpoint: ${env:MY_POD_IP}:13133

</pre>
</div>
               </td>
          </tr>
     </tbody>
</table>

<!-- uncomment this for markdown style (use either valuesTableHtml or valuesSection)
docs: https://github.com/norwoodj/helm-docs?tab=readme-ov-file#markdown-rendering
(( template "chart.valuesSection" . )) -->

<p align="center">
  <img height="200" src="../../otel_keda-scaler.png">
</p>
