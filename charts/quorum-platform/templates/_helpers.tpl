{{/*
The chart's name, which a release may override.
*/}}
{{- define "quorum-platform.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
The name every object of the release derives from, truncated to the 63 characters a DNS label allows.
A release whose name holds the chart's name is used as it is.
*/}}
{{- define "quorum-platform.fullname" -}}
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

{{- define "quorum-platform.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
What selects the release's pods, and nothing else: the Deployment's selector, the Service's and every
policy's. A label added here would change an immutable field.
*/}}
{{- define "quorum-platform.selectorLabels" -}}
app.kubernetes.io/name: {{ include "quorum-platform.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "quorum-platform.labels" -}}
helm.sh/chart: {{ include "quorum-platform.chart" . }}
{{ include "quorum-platform.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- with .Values.commonLabels }}
{{ toYaml . }}
{{- end }}
{{- end }}

{{- define "quorum-platform.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "quorum-platform.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/*
The image: by digest when one is set, since a tag can be moved and a digest cannot, else by tag, which is the
chart's appVersion unless a tag is given. An empty registry is left out, not written as a leading slash.
*/}}
{{- define "quorum-platform.image" -}}
{{- $repository := ternary (printf "%s/%s" .Values.image.registry .Values.image.repository) .Values.image.repository (ne (toString .Values.image.registry) "") -}}
{{- if .Values.image.digest -}}
{{- printf "%s@%s" $repository .Values.image.digest -}}
{{- else -}}
{{- printf "%s:%s" $repository (toString (default .Chart.AppVersion .Values.image.tag)) -}}
{{- end -}}
{{- end }}

{{/*
The port of a URL, which is the scheme's own when the URL names none.
*/}}
{{- define "quorum-platform.urlPort" -}}
{{- $url := urlParse . -}}
{{- if and (contains ":" $url.host) (not (hasSuffix "]" $url.host)) -}}
{{- last (splitList ":" $url.host) -}}
{{- else if eq $url.scheme "http" -}}
80
{{- else -}}
443
{{- end -}}
{{- end }}

{{/*
The Secret the app's port's certificate is read from: the one the owner made, or the one cert-manager writes.
*/}}
{{- define "quorum-platform.tlsSecretName" -}}
{{- default (printf "%s-tls" (include "quorum-platform.fullname" .)) .Values.tls.existingSecret }}
{{- end }}

{{/*
Whether the chart makes a Certificate: an issuer is named, and no Secret of the owner's takes its place.
*/}}
{{- define "quorum-platform.certificate" -}}
{{- if and .Values.tls.enabled .Values.tls.certManager.issuerRef.name (not .Values.tls.existingSecret) -}}true{{- end -}}
{{- end }}

{{/*
The name the Service answers to inside the cluster, `<service>.<namespace>.svc`: the one the pod's certificate is
issued for and the Gateway checks it against.
*/}}
{{- define "quorum-platform.serviceHost" -}}
{{- printf "%s.%s.svc" (include "quorum-platform.fullname" .) .Release.Namespace -}}
{{- end }}

{{/*
The CloudNativePG cluster's name, as the cluster chart makes it from the release and its own name, which is the
dependency's alias, cnpg, unless the nameOverride says another: the Services and the Secrets the operator names
are named from it.
*/}}
{{- define "quorum-platform.cnpgName" -}}
{{- if .Values.cnpg.fullnameOverride }}
{{- .Values.cnpg.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default "cnpg" .Values.cnpg.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{- define "quorum-platform.database.cnpg" -}}
{{- if eq .Values.database.mode "cnpg" -}}true{{- end -}}
{{- end }}

{{/*
Where the database is, as each mode says it: the read-write Service of the cluster, or the server the owner named.
*/}}
{{- define "quorum-platform.database.host" -}}
{{- if include "quorum-platform.database.cnpg" . -}}{{ include "quorum-platform.cnpgName" . }}-rw{{- else -}}{{ .Values.database.external.host }}{{- end -}}
{{- end }}

{{- define "quorum-platform.database.port" -}}
{{- if include "quorum-platform.database.cnpg" . -}}5432{{- else -}}{{ .Values.database.external.port }}{{- end -}}
{{- end }}

{{- define "quorum-platform.database.name" -}}
{{- if include "quorum-platform.database.cnpg" . -}}{{ .Values.cnpg.cluster.initdb.database }}{{- else -}}{{ .Values.database.external.name }}{{- end -}}
{{- end }}

{{/*
The owner, who migrates: the one the cluster creates the database for, or the one the owner named.
*/}}
{{- define "quorum-platform.database.migratorUser" -}}
{{- if include "quorum-platform.database.cnpg" . -}}{{ .Values.cnpg.cluster.initdb.owner }}{{- else -}}{{ .Values.database.migrator.username }}{{- end -}}
{{- end }}

{{/*
The Secret that holds the owner's password in its key `password`: the one the operator writes for the cluster's
owner, or the owner's.
*/}}
{{- define "quorum-platform.database.migratorSecret" -}}
{{- if include "quorum-platform.database.cnpg" . -}}{{ include "quorum-platform.cnpgName" . }}-app{{- else -}}{{ .Values.database.migrator.existingSecret }}{{- end -}}
{{- end }}

{{/*
The Secret and the key that hold the certificate authority of the database's certificate, empty when the
system's roots are trusted. The cluster's authority is the operator's, and its Secret holds the key too, which
is why a pod mounts the certificate alone.
*/}}
{{- define "quorum-platform.database.caSecret" -}}
{{- if include "quorum-platform.database.cnpg" . -}}{{ include "quorum-platform.cnpgName" . }}-ca{{- else -}}{{ .Values.database.external.caSecret.name }}{{- end -}}
{{- end }}

{{- define "quorum-platform.database.caKey" -}}
{{- if include "quorum-platform.database.cnpg" . -}}ca.crt{{- else -}}{{ .Values.database.external.caSecret.key }}{{- end -}}
{{- end }}

{{- define "quorum-platform.database.sslMode" -}}
{{- if include "quorum-platform.database.cnpg" . -}}verify-full{{- else -}}{{ .Values.database.external.sslMode }}{{- end -}}
{{- end }}

{{/*
The settings of a container that connects to the database, as the user it connects as. The password is a file,
mounted in the container, and never a value. The environment's PGSSLMODE and PGSSLROOTCERT are libpq's, which
the platform's connection reads.
Parameters:
- root: The root context.
- user: The role the container connects as.
- passwordDir: The directory the password's Secret is mounted at.
*/}}
{{- define "quorum-platform.database.env" -}}
- name: QUORUM_PLATFORM_DATABASE_URL
  value: {{ printf "postgres://%s@%s:%s/%s" .user (include "quorum-platform.database.host" .root) (include "quorum-platform.database.port" .root) (include "quorum-platform.database.name" .root) | quote }}
- name: QUORUM_PLATFORM_DATABASE_PASSWORD_FILE
  value: {{ printf "%s/password" .passwordDir | quote }}
- name: PGSSLMODE
  value: {{ include "quorum-platform.database.sslMode" .root | quote }}
{{- if include "quorum-platform.database.caSecret" .root }}
- name: PGSSLROOTCERT
  value: {{ printf "/run/secrets/database-ca/%s" (include "quorum-platform.database.caKey" .root) | quote }}
{{- end }}
{{- end }}
