{{/*
The read-only UI. Hand-written: the helm plugin generates only from
dist/install.yaml, which holds config/default, not config/ui.
*/}}
{{- define "thopus.uiName" -}}
{{- include "thopus.resourceName" (dict "suffix" "ui" "context" .) }}
{{- end }}

{{- define "thopus.uiSelectorLabels" -}}
app.kubernetes.io/name: {{ include "thopus.name" . }}-ui
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
ui.replicas, refused above 1 with oidc sign-in: a pod keeps its signed-in
sessions and the key sealing a sign-in in flight in its memory (ui/oidc.mjs),
so another pod would not know them (#124).
*/}}
{{- define "thopus.uiReplicas" -}}
{{- $n := int (.Values.ui.replicas | default 1) }}
{{- if lt $n 1 }}
{{- fail (printf "ui.replicas %v must be 1 or more" .Values.ui.replicas) }}
{{- end }}
{{- if and (gt $n 1) (eq (include "thopus.uiActions" .) "oidc") }}
{{- fail "ui.replicas above 1 needs ui.auth without oidc: each UI pod keeps its sign-ins in its own memory" }}
{{- end }}
{{- $n }}
{{- end }}

{{- define "thopus.uiLabels" -}}
{{ include "thopus.uiSelectorLabels" . }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/part-of: {{ include "thopus.name" . }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version | replace "+" "_" }}
{{- end }}

{{/*
ui.components as JSON: an empty namespace is the release's, and the ui entry's
empty selector is the UI's own selector labels. With gitea.enabled, Gitea and the
CI runners follow; the UI sums the runners' CPU as CI's (key runner). With
chat.enabled, thopus-chat and the in-cluster homeserver.
*/}}
{{- define "thopus.uiComponents" -}}
{{- $out := list }}
{{- range .Values.ui.components }}
{{- $c := deepCopy . }}
{{- if not $c.namespace }}
{{- $_ := set $c "namespace" $.Release.Namespace }}
{{- end }}
{{- if and (eq $c.key "ui") (not $c.selector) }}
{{- $_ := set $c "selector" (printf "app.kubernetes.io/name=%s-ui,app.kubernetes.io/instance=%s" (include "thopus.name" $) $.Release.Name) }}
{{- end }}
{{- $out = append $out $c }}
{{- end }}
{{- if .Values.gitea.enabled }}
{{- $ns := include "thopus.giteaNamespace" . }}
{{- $sel := printf "app.kubernetes.io/instance=%s" .Release.Name }}
{{- $out = append $out (dict "key" "gitea" "name" "Gitea" "role" "Holds the templates and the Container repositories" "namespace" $ns "selector" (printf "app.kubernetes.io/name=gitea,%s" $sel)) }}
{{- $out = append $out (dict "key" "runner" "name" "CI runners" "role" "Run Container CI jobs" "namespace" $ns "selector" (printf "app.kubernetes.io/component=ci-runner,%s" $sel)) }}
{{- end }}
{{- if .Values.chat.enabled }}
{{- $sel := printf "app.kubernetes.io/instance=%s" .Release.Name }}
{{- $out = append $out (dict "key" "chat" "name" "thopus-chat" "role" "Posts in the Chats' Matrix rooms and runs their commands" "namespace" .Release.Namespace "selector" (printf "app.kubernetes.io/name=%s-chat,%s" (include "thopus.name" .) $sel)) }}
{{- if include "thopus.matrixEnabled" . }}
{{- $out = append $out (dict "key" "matrix" "name" "Matrix homeserver" "role" "Holds the Chats' rooms" "namespace" .Release.Namespace "selector" (printf "app.kubernetes.io/name=%s-matrix,%s" (include "thopus.name" .) $sel)) }}
{{- end }}
{{- end }}
{{- toJson $out }}
{{- end }}

{{/*
How the UI acts (design.md, UI actions), the server's UI_ACTIONS: empty with
ui.actions.enabled off; oidc with ui.auth.oidc set (even empty), every write as the person
signed in; else service-account, over port-forward. Behind an Ingress
(ui.allowedHosts) the ServiceAccount never acts: anything else that reaches
the pod could act through it.
*/}}
{{- define "thopus.uiActions" -}}
{{- if dig "actions" "enabled" false .Values.ui }}
{{- if kindIs "map" (dig "auth" "oidc" nil .Values.ui) }}
{{- $oidc := .Values.ui.auth.oidc }}
{{- range list "issuerURL" "clientID" "existingSecret" }}
{{- if not (get $oidc .) }}
{{- fail (printf "ui.auth.oidc.%s is required: the UI signs people in with it" .) }}
{{- end }}
{{- end }}
{{- if not (hasPrefix "https://" $oidc.issuerURL) }}
{{- fail "ui.auth.oidc.issuerURL must be https: the UI reads the issuer's keys from it" }}
{{- end }}oidc
{{- else if .Values.ui.allowedHosts }}
{{- fail "ui.actions.enabled with ui.allowedHosts needs ui.auth.oidc: behind an Ingress the UI acts only as a person signed in" }}
{{- else }}service-account
{{- end }}
{{- end }}
{{- end }}

{{/*
A ui.auth.oidc setting, or its default when unset: "" is a setting, so an
empty prefix stays empty. Takes (list $oidc key default).
*/}}
{{- define "thopus.uiOIDC" -}}
{{- $oidc := index . 0 }}{{- $key := index . 1 }}
{{- if hasKey $oidc $key }}{{ get $oidc $key }}{{ else }}{{ index . 2 }}{{ end }}
{{- end }}

{{/*
The default sessionBinaryURL, where a scaffolded devcontainer's thopus-session
feature downloads the Session client. The UI image carries the client for
linux amd64 and arm64 and serves it under /downloads/ (ui/Dockerfile), so a
release of the private repository needs no GitHub login to download it
(#1151): behind an Ingress (ui.allowedHosts) its first host over
ui.sessionBinaryScheme (https unless set, #1704), else the port-forward's
localhost and the UI's port. With the UI off, the binaries
attached to this chart's GitHub release.
*/}}
{{- define "thopus.sessionBinaryURL" -}}
{{- if not .Values.ui.enabled -}}
https://github.com/JairJosafath/thopus/releases/download/v{{ .Chart.AppVersion }}/thopus-session-linux-${arch}
{{- else if .Values.ui.allowedHosts -}}
{{ .Values.ui.sessionBinaryScheme | default "https" }}://{{ index .Values.ui.allowedHosts 0 }}/downloads/thopus-session-linux-${arch}
{{- else -}}
http://localhost:{{ .Values.ui.service.port }}/downloads/thopus-session-linux-${arch}
{{- end -}}
{{- end }}
