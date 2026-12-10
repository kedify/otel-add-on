#!/bin/bash
DIR="${DIR:-$( cd "$( dirname "${BASH_SOURCE[0]}" )" && pwd )}"

command -v figlet &> /dev/null && {
  __wid=$(/usr/bin/tput cols) && _wid=$(( __wid < 155 ? __wid : 155 ))
  figlet -w${_wid} OTel Operator + multiple collectors
}
echo "Scaling pipeline with ML-DSA-87 authenticated gRPC:"
cat ${DIR}/architecture.ascii
set -e

# setup helm repos
helm repo add open-telemetry https://open-telemetry.github.io/opentelemetry-helm-charts
helm repo add kedify https://kedify.github.io/charts
helm repo add prometheus https://prometheus-community.github.io/helm-charts
helm repo add grafana https://grafana.github.io/helm-charts
helm repo add jetstack https://charts.jetstack.io
helm repo update open-telemetry kedify prometheus grafana jetstack

# setup cluster
k3d cluster delete pipelines-tls &> /dev/null
k3d cluster create pipelines-tls -p "8080:31197@server:0" -p "8081:31196@server:0" -p "8082:31195@server:0"

# Import the binary from this checkout so the chart and its TLS policy match.
repo_root=$(cd "${DIR}/../.." && pwd)
docker build -t otel-add-on:pipelines-tls "${repo_root}"
k3d image import otel-add-on:pipelines-tls --cluster pipelines-tls

# deploy stuff
kubectl create ns app
kubectl create ns observability
kubectl create ns keda
# cert-manager & trust-manager
helm upgrade -i --create-namespace -n cert-manager cert-manager oci://quay.io/jetstack/charts/cert-manager --version v1.22.0-alpha.0 \
  --set crds.enabled=true --set featureGates=MLDSAPrivateKeys=true \
  --set webhook.featureGates=MLDSAPrivateKeys=true --wait --timeout=10m
# https://github.com/cert-manager/trust-manager/blob/main/deploy/charts/trust-manager/values.yaml
helm upgrade -i --create-namespace -n cert-manager trust-manager jetstack/trust-manager \
 --set crds.enabled=true \
 --set secretTargets.enabled=true \
 --set secretTargets.authorizedSecretsAll=true \
 --wait --timeout=10m

# certs
kubectl apply -f "${DIR}/certs.yaml"
kubectl wait --for=condition=Ready --timeout=300s -n keda certificate/keda-otel-scaler-cert
kubectl wait --for=condition=Ready --timeout=300s -n observability certificate/router-collector-cert
kubectl wait --for=condition=Ready --timeout=300s -n observability certificate/prometheus-cert
kubectl wait --for=condition=Ready --timeout=300s -n app certificate/sidecar-collector-cert
kubectl wait --for=condition=Synced --timeout=300s bundle/keda-otel-root-ca-bundle

# KEDA
helm upgrade -i keda kedify/keda --namespace keda --create-namespace --version v2.21.1-0 \
  -f "${DIR}/keda-values.yaml" \
  --set certificates.certManager.enabled=true \
  --set certificates.certManager.issuer.generate=true \
  --set certificates.certManager.generateCA=true
# prometheus
helm upgrade -i --create-namespace -n observability prometheus prometheus/prometheus --version 31.0.2 -f "${DIR}/prometheus-values.yaml"
# grafana
helm upgrade -i --create-namespace -n observability grafana grafana/grafana -f ${DIR}/grafana-values.yaml

# KEDA Scaler & OTel collectors
helm dependency build "${repo_root}/helmchart/otel-add-on"
helm upgrade -i keda-otel-scaler -nkeda "${repo_root}/helmchart/otel-add-on" -f "${DIR}/scaler-pipelines-tls-values.yaml" \
  --set image.repository=otel-add-on --set image.tag=pipelines-tls --set image.pullPolicy=Never


[ "x${SETUP_ONLY}" = "xtrue" ] && exit 0
# wait for components
for d in \
  keda-operator \
  keda-operator-metrics-apiserver \
  otel-operator \
  keda-otel-scaler ; do
    kubectl rollout status -n keda --timeout=600s deploy/${d}
  done
kubectl rollout status -n observability --timeout=600s \
  deploy/router-collector \
  deploy/grafana
kubectl create cm nginx-dashboard -nobservability --from-file=${DIR}/grafana-dashboard.json
kubectl label -nobservability cm nginx-dashboard --overwrite grafana_dashboard=true

# prometheus & grafana helm chart do not allow setting fixed node port
kubectl patch service prometheus-server \
  -n observability --type='json' \
  -p='[{"op":"replace","path":"/spec/ports/0/nodePort","value":31196}]'
kubectl patch service grafana \
  -n observability --type='json' \
  -p='[{"op":"replace","path":"/spec/ports/0/nodePort","value":31195}]'

# nginx workload
kubectl apply -n app -f ${DIR}/workload.yaml
kubectl rollout status -n observability --timeout=600s deploy/prometheus-server

# SO
kubectl apply -f "${DIR}/so.yaml"
kubectl wait -n app --for=condition=Ready --timeout=300s scaledobject/nginx

cat <<USAGE
🚀
Continue with:
# nginx app
open http://localhost:8080

# Prometheus UI (requires ML-DSA support and trust in the demo CA)
open https://localhost:8081

# grafana dashboard
open http://localhost:8082/dashboards

# check collectors
k get otelcol -A

# check certs
k get cert -A -owide

# create traffic
(hey -z 30s http://localhost:8080 &> /dev/null)&

# check how it scales out
k get hpa -A && k get so -A

# inspect the public scaler certificate (OpenSSL 3.5+)
kubectl -n keda get secret keda-otel-scaler-cert-secret -o jsonpath='{.data.tls\.crt}' | openssl base64 -d -A | openssl x509 -noout -text | grep 'Signature Algorithm'

# force cert rotations
cmctl renew -A --all

🚀
USAGE

# k3d cluster delete pipelines-tls
