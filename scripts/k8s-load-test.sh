#!/usr/bin/env bash

set -euo pipefail

cd "$(dirname "$0")/.."

RATE="${1:-500}"
DURATION="${2:-5m}"

if [[ ! "$RATE" =~ ^[1-9][0-9]*$ ]]; then
    echo "RATE must be a positive integer"
    exit 1
fi

if [[ ! "$DURATION" =~ ^[1-9][0-9]*[smh]$ ]]; then
    echo "Invalid duration. Example: 5m or 60s"
    exit 1
fi

NODE_IP=$(kubectl get node controlplane \
    -o jsonpath='{.status.addresses[?(@.type=="InternalIP")].address}')

BASE_URL="http://${NODE_IP}:30080"

POD_NAME="k6-${RATE}-$(date +%s)"

echo "=== Kubernetes load test ==="
echo "Target: ${BASE_URL}"
echo "Rate: ${RATE} RPS"
echo "Duration: ${DURATION}"
echo "Pod: ${POD_NAME}"

kubectl create configmap stream-load-script \
    -n default \
    --from-file=load-test.js=scripts/load-test.js \
    --dry-run=client -o yaml \
    | kubectl apply -n default -f -

kubectl create -n default -f - <<EOF
apiVersion: v1
kind: Pod
metadata:
  name: ${POD_NAME}
spec:
  restartPolicy: Never
  containers:
    - name: k6
      image: grafana/k6
      args: ["run", "/scripts/load-test.js"]
      env:
        - name: BASE_URL
          value: "${BASE_URL}"
        - name: RATE
          value: "${RATE}"
        - name: DURATION
          value: "${DURATION}"
      volumeMounts:
        - name: script
          mountPath: /scripts
          readOnly: true
  volumes:
    - name: script
      configMap:
        name: stream-load-script
EOF

echo "=== Load test results ==="

kubectl logs -n default -f "pod/${POD_NAME}" \
    --pod-running-timeout=180s

echo "=== HPA status ==="

kubectl get hpa -n default

kubectl get pods -n default \
    -l app=stream-metrics-go

echo "=== Scaling events ==="

kubectl describe hpa stream-hpa -n default | tail -15

echo "=== Test exit code ==="

for ((i=0; i<30; i++)); do
    EXIT_CODE=$(kubectl get pod "${POD_NAME}" \
        -n default \
        -o jsonpath='{.status.containerStatuses[0].state.terminated.exitCode}')

    if [[ -n "$EXIT_CODE" ]]; then
        echo "k6 exit code: ${EXIT_CODE}"
        exit "$EXIT_CODE"
    fi

    sleep 1
done

echo "Unable to determine k6 exit code"
exit 1