#!/usr/bin/env bash

set -euo pipefail

cd "$(dirname "$0")/.."

if [[ "${1:-}" != "--killercoda" ]]; then
    echo "Usage: bash scripts/deploy.sh --killercoda"
    exit 1
fi

echo "=== Kubernetes context ==="
kubectl config current-context
kubectl get nodes

echo "=== Helm repositories ==="

helm repo add prometheus-community \
    https://prometheus-community.github.io/helm-charts \
    --force-update

helm repo add grafana-community \
    https://grafana-community.github.io/helm-charts \
    --force-update

helm repo update

echo "=== Installing Redis ==="

helm upgrade --install redis \
    oci://registry-1.docker.io/bitnamicharts/redis \
    --version 20.11.3 \
    --namespace default \
    -f k8s/redis-values.yaml \
    --wait --timeout 5m

echo "=== Deploying Go application ==="

kubectl apply -n default \
    -f k8s/configmap.yaml \
    -f k8s/deployment.yaml \
    -f k8s/service.yaml

kubectl rollout status \
    deployment/stream-metrics-go \
    -n default --timeout=180s

echo "=== Installing NGINX Ingress ==="

helm upgrade --install nginx-ingress \
    oci://ghcr.io/nginx/charts/nginx-ingress \
    --version 2.9.1 \
    --namespace nginx-ingress \
    --create-namespace \
    --set controller.service.type=NodePort \
    --set controller.service.httpPort.nodePort=30080 \
    --set controller.allowEmptyIngressHost=true \
    --set controller.enableCustomResources=false \
    --wait --timeout 5m

kubectl apply -n default -f k8s/ingress.yaml

echo "=== Installing Metrics Server ==="

kubectl apply -f \
    https://github.com/kubernetes-sigs/metrics-server/releases/latest/download/components.yaml

if ! kubectl get deployment metrics-server \
    -n kube-system \
    -o jsonpath='{.spec.template.spec.containers[0].args[*]}' \
    | grep -q -- '--kubelet-insecure-tls'; then

    kubectl patch deployment metrics-server \
        -n kube-system \
        --type=json \
        -p='[{"op":"add","path":"/spec/template/spec/containers/0/args/-","value":"--kubelet-insecure-tls"}]'
fi

kubectl rollout status deployment/metrics-server \
    -n kube-system --timeout=180s

kubectl wait \
    --for=condition=Available \
    apiservice/v1beta1.metrics.k8s.io \
    --timeout=120s

echo "=== Configuring HPA ==="

kubectl apply -n default -f k8s/hpa.yaml

echo "=== Installing Prometheus and Alertmanager ==="

helm upgrade --install prometheus \
    prometheus-community/prometheus \
    --version 31.0.2 \
    --namespace monitoring \
    --create-namespace \
    -f k8s/prometheus-values.yaml \
    --wait --timeout 5m

echo "=== Installing Grafana ==="

helm upgrade --install grafana \
    grafana-community/grafana \
    --version 14.6.1 \
    --namespace monitoring \
    -f k8s/grafana-values.yaml \
    -f k8s/grafana-dashboards.json \
    --wait --timeout 5m

echo "=== Deployment results ==="

kubectl get pods,svc,ingress,hpa -n default

kubectl get pods,svc -n monitoring

echo "=== Deployment completed ==="