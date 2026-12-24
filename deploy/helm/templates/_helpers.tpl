{{- define "searcharr.base" -}}
{{- $base := default .Chart.Name .Values.nameOverride -}}
{{- if or (gt (len $base) 63) (not (regexMatch "^[a-z]([-a-z0-9]*[a-z0-9])?$" $base)) -}}
  {{- fail "nameOverride must be a lowercase DNS label starting with a letter, up to 63 characters" -}}
{{- end -}}
{{- $base -}}
{{- end -}}

{{- define "searcharr.fullname" -}}
{{- if contains "." .Release.Name -}}{{ fail "Use hyphens instead of dots in the release name" }}{{- end -}}
{{- $base := include "searcharr.base" . -}}
{{- $stem := $base -}}
{{- if ne $base .Release.Name -}}{{ $stem = printf "%s-%s" $base .Release.Name }}{{- end -}}
{{- if or .Values.nameOverride (gt (len $stem) 63) -}}
  {{- $hash := list $base .Release.Name | toJson | sha256sum | trunc 8 -}}
  {{- if .Values.nameOverride -}}{{ $stem = printf "custom-%s" $stem }}{{- end -}}
  {{- printf "%s-%s" (trunc 54 $stem | trimAll "-") $hash -}}
{{- else -}}{{ $stem }}{{- end -}}
{{- end -}}

{{- define "searcharr.image" -}}
{{- $repo := required "image.repository is required" .Values.image.repository -}}
{{- if contains "@" $repo -}}
  {{- if not (regexMatch "^[^@ ]+@sha256:[a-f0-9]{64}$" $repo) -}}{{ fail "Use repository@sha256:<64 lowercase hex digits>" }}{{- end -}}
  {{- $repo -}}
{{- else -}}
  {{- printf "%s:%s" $repo (default .Chart.AppVersion .Values.image.tag | toString) -}}
{{- end -}}
{{- end -}}

{{- define "searcharr.validateEnv" -}}
{{- $seen := dict "DATABASE_URL" true "AUTH_PASSWORD" true "SECRET_KEY" true "FORWARDED_ALLOW_TOKEN" true -}}
{{- range $name, $value := .Values.config -}}
  {{- if not (has $name (list "AUTH_DISABLED" "AUTH_USERNAME" "COOKIE_SECURE" "TZ" "FORWARDED_ALLOW_IPS" "LOG_LEVEL" "MAX_LOG_ENTRIES" "HISTORY_RETENTION_DAYS")) -}}
    {{- fail (printf "unsupported config key %s" $name) -}}
  {{- end -}}
  {{- $_ := set $seen $name true -}}
{{- end -}}
{{- range .Values.extraEnv -}}
  {{- $name := required "extraEnv requires a name" .name -}}
  {{- if hasKey $seen $name -}}{{ fail (printf "duplicate or managed environment variable %s" $name) }}{{- end -}}
  {{- $_ := set $seen $name true -}}
{{- end -}}
{{- end -}}
