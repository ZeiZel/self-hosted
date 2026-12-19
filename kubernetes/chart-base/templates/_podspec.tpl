{{/*
chart-base.containers — render a list of container specs.
Arg: dict "top" $ "list" <containers>.
Each container: name, image, imagePullPolicy, command, args, env, envFrom, ports,
resources, securityContext (override), volumeMounts, livenessProbe, readinessProbe,
startupProbe, lifecycle, workingDir.
*/}}
{{- define "chart-base.containers" -}}
{{- $top := .top -}}
{{- range .list }}
{{- $migration := $top.Values.vaultMigration | default dict }}
{{- $s3 := $top.Values.s3Migration | default dict }}
{{- $migrateS3 := and $s3.enabled (eq (.name | default "") $s3.container) (eq ($.workload | default "main") ($s3.workload | default "main")) }}
{{- $migrateGhost := and $migration.enabled (eq $top.Release.Name "ghost") (eq .name "ghost") }}
{{- $migrateVaultwarden := and $migration.enabled (eq $top.Release.Name "vaultwarden") (eq .name "vaultwarden") }}
{{- $migrateWait := and $migration.enabled (eq $top.Release.Name "vaultwarden") (eq .name "wait-for-postgresql") }}
- name: {{ .name }}
  image: {{ .image | quote }}
  imagePullPolicy: {{ .imagePullPolicy | default "IfNotPresent" }}
  {{- if $migrateS3 }}
  command: ["/bin/sh", "-ec"]
  args:
    - {{ printf "export %s=\"$(cat /vault/secrets/s3_access_key)\" %s=\"$(cat /vault/secrets/s3_secret_key)\"; for f in /vault/secrets/s3_access_key /vault/secrets/s3_secret_key; do v=$(cat \"$f\"); case \"$v\" in ''|'<no value>') exit 1;; esac; done; exec \"$@\"" $s3.accessKeyEnv $s3.secretKeyEnv | quote }}
    - s3-entrypoint
    {{- toYaml $s3.command | nindent 4 }}
  {{- else if $migrateGhost }}
  command: ["/bin/sh", "-ec"]
  args: ['export database__connection__password="$(cat /vault/secrets/mysql_password)"; case "$database__connection__password" in ""|"<no value>") exit 1;; esac; exec docker-entrypoint.sh node current/index.js']
  {{- else if $migrateVaultwarden }}
  command: ["/bin/sh", "-ec"]
  {{- if $migration.smtpEnabled }}
  args: ['export DATABASE_URL="$(cat /vault/secrets/database_url)" ADMIN_TOKEN="$(cat /vault/secrets/admin_token)" SMTP_PASSWORD="$(cat /vault/secrets/smtp_password)"; for secret in "$DATABASE_URL" "$ADMIN_TOKEN" "$SMTP_PASSWORD"; do case "$secret" in ""|"<no value>") exit 1;; esac; done; exec /start.sh']
  {{- else }}
  args: ['export DATABASE_URL="$(cat /vault/secrets/database_url)" ADMIN_TOKEN="$(cat /vault/secrets/admin_token)"; for secret in "$DATABASE_URL" "$ADMIN_TOKEN"; do case "$secret" in ""|"<no value>") exit 1;; esac; done; exec /start.sh']
  {{- end }}
  {{- else if $migrateWait }}
  command: ["/bin/sh", "-ec"]
  args: ['until pg_isready -h postgresql.db.svc.cluster.local -p 5432 -q; do sleep 5; done']
  {{- else }}
  {{- with .command }}
  command:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with .args }}
  args:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- end }}
  {{- with .workingDir }}
  workingDir: {{ . }}
  {{- end }}
  {{- $overrides := get ($top.Values.containerEnvOverrides | default dict) .name | default dict }}
  {{- $proxy := $top.Values.networkPolicy.protectedProxy | default dict }}
  {{- if $proxy.enabled }}
  {{- $overrides = deepCopy $overrides }}
  {{- $address := printf "http://%s.%s.svc.cluster.local:%d" $proxy.release $proxy.namespace (int $proxy.port) }}
  {{- range $key := list "HTTP_PROXY" "HTTPS_PROXY" "http_proxy" "https_proxy" }}{{- $_ := set $overrides $key $address }}{{- end }}
  {{- range $key := list "NO_PROXY" "no_proxy" }}{{- $_ := set $overrides $key "localhost,127.0.0.1,::1,.svc,.svc.cluster.local" }}{{- end }}
  {{- end }}
  {{- $seen := dict }}
  {{- if and (not $migrateWait) (or .env $overrides) }}
  env:
    {{- range .env }}
    {{- $_ := set $seen .name true }}
    {{- if and $migrateGhost (eq .name "database__connection__password") }}
    {{- else if and $migrateGhost (eq .name "database__connection__user") }}
    - name: database__connection__user
      value: {{ $migration.databaseUser | default "ghost" | quote }}
    {{- else if hasKey $overrides .name }}
    - name: {{ .name | quote }}
      value: {{ index $overrides .name | quote }}
    {{- else }}
    {{- toYaml (list .) | nindent 4 }}
    {{- end }}
    {{- end }}
    {{- range $name := keys $overrides | sortAlpha }}
    {{- if not (hasKey $seen $name) }}
    - name: {{ $name | quote }}
      value: {{ index $overrides $name | quote }}
    {{- end }}
    {{- end }}
  {{- end }}
  {{- if $migrateVaultwarden }}
  envFrom:
    {{- range .envFrom }}
    {{- if not .secretRef }}
    {{- toYaml (list .) | nindent 4 }}
    {{- end }}
    {{- end }}
  {{- else }}
  {{- with .envFrom }}
  envFrom:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- end }}
  {{- with .ports }}
  ports:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  securityContext:
    {{- if .securityContext }}
    {{- toYaml .securityContext | nindent 4 }}
    {{- else }}
    {{- include "chart-base.securityContext" $top | nindent 4 }}
    {{- end }}
  {{- with .livenessProbe }}
  livenessProbe:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with .readinessProbe }}
  readinessProbe:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with .startupProbe }}
  startupProbe:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with .lifecycle }}
  lifecycle:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with .resources }}
  resources:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with .volumeMounts }}
  volumeMounts:
    {{- toYaml . | nindent 4 }}
  {{- end }}
{{- end }}
{{- end }}

{{/*
chart-base.podSpec — render a pod spec body (no apiVersion/kind).
Arg: dict "top" $ "w" <workload>.
*/}}
{{- define "chart-base.podSpec" -}}
{{- $top := .top -}}
{{- $w := .w -}}
serviceAccountName: {{ $w.serviceAccountName | default (include "chart-base.serviceAccountName" $top) }}
{{- if and $top.Values.s3Migration.enabled (eq ($w.name | default "main") ($top.Values.s3Migration.workload | default "main")) }}
automountServiceAccountToken: true
{{- end }}
securityContext:
  {{- if $w.podSecurityContext }}
  {{- toYaml $w.podSecurityContext | nindent 2 }}
  {{- else }}
  {{- include "chart-base.podSecurityContext" $top | nindent 2 }}
  {{- end }}
{{- with $w.nodeSelector }}
nodeSelector:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with $w.affinity }}
affinity:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with $w.tolerations }}
tolerations:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with $w.restartPolicy }}
restartPolicy: {{ . }}
{{- end }}
{{- with $w.initContainers }}
initContainers:
  {{- include "chart-base.containers" (dict "top" $top "list" . "workload" ($w.name | default "main")) | nindent 2 }}
{{- end }}
containers:
  {{- include "chart-base.containers" (dict "top" $top "list" $w.containers "workload" ($w.name | default "main")) | nindent 2 }}
{{- with $w.volumes }}
volumes:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}

{{/*
chart-base.workloadSelectorLabels — selector labels for a workload, adding a
component label when the workload is named (so multiple workloads don't collide).
Arg: dict "top" $ "w" <workload>.
*/}}
{{- define "chart-base.workloadSelectorLabels" -}}
{{ include "chart-base.selectorLabels" .top }}
{{- if .w.name }}
app.kubernetes.io/component: {{ .w.name }}
{{- end }}
{{- end }}
