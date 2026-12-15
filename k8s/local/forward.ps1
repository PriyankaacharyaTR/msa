param(
    [string]$Context = 'kind-observability'
)

$ErrorActionPreference = 'Stop'
$kubectl = (Get-Command kubectl -ErrorAction Stop).Source
$services = [ordered]@{
    'ecommerce-ui' = '9005:9005'
    'dashboard' = '8085:8085'
    'grafana' = '3000:3000'
    'prometheus' = '9090:9090'
    'rabbitmq' = '15672:15672'
    'loki' = '3100:3100'
    'tempo' = '3200:3200'
    'telemetry-ingestion' = '8080:8080'
    'log-processing' = '8081:8081'
    'metrics-aggregation' = '8082:8082'
    'anomaly-detection' = '8083:8083'
    'query-api' = '8084:8084'
    'cadvisor' = '8086:8080'
    'user-service' = '9001:9001'
    'product-service' = '9002:9002'
    'order-service' = '9003:9003'
    'payment-service' = '9004:9004'
    'otel-collector' = '4317:4317 4318:4318 8888:8888 8889:8889'
    'vector' = '8686:8686'
}

& $kubectl --context $Context --namespace observability get services -o name | Out-Null
if ($LASTEXITCODE -ne 0) { throw "Cannot access observability services in $Context" }

$ports = @($services.Values -split ' ' | ForEach-Object { [int]($_ -split ':')[0] })
$usedPorts = Get-NetTCPConnection -State Listen -LocalPort $ports -ErrorAction SilentlyContinue
if ($usedPorts) {
    $busy = ($usedPorts.LocalPort | Sort-Object -Unique) -join ', '
    throw "Local ports already in use: $busy. Stop the existing forwards or Compose stack before continuing."
}

foreach ($service in $services.GetEnumerator()) {
    $arguments = @('--context', $Context, '--namespace', 'observability', 'port-forward',
        '--address', '127.0.0.1', "service/$($service.Key)") + ($service.Value -split ' ')
    $process = Start-Process -FilePath $kubectl -ArgumentList $arguments -WindowStyle Hidden -PassThru
    [pscustomobject]@{ Service = $service.Key; Ports = $service.Value; PID = $process.Id }
}
