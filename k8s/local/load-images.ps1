$ErrorActionPreference = 'Stop'
$node = 'observability-control-plane'
$images = @(
    'obs/anomaly-detection:latest',
    'obs/dashboard:latest',
    'obs/ecommerce-ui:latest',
    'obs/log-processing:latest',
    'obs/metrics-aggregation:latest',
    'obs/order-service:latest',
    'obs/payment-service:latest',
    'obs/product-service:latest',
    'obs/query-api:latest',
    'obs/telemetry-ingestion:latest',
    'obs/user-service:latest'
)
$archive = Join-Path $env:TEMP ('observability-kind-images-' + [guid]::NewGuid().ToString('N') + '.tar')
$containerArchive = '/root/observability-kind-images.tar'

try {
    foreach ($image in $images) {
        docker image inspect $image *> $null
        if ($LASTEXITCODE -ne 0) {
            throw "Build the local project image first. Missing $image"
        }
    }
    docker save --output $archive $images
    if ($LASTEXITCODE -ne 0) { throw 'docker save failed.' }
    docker cp $archive ($node + ':' + $containerArchive)
    if ($LASTEXITCODE -ne 0) { throw 'Could not copy the images into the Kind node.' }
    docker exec $node ctr --namespace k8s.io images import --all-platforms $containerArchive
    if ($LASTEXITCODE -ne 0) { throw 'Could not import the project images into Kind.' }
    docker exec $node crictl images
}
finally {
    Remove-Item -LiteralPath $archive -Force -ErrorAction SilentlyContinue
    docker exec $node rm -f $containerArchive 2>$null | Out-Null
}
