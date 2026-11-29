{{/*
Expand the name of the chart.
*/}}
{{- define "observability.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully-qualified app name.
*/}}
{{- define "observability.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}

{{/*
Common labels applied to every resource.
*/}}
{{- define "observability.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}

{{/*
Selector labels for a named component.
Usage: include "observability.selectorLabels" (dict "app" "telemetry-ingestion" "root" $)
*/}}
{{- define "observability.selectorLabels" -}}
app.kubernetes.io/name: {{ .app | quote }}
app.kubernetes.io/instance: {{ .root.Release.Name | quote }}
{{- end }}

{{/*
Full image reference with optional global registry prefix.
Usage: include "observability.image" (dict "repo" .Values.images.telemetryIngestion "root" $)
*/}}
{{- define "observability.image" -}}
{{- $reg := .root.Values.global.imageRegistry | default "" -}}
{{- if $reg -}}
{{- printf "%s/%s:%s" $reg .repo.repository .repo.tag -}}
{{- else -}}
{{- printf "%s:%s" .repo.repository .repo.tag -}}
{{- end -}}
{{- end }}

{{/*
RabbitMQ DSN built from secret value.
*/}}
{{- define "observability.rabbitmqDSN" -}}
amqp://{{ .Values.rabbitmq.user }}:$(RABBITMQ_PASS)@rabbitmq:{{ .Values.rabbitmq.service.amqpPort }}/
{{- end }}
