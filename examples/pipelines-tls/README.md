# Scaling nginx with ML-DSA-87 authenticated TLS

Each nginx pod has an OpenTelemetry Collector sidecar. It sends metrics to a router Collector, which forwards nginx scaling metrics to the external scaler and writes the full stream to Prometheus.

| Connection | TLS policy |
| --- | --- |
| Sidecar → router → scaler | Each OTLP hop requires TLS 1.3, a verified server name and a client certificate from the example's ML-DSA-87 CA. The stock Collector is configured for ECDHE P-384. |
| KEDA → scaler | KEDA verifies the scaler’s ML-DSA-87 identity using the public CA from a TriggerAuthentication. The scaler permits ML-KEM-1024, the P-384/ML-KEM-1024 hybrid and ECDHE P-384. |
| nginx status, Prometheus remote write, Grafana and browser access | These demo endpoints use HTTP. |

ML-DSA protects **authentication**. The two P-384-only OTLP hops still use classical **key exchange** and lack protection against later quantum decryption of recorded traffic. The released Collector cannot configure the P-384/ML-KEM-1024 hybrid or standalone ML-KEM-1024. The example uses its existing ML-DSA support and excludes P-256 and X25519 on all three gRPC links. [Upstream Collector group support](https://github.com/open-telemetry/opentelemetry-collector/pull/16148)

## Run

```bash
./setup.sh
```

The script recreates the local `pipelines-tls` k3d cluster and imports a scaler image built from this checkout. It installs Collector 0.166.0, Kedify KEDA v2.21.1-0 and cert-manager v1.22.0-alpha.0. ML-DSA issuance requires the alpha `MLDSAPrivateKeys` gate on both the controller and webhook. cert-manager rotates the leaf certificates. The demo limits the KEDA operator’s system trust to the distributed public CA. After replacing the root, restart the router, sidecars and KEDA operator to reload their trust bundles. [cert-manager implementation](https://github.com/cert-manager/cert-manager/pull/9469)

To check the issued identity and the KEDA connection, inspect the **public certificate** and wait for the ScaledObject to become ready. OpenSSL 3.5 or later recognizes ML-DSA-87.

```bash
kubectl -n keda get secret keda-otel-scaler-cert-secret -o jsonpath='{.data.tls\.crt}' |
  openssl base64 -d -A | openssl x509 -noout -text | grep -E 'Signature Algorithm|Public Key Algorithm'
kubectl -n app wait --for=condition=Ready scaledobject/nginx --timeout=300s
```

![Pipeline architecture](./architecture.svg)
