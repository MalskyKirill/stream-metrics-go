# Stream Metrics Go

Учебный проект «Разработка и развертывание высоконагруженного сервиса с ИИ-оптимизацией на Go в Kubernetes».

Сервис принимает поток метрик CPU и RPS, асинхронно рассчитывает скользящие средние и выявляет аномалии с помощью Z-score. Последний результат аналитики сохраняется в Redis. Статистический алгоритм не требует обучения модели машинного обучения.

- GitHub: https://github.com/MalskyKirill/stream-metrics-go
- Docker Hub: https://hub.docker.com/r/malskykirill/stream-metrics-go

## 1. Стек технологий

Go, Redis 7, Docker, Kubernetes, Helm, NGINX Ingress Controller, Metrics Server, HPA, Prometheus, Grafana, Alertmanager, k6, pprof.

## 2. Архитектура

```mermaid
flowchart TD
    C[Клиент / k6] --> I[NGINX Ingress]
    I --> S[Kubernetes Service]
    S --> A[Go Pod 1]
    S --> B[Go Pod 2 ... 5]
    A --> R[(Redis)]
    B --> R
    P[Prometheus] -. сбор метрик .-> A
    P -. сбор метрик .-> B
    K[kube-state-metrics] --> P
    P --> G[Grafana]
    P --> AM[Alertmanager]
    M[Metrics Server] --> H[HPA]
    H -. масштабирование Deployment .-> A
    H -. масштабирование Deployment .-> B
```

Внутри каждого экземпляра приложения:

1. HTTP-обработчик проверяет входной JSON и помещает событие в буферизированный канал ёмкостью 1000 элементов. При заполнении очереди возвращается HTTP 503.
2. Отдельная горутина последовательно обрабатывает события. После заполнения окна из 50 наблюдений вычисляются средние значения, стандартные отклонения и Z-score для нового события по предыдущему окну.
3. Результат сериализуется в JSON и записывается в Redis с ключом `analytics:latest` и TTL 300 секунд.
4. Prometheus собирает метрики с каждого Pod отдельно. HPA использует фактическую загрузку CPU контейнеров относительно CPU request.

Формула Z-score: `z = (x - mean) / stddev`. Аномалией считается событие, для которого `|z| > 2` хотя бы по одному показателю. При практически нулевом стандартном отклонении применяется отдельная проверка отклонения от среднего.

## 3. HTTP API

| Метод | Путь | Назначение |
|---|---|---|
| GET | `/health` | Проверка доступности HTTP-сервиса |
| POST | `/analyze` | Приём метрики для асинхронной обработки |
| GET | `/latest` | Получение последнего сохранённого результата аналитики |
| GET | `/metrics` | Метрики Prometheus |

Пример запроса:

```bash
curl -i -X POST http://localhost:8080/analyze \
  -H 'Content-Type: application/json' \
  -d '{"timestamp":"2026-12-09T12:00:00Z","cpu":45,"rps":500}'
```

Пример успешного ответа: HTTP `202 Accepted`, `{"status":"accepted"}`.

CPU должен находиться в диапазоне от 0 до 100, RPS — находиться в диапазоне от 0 до 1 000 000 000 (NaN и Inf отклоняются), timestamp — ненулевым. Некорректные данные отклоняются с HTTP 400; превышение лимита тела запроса может привести к HTTP 413. HTTP 202 подтверждает постановку в очередь, а не завершение аналитики. `/latest` возвращает HTTP 404, если результата пока нет, или HTTP 503 при ошибке чтения Redis.

## 4. Локальный запуск

### 4.1. Через Docker

Требуется запущенный Docker. Команды рассчитаны на чистую локальную среду; если сеть или контейнеры с указанными именами уже существуют, используйте их либо удалите только ненужные старые контейнеры.

```bash
docker network create stream-network

docker run -d --name stream-redis \
  --network stream-network \
  -p 127.0.0.1:6379:6379 \
  redis:7-alpine \
  redis-server --maxmemory 64mb --maxmemory-policy allkeys-lru

docker run -d --name stream-app \
  --network stream-network \
  -p 127.0.0.1:8080:8080 \
  -e REDIS_ADDR=stream-redis:6379 \
  malskykirill/stream-metrics-go:1.2

curl -i http://localhost:8080/health
```

Образ `1.2` опубликован для `linux/amd64` и `linux/arm64`. Версия `1.0` сохранена как сборка, использованная в нагрузочных экспериментах Kubernetes; `1.1` добавила pprof, а `1.2` исправляет переполнение RPS. Версия 1.2 проверена локально, в том числе два запроса с RPS = 1e308 (HTTP 400) и корректный запрос (HTTP 202).

### 4.2. Из исходного кода

Требуются Git, Go версии, указанной в `go.mod`, и доступный Redis. При разработке использовался Go 1.26.

```bash
git clone https://github.com/MalskyKirill/stream-metrics-go.git
cd stream-metrics-go

go mod download

go test ./...

REDIS_ADDR=localhost:6379 go run .
```

Если контейнер `stream-app` уже занимает порт 8080, остановите его перед запуском Go из исходников.

### 4.3. Проверка аналитики

Для получения первого результата необходимо отправить не менее 51 события. Следующий пример формирует окно из чередующихся значений CPU и RPS и затем отправляет аномальное событие:

```bash
for i in $(seq 1 50); do
  if [ $((i % 2)) -eq 0 ]; then
    cpu=40; rps=400
  else
    cpu=60; rps=600
  fi
  curl -fsS -X POST http://localhost:8080/analyze \
    -H 'Content-Type: application/json' \
    -d "{\"timestamp\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\",\"cpu\":$cpu,\"rps\":$rps}" >/dev/null
done

curl -fsS -X POST http://localhost:8080/analyze \
  -H 'Content-Type: application/json' \
  -d "{\"timestamp\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\",\"cpu\":90,\"rps\":1500}"

sleep 1
curl -fsS http://localhost:8080/latest
```

На новом экземпляре после указанного окна ожидаются средние CPU = 50 и RPS = 500, стандартные отклонения 10 и 100, Z-score = 4 и 10 для последнего события. Из-за асинхронной обработки при необходимости повторите GET `/latest` после опустошения очереди.

## 5. Развёртывание в Kubernetes

Эксперименты проводились в Killercoda на двух нодах с 2 ГБ RAM каждая. Для учебного стенда необходимы работающий Kubernetes-кластер, `kubectl`, Helm, Git и Bash.

```bash
git clone https://github.com/MalskyKirill/stream-metrics-go.git
cd stream-metrics-go
bash scripts/deploy.sh --killercoda
```

Скрипт предназначен именно для учебного окружения Killercoda. Он устанавливает Redis, Go-приложение, NGINX Ingress, Metrics Server, HPA и стек мониторинга.

| Параметр | Конфигурация |
|---|---|
| Go Deployment | 2 реплики при запуске |
| CPU request / limit | 50m / 500m |
| Memory request / limit | 64Mi / 128Mi |
| HPA | 2–5 реплик, целевой CPU 70% |
| Redis | standalone, maxmemory 64 MiB, allkeys-lru |
| NGINX | NodePort 30080 |
| Prometheus | сбор метрик каждые 15 секунд, хранение 2 часа |
| Grafana | 3 автоматически загружаемых дашборда |

Проверка:

```bash
kubectl get pods,svc,ingress,hpa -n default
kubectl get pods,svc -n monitoring
kubectl top pods

NODE_IP=$(kubectl get node controlplane \
  -o jsonpath='{.status.addresses[?(@.type=="InternalIP")].address}')
curl -i "http://$NODE_IP:30080/health"
```

Версии Helm-чартов в скрипте: Redis 20.11.3, NGINX Ingress 2.9.1, Prometheus 31.0.2, Grafana 14.6.1. Metrics Server и образ k6 используют незакреплённые версии. Команды развёртывания были использованы на учебном стенде, но автоматизированный скрипт целиком на новом кластере отдельно не проверялся. Обновлённые Redis values и образ 1.2 не проходили повторный нагрузочный эксперимент в Kubernetes.

**Ограничения безопасности:** на стенде отключены аутентификация Redis, проверка TLS-сертификатов Kubelet и HTTPS-перенаправление Ingress. Используется архивный образ Bitnami Redis. Постоянное хранилище Redis и мониторинга отключено. Эти настройки предназначены только для временной лабораторной среды, а не для production.

## 6. Мониторинг

Откройте отдельные терминалы в окружении Kubernetes:

```bash
kubectl port-forward -n monitoring svc/prometheus-server 9090:80 --address 0.0.0.0
```

```bash
kubectl port-forward -n monitoring svc/grafana 3000:80 --address 0.0.0.0
```

В Killercoda откройте соответствующие порты через меню доступа к трафику. На обычном локальном кластере для безопасности используйте стандартную привязку port-forward к localhost (без `--address 0.0.0.0`).

Пароль Grafana генерируется при установке:

```bash
kubectl get secret grafana -n monitoring \
  -o jsonpath='{.data.admin-password}' | base64 -d
echo
```

Логин: `admin`. Не публикуйте пароль.

В папке `Stream Metrics` находятся дашборды:

- **01. Throughput and Scaling** — HTTP RPS, скорость обработки событий, доступные реплики, размер очереди.
- **02. HTTP Latency** — p95 и средняя задержка HTTP-обработчика Go.
- **03. Statistical Analytics** — количество и доля аномалий, скользящие средние CPU и RPS.

Prometheus: на странице `/targets` проверьте состояние `UP` у всех экземпляров `stream-metrics-go`.

Примеры PromQL:

```promql
sum(rate(http_requests_total{route="/analyze"}[1m]))
```

```promql
histogram_quantile(0.95, sum by (le) (rate(http_request_duration_seconds_bucket{route="/analyze"}[1m]))) * 1000
```

```promql
100 * sum(rate(anomalies_total[1m])) / sum(rate(metrics_analyzed_total[1m]))
```

Правило `HighAnomalyRate` срабатывает при оценке более 5 аномалий за минуту:

```promql
sum(increase(anomalies_total{job="stream-metrics-go"}[1m])) > 5
```

Для воспроизведения оповещения на фоне обычного нагрузочного теста отправьте дополнительные аномальные события из отдельного терминала стенда:

```bash
NODE_IP=$(kubectl get node controlplane \
  -o jsonpath='{.status.addresses[?(@.type=="InternalIP")].address}')
for i in $(seq 1 60); do
  curl -fsS -X POST "http://$NODE_IP:30080/analyze" \
    -H 'Content-Type: application/json' \
    -d "{\"timestamp\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\",\"cpu\":90,\"rps\":1500}"
  sleep 1
done
```

Проверьте Prometheus `/alerts` и получение оповещения в Alertmanager:

```bash
AM_IP=$(kubectl get svc prometheus-alertmanager -n monitoring \
  -o jsonpath='{.spec.clusterIP}')
curl -fsS "http://$AM_IP:9093/api/v2/alerts"
```

В эксперименте `HighAnomalyRate` достиг состояния FIRING, при этом Alertmanager подтвердил состояние active. Внешний канал доставки уведомлений не настраивался.

## 7. Тестирование и результаты

### 7.1. Модульные тесты

```bash
go test -count=1 ./...
go test -race ./...
```

На синтетической выборке из 1000 оцениваемых событий после прогрева окна (50 событий, seed 42, доля заданных аномалий 5%) получены следующие показатели:

| Показатель | Результат |
|---|---:|
| Accuracy | 99,70% |
| False positive rate | 0,32% |
| Recall | 100% |
| Precision | 94,34% |
| Точность прогноза CPU и RPS | 93,90% для каждого показателя |

Матрица ошибок: TP = 50, TN = 947, FP = 3, FN = 0. Точность прогноза здесь определяется как доля оценок, укладывающихся в 20% относительной ошибки. Результаты относятся к синтетическому сценарию и не подтверждают такую же точность на произвольных реальных данных.

### 7.1.1. Регрессия: переполнение RPS

Два события с `rps=1e308` в старой версии могли переполнить накопленную сумму `float64`, нарушить расчёт среднего и дисперсии и вызвать ошибку сериализации JSON. В версии 1.2 введён прикладной предел `MaxRPS = 1_000_000_000`; неконечные и выходящие за диапазон значения отклоняются до помещения события в очередь.

```bash
go test -v -run '^TestAnalyzeRPSValidation$'
go test -race -count=1 ./...
```

Семь под-тестов прошли. При интеграционной проверке после прогрева окна из 50 событий оба запроса с RPS = 1e308 вернули 400, обычное событие — 202. Новый результат `/latest` содержал средние CPU/RPS 50/500, стандартные отклонения 10/100 и нулевой Z-score RPS. В опубликованном образе 1.2 дополнительно проверены HTTP-статусы.

### 7.2. Локальная нагрузка (macOS, Docker Desktop)

Запуск из корня проекта:

```bash
docker run --rm \
  -e BASE_URL=http://host.docker.internal:8080 \
  -e RATE=500 -e DURATION=5m \
  -v "$PWD/scripts:/scripts:ro" \
  grafana/k6 run /scripts/load-test.js
```

Для второго теста установите `RATE=1050` и `DURATION=1m`.

| Показатель | 500 RPS, 5 мин | 1050 RPS, 1 мин |
|---|---:|---:|
| Фактический RPS | 500,01 | 1050,03 |
| Принятые события | 149 997 | 63 003 |
| Пропущенные итерации | 4 | 0 |
| HTTP-ошибки | 0% | 0% |
| p95 HTTP latency | 0,7816 мс | Не зафиксирован в итоговом скриншоте |

В первом локальном тесте не выполнен строгий порог нулевых пропусков. В финальном тесте 1050 RPS пропусков не было; целевой throughput достигнут. Полные показатели HTTP latency финального прогона не восстановлены, поэтому не подменяются значением `iteration_duration`.

### 7.3. Нагрузка в Kubernetes (Killercoda)

```bash
bash scripts/k8s-load-test.sh 500 5m
bash scripts/k8s-load-test.sh 1050 3m
```

Скрипт запускает k6 внутри кластера, направляет запросы через NGINX Ingress и выводит логи и события масштабирования. Ненулевой код завершения k6 означает, что пороги теста нарушены либо произошла ошибка. Для наблюдения за масштабированием можно параллельно запустить `kubectl get hpa -n default -w`.

| Показатель | Цель 500 RPS | Цель 1050 RPS |
|---|---:|---:|
| Длительность | 5 мин | 3 мин |
| Фактический RPS | 479,66 | 857,09 |
| HTTP-запросы | 143 901 | 154 338 |
| Успешные проверки HTTP 202 | 143 337 | 154 120 |
| HTTP-ошибки (вывод k6) | 0,39% | 0,14% |
| Средняя задержка | 61,90 мс | 136,05 мс |
| p95 HTTP latency | 273,36 мс | 481,52 мс |
| Пропущенные итерации | 6 100 | 34 666 |
| Максимум реплик | 5 | 5 |

HPA автоматически увеличил число реплик с 2 до 4, затем до 5. При снижении нагрузки наблюдалось уменьшение до 3 реплик и последующее увеличение до 5. События `SuccessfulRescale` подтвердили работу контроллера. Зафиксировано достижение максимального числа реплик (`ScalingLimited=True`).

В обоих сценариях доля HTTP-ошибок ниже 1% среди отправленных запросов, но пороги p95 < 50 мс и нулевых пропущенных итераций не выполнены. В распределённом стенде не удалось достичь 1000 RPS. Ограничения ресурсов двух нод, совместное размещение k6 и сервиса, предел в 300 виртуальных пользователей и сетевые накладные расходы являются возможными причинами; основной источник задержек отдельно не изолировался. Измеренная в Grafana задержка Go-обработчика (около 0,95–0,97 мс по p95) не равна клиентской HTTP latency k6 и не включает весь путь запроса.

## 8. Профилирование и Redis

### 8.1. pprof

Профилирование отключено по умолчанию и включается только переменной `PPROF_ENABLED=true`. Диагностический сервер привязан к `127.0.0.1:6060` и не публикуется через Ingress.

Для локальной диагностики остановите контейнер приложения, оставив Redis работающим, и запустите:

```bash
PPROF_ENABLED=true REDIS_ADDR=localhost:6379 go run .
```

Во время нагрузки (в другом терминале):

```bash
curl -fsS 'http://localhost:6060/debug/pprof/profile?seconds=30' -o /tmp/cpu.pprof
curl -fsS http://localhost:6060/debug/pprof/heap -o /tmp/heap.pprof

go tool pprof -top /tmp/cpu.pprof
go tool pprof -top /tmp/heap.pprof
go tool pprof -top -alloc_space /tmp/heap.pprof
```

В локальном эксперименте продолжительностью 30,14 с суммарное CPU-время составило 5,50 с. В профиле преобладали системные вызовы и функции Go Runtime. Оценка `inuse_space` выросла примерно с 2,00 до 7,67 МиБ; `alloc_space` составил 241,11 МиБ с момента запуска. Heap-профиль не показывает полную память процесса, а накопленные аллокации не являются одновременно занятой памятью. В числе источников аллокаций — обработка HTTP, JSON и метрики Prometheus.

### 8.2. Redis eviction policy

Локальная настройка проверена командами:

```bash
docker exec stream-redis redis-cli CONFIG GET 'maxmemory*'
docker exec stream-redis redis-cli INFO memory
```

Установлены `maxmemory=67108864` (64 МиБ), `maxmemory-policy=allkeys-lru`, TTL результатов — 300 секунд. При измерении Redis использовал около 1,19 МиБ, вытеснений не было. Настройки также добавлены в `k8s/redis-values.yaml`. Поскольку сервис использует один ключ для последнего результата, обычная нагрузка не приводит к достижению лимита памяти; фактическое вытеснение специально не тестировалось.

### 8.3. Эффективность кэширования

```bash
REDIS_ADDR=localhost:6379 go test \
  -run '^$' -bench '^BenchmarkAnalyticsCache$' \
  -benchmem -benchtime=2s -count=5
```

Бенчмарк сравнивает чтение готового JSON из Redis с экспериментальной моделью чтения исходного окна из Redis, десериализации, повторного расчёта и сериализации результата. Перед измерениями проверяется совпадение результатов. Оба сценария используют один Redis и одинаковые исходные метрики. Медианы пяти измерений:

| Показатель | Без кэша результата | С кэшем результата | Снижение |
|---|---:|---:|---:|
| Время операции | 532 085 ns/op | 390 294 ns/op | 26,65% |
| Выделение памяти | 10 788 B/op | 956 B/op | 91,14% |
| Аллокации | 33 allocs/op | 14 allocs/op | 57,58% |

Целевое снижение времени операции на 20% достигнуто в рамках этой модели. Бенчмарк не измеряет полную HTTP-задержку и не сравнивает две рабочие конфигурации сервиса: сценарий повторного расчёта создан только для эксперимента.

### 8.4. Сравнение кэширования по HTTP

Дополнительный эксперимент от 10.12.2026 сравнивает два режима `GET /latest` на отдельном тестовом сервере (`cache_http_test.go`). В режиме `without` исходное окно читается из Redis и аналитика пересчитывается; в режиме `with` из Redis возвращается готовый JSON. Оба режима используют одинаковые данные, проверяется побайтовое совпадение ответов. Эксперимент не входит в рабочий Docker-образ.

Запуск на MacBook (в отдельном терминале, при остановленном основном приложении):

```bash
docker run -d --rm --name stream-redis-http \
  -p 127.0.0.1:6380:6379 redis:7-alpine
HTTP_CACHE_EXPERIMENT=1 REDIS_ADDR=localhost:6380 \
  go test -v -run '^TestHTTPCacheExperiment$' -count=1 -timeout=20m
```

Во втором терминале (из корня проекта):

```bash
mkdir -p /tmp/cache-http-results
i=0
for mode in without with with without without with; do
  i=$((i + 1))
  docker run --rm -e MODE="$mode" -e RATE=500 -e DURATION=60s \
    -e BASE_URL=http://host.docker.internal:8081 \
    -v "$PWD/scripts:/scripts:ro" grafana/k6 run --quiet /scripts/cache-http-test.js \
    > "/tmp/cache-http-results/${i}-${mode}.txt" 2>&1
  echo "k6 exit code: $?"
  sleep 5
done
```

После тестов остановите тестовый сервер через Ctrl+C и выполните `docker stop stream-redis-http`. Используйте отдельный Redis: тест записывает ключ `analytics:latest`.

Условия: Apple M1, 500 RPS, 60 с на прогон, 300 VU, по три прогона каждого режима. Результаты:

| Прогон | Режим | RPS | Avg, мс | p95, мс | Ошибки |
|---|---|---:|---:|---:|---:|
| 1 | Без кэша | 500,00 | 3,07 | 2,61 | 26 |
| 2 | С кэшем | 500,01 | 1,18 | 1,48 | 0 |
| 3 | С кэшем | 500,17 | 1,17 | 1,53 | 0 |
| 4 | Без кэша | 499,86 | 1,28 | 1,55 | 0 |
| 5 | Без кэша | 500,00 | 1,16 | 1,50 | 0 |
| 6 | С кэшем | 500,01 | 1,20 | 1,53 | 0 |

| Показатель | Без кэша | С кэшем | Снижение |
|---|---:|---:|---:|
| RPS (медиана) | 500,00 | 500,01 | — |
| Avg HTTP latency (медиана), мс | 1,28 | 1,18 | 7,81% |
| p95 HTTP latency (медиана), мс | 1,55 | 1,53 | 1,29% |
| Запросы | 90 003 | 90 003 | — |
| Ошибки | 26 (0,0289%) | 0 | — |
| Пропущенные итерации | 0 | 0 | — |

Всего 180 006 HTTP-запросов. Первый прогон не исключён из измерений. Снижение на 20% для HTTP не достигнуто: HTTP-стек и сетевые расходы присутствуют в обоих режимах, а окно из 50 событий вычисляется быстро. Разница p95 в 0,02 мс невелика относительно вариативности измерений. Таблица содержит медианы показателей трёх прогонов, а не объединённые перцентили. Результат относится к контролируемому локальному HTTP-эксперименту, не к Kubernetes.

## 9. Структура репозитория

```text
stream-metrics-go/
├── main.go                    # запуск и graceful shutdown
├── metric.go                  # модель входных данных
├── handler.go                 # HTTP API и валидация
├── worker.go                  # асинхронная обработка
├── window.go                  # скользящее окно
├── analytics.go               # StdDev и Z-score
├── redis.go                   # сохранение и чтение аналитики
├── prometheus.go              # метрики приложения
├── pprof.go                   # диагностический сервер
├── analytics_test.go
├── window_test.go
├── handler_test.go
├── cache_http_test.go
├── cache_benchmark_test.go
├── go.mod
├── go.sum
├── Dockerfile
├── .dockerignore
├── .gitignore
├── k8s/
│   ├── configmap.yaml
│   ├── deployment.yaml
│   ├── service.yaml
│   ├── redis-values.yaml
│   ├── ingress.yaml
│   ├── hpa.yaml
│   ├── prometheus-values.yaml
│   ├── grafana-values.yaml
│   └── grafana-dashboards.json
├── scripts/
│   ├── load-test.js
│   ├── cache-http-test.js
│   ├── deploy.sh
│   └── k8s-load-test.sh
└── README.md
```

## 10. Ограничения и выводы

- Скользящее окно локально для каждого Pod. Единого глобального окна между репликами нет; общий ключ Redis хранит результат последней успешной записи.
- Очередь в памяти не обеспечивает гарантированной доставки при аварийном завершении процесса. Graceful shutdown предназначен для штатной остановки с обработкой ожидающих событий.
- Redis используется как хранилище последнего результата, а не долговременный архив исходных метрик.
- Локальная производительность превысила 1000 RPS. В учебном Kubernetes-кластере подтвердились работоспособность мониторинга, автомасштабирование и оповещения, но целевые throughput и p95 не достигнуты.
- Кэширование в сравнительном бенчмарке сократило время операции на 26,65%. При 500 RPS в отдельном HTTP-эксперименте средняя задержка снизилась на 7,81%, p95 — на 1,29%; цель 20% по HTTP не подтверждена.
- В версии 1.2 добавлена защита от переполнения RPS; регрессионные и локальные HTTP-проверки прошли.

Проект демонстрирует асинхронную обработку потока, статистическое обнаружение аномалий, развёртывание в Kubernetes и экспериментальную оценку производительности распределённого сервиса.
