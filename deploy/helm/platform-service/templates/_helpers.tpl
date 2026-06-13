{{/*
_helpers.tpl — Named templates shared across all chart templates.

Conventions followed:
  - app.kubernetes.io/* labels are the Kubernetes recommended label set.
  - "selectorLabels" is the STABLE set used in Deployment.spec.selector and
    Service.spec.selector; never add mutable labels here (like version) because
    changing them would require deleting the Deployment.
  - "labels" includes the full recommended set plus version; used on Pod
    templates and child resources.
*/}}

{{/*
Expand the name of the chart.
*/}}
{{- define "platform-service.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
We truncate at 63 chars because some Kubernetes name fields are limited to this
(by the DNS naming spec). Releases with long names may need .Values.fullnameOverride.
*/}}
{{- define "platform-service.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Create chart label value (chart name + version), used in helm.sh/chart.
*/}}
{{- define "platform-service.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
SELECTOR LABELS — stable, immutable subset used in Deployment.spec.selector
and Service.spec.selector.  DO NOT add version here; changing version would
create a label-selector mismatch and break rolling updates.
*/}}
{{- define "platform-service.selectorLabels" -}}
app.kubernetes.io/name: {{ include "platform-service.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app: {{ .Values.service.name }}
{{- end }}

{{/*
FULL LABEL SET — includes recommended labels for Pod templates and child
resources.  "part-of" ties all platform services together in dashboards.
*/}}
{{- define "platform-service.labels" -}}
helm.sh/chart: {{ include "platform-service.chart" . }}
{{ include "platform-service.selectorLabels" . }}
app.kubernetes.io/version: {{ .Values.image.tag | quote }}
app.kubernetes.io/component: {{ .Values.service.name }}
app.kubernetes.io/part-of: platform
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- with .Values.commonLabels }}
{{ toYaml . }}
{{- end }}
{{- end }}

{{/*
Service account name — uses the explicitly set name, or falls back to the
chart fullname so each service has a distinct identity for RBAC / IRSA.
*/}}
{{- define "platform-service.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "platform-service.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/*
ConfigMap name — holds non-sensitive environment variables.
*/}}
{{- define "platform-service.configMapName" -}}
{{ include "platform-service.fullname" . }}-env
{{- end }}

{{/*
Secret name — holds sensitive environment variables (DSN, signing keys).
*/}}
{{- define "platform-service.secretName" -}}
{{ include "platform-service.fullname" . }}-secrets
{{- end }}

{{/*
Admin port as a string, used in probe definitions.
*/}}
{{- define "platform-service.adminPort" -}}
{{- .Values.ports.admin | toString }}
{{- end }}

{{/*
Render topologySpreadConstraints injecting the correct labelSelector so
the constraint targets this service's pods only.
*/}}
{{- define "platform-service.topologySpreadConstraints" -}}
{{- range .Values.topologySpreadConstraints }}
- maxSkew: {{ .maxSkew }}
  topologyKey: {{ .topologyKey }}
  whenUnsatisfiable: {{ .whenUnsatisfiable }}
  labelSelector:
    matchLabels:
      {{- include "platform-service.selectorLabels" $ | nindent 6 }}
{{- end }}
{{- end }}
