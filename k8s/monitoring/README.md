```bash
# Adiciona o repositório oficial do Prometheus (onde fica o kube-prometheus-stack)
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts

# Adiciona o repositório oficial da Grafana (onde fica o Loki)
helm repo add grafana https://grafana.github.io/helm-charts

# Adiciona o repositório oficial do OpenTelemetry
helm repo add open-telemetry https://open-telemetry.github.io/opentelemetry-helm-charts

# Atualiza o cache local com as versões mais recentes dos charts de todos os repositórios
helm repo update

```

```bash
# Instala ou atualiza o Prometheus + Grafana + Alertmanager usando seu arquivo de values
helm upgrade --install prometheus prometheus-community/kube-prometheus-stack \
  --namespace monitoring \
  --create-namespace \
  -f ./k8s/monitoring/prometheus-values.yaml

# Instala ou atualiza o Loki no mesmo namespace usando seu arquivo de values
helm upgrade --install loki grafana/loki \
  --namespace monitoring \
  -f ./k8s/monitoring/loki-values.yaml

# (Opcional) Instala ou atualiza o OpenTelemetry Collector via Helm
# Se o seu OTel estiver em manifestos YAML puros, pule este comando e use 'kubectl apply -k'
helm upgrade --install otel-collector open-telemetry/opentelemetry-collector \
  --namespace monitoring \
  -f ./k8s/monitoring/otel-values.yaml
```


```bash
# GRAFANA PASS
kubectl --namespace monitoring get secrets prometheus-grafana -o jsonpath="{.data.admin-password}" | base64 -d ; echo

```