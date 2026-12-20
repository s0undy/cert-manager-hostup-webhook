{{- /*
SPDX-License-Identifier: Apache-2.0
Copyright (C) 2026 s0undy
Based on cert-manager/webhook-example, modified.
*/ -}}
{{/* vim: set filetype=mustache: */}}
{{/*
Expand the name of the chart.
*/}}
{{- define "cert-manager-hostup-webhook.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Create a default fully qualified app name.
We truncate at 63 chars because some Kubernetes name fields are limited to this (by the DNS naming spec).
If release name contains chart name it will be used as a full name.
*/}}
{{- define "cert-manager-hostup-webhook.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- $name := default .Chart.Name .Values.nameOverride -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "cert-manager-hostup-webhook.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "cert-manager-hostup-webhook.selfSignedIssuer" -}}
{{ printf "%s-selfsign" (include "cert-manager-hostup-webhook.fullname" .) }}
{{- end -}}

{{- define "cert-manager-hostup-webhook.rootCAIssuer" -}}
{{ printf "%s-ca" (include "cert-manager-hostup-webhook.fullname" .) }}
{{- end -}}

{{- define "cert-manager-hostup-webhook.rootCACertificate" -}}
{{ printf "%s-ca" (include "cert-manager-hostup-webhook.fullname" .) }}
{{- end -}}

{{- define "cert-manager-hostup-webhook.servingCertificate" -}}
{{ printf "%s-webhook-tls" (include "cert-manager-hostup-webhook.fullname" .) }}
{{- end -}}

{{- define "cert-manager-hostup-webhook.labels" -}}
helm.sh/chart: {{ include "cert-manager-hostup-webhook.chart" . }}
{{ include "cert-manager-hostup-webhook.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{/*
Labels used in immutable selectors; changing them breaks helm upgrade.
*/}}
{{- define "cert-manager-hostup-webhook.selectorLabels" -}}
app.kubernetes.io/name: {{ include "cert-manager-hostup-webhook.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "cert-manager-hostup-webhook.secretReaderRules" -}}
rules:
  - apiGroups:
      - ""
    resources:
      - secrets
    resourceNames:
{{ toYaml .Values.secretNames | indent 6 }}
    verbs:
      - get
{{- end -}}

{{- define "cert-manager-hostup-webhook.subjects" -}}
subjects:
  - apiGroup: ""
    kind: ServiceAccount
    name: {{ include "cert-manager-hostup-webhook.fullname" . }}
    namespace: {{ .Release.Namespace }}
{{- end -}}
