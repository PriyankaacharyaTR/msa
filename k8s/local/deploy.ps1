param(
    [string]$Context = 'kind-observability'
)

$ErrorActionPreference = 'Stop'
$kubectl = (Get-Command kubectl -ErrorAction Stop).Source

& $kubectl --context $Context get nodes
if ($LASTEXITCODE -ne 0) {
    throw "Kind context '$Context' is unavailable. Start Docker Desktop and select the Kind context."
}

# This overlay reads sibling manifests and configs outside k8s/local.
# Render with local file loading enabled, then apply the rendered resources.
$manifest = & $kubectl kustomize --load-restrictor=LoadRestrictionsNone $PSScriptRoot
if ($LASTEXITCODE -ne 0) {
    throw 'Could not render the local Kind deployment.'
}

$manifest | & $kubectl --context $Context apply -f -
if ($LASTEXITCODE -ne 0) {
    throw 'Could not apply the observability platform to Kind.'
}

# Apply does not prune deleted Kustomize resources. Remove the old autoscaler
# so it cannot scale the local, single-node telemetry deployment back up.
& $kubectl --context $Context --namespace observability delete hpa telemetry-ingestion-hpa --ignore-not-found
if ($LASTEXITCODE -ne 0) {
    throw 'Could not remove the obsolete telemetry autoscaler.'
}

& $kubectl --context $Context --namespace observability rollout status statefulset/rabbitmq --timeout=240s
if ($LASTEXITCODE -ne 0) {
    throw 'RabbitMQ did not become ready. Inspect its pod events and logs.'
}

& $kubectl --context $Context --namespace observability wait --for=condition=available deployment --all --timeout=240s
if ($LASTEXITCODE -ne 0) {
    throw 'One or more platform deployments are not available. Inspect pod events and logs.'
}

& $kubectl --context $Context --namespace observability get pods -o wide
