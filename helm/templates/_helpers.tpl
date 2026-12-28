{{- define "git-board.name" -}}
{{- if contains "git-board" .Release.Name }}{{ .Release.Name | trunc 50 | trimSuffix "-" }}{{ else }}{{ printf "%s-git-board" .Release.Name | trunc 50 | trimSuffix "-" }}{{ end }}
{{- end }}

{{- define "git-board.selector" -}}
app.kubernetes.io/name: git-board
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "git-board.labels" -}}
{{ include "git-board.selector" . }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
{{- end }}

{{- define "git-board.check" -}}
{{- $_ := required "image.repository: where you pushed the image of `make image`" .Values.image.repository }}
{{- $_ := required "image.tag: the tag that you pushed" .Values.image.tag }}
{{- if .Values.library.organizations }}
{{- if .Values.repository.url }}{{ fail "repository.url is one board, library.organizations are many: keep one of the two" }}{{ end }}
{{- if not (and .Values.login.enabled (eq .Values.login.with "forge")) }}{{ fail "library.organizations needs login.enabled and login.with: forge, which says what each person may see" }}{{ end }}
{{- if .Values.board.postgresSecret }}{{ fail "board.postgresSecret is for the board of one repository" }}{{ end }}
{{- $_ := required "repository.existingSecret: the token that reads the organizations" .Values.repository.existingSecret }}
{{- range .Values.library.organizations }}
{{- if not (regexMatch "^[^/@:]+(:[0-9]+)?/[^@:]+$" .) }}{{ fail "library.organizations are named as gitlab.example.com/lab-a" }}{{ end }}
{{- end }}
{{- else }}
{{- $url := required "repository.url: the https address of the repository to clone, or library.organizations" .Values.repository.url }}
{{- if not (regexMatch "^https://[^@/]+/[^@]+$" $url) }}{{ fail "repository.url is an https address without a login in it: the token goes in repository.existingSecret" }}{{ end }}
{{- end }}
{{- if and .Values.httpRoute.enabled (not .Values.login.enabled) }}{{ fail "httpRoute.enabled needs login.enabled: without a login, whoever reaches it writes the board and your forge" }}{{ end }}
{{- if .Values.httpRoute.enabled }}{{ $_ := required "httpRoute.parentRefs: the Gateway that serves the domain" .Values.httpRoute.parentRefs }}{{ end }}
{{- if .Values.login.enabled }}
{{- if not (has .Values.login.with (list "forge" "proxy")) }}{{ fail "login.with is forge or proxy" }}{{ end }}
{{- $_ := required "login.existingSecret: a Secret with client-id and client-secret, and cookie-secret for a proxy" .Values.login.existingSecret }}
{{- $_ := required "httpRoute.host: the domain, which the login goes back to" .Values.httpRoute.host }}
{{- if eq .Values.login.with "proxy" }}
{{- if eq .Values.login.provider "oidc" }}{{ $_ := required "login.issuerUrl: who logs people in" .Values.login.issuerUrl }}{{ end }}
{{- if not (or .Values.login.emailDomains .Values.login.groups) }}{{ fail "login.emailDomains or login.groups: say who comes in" }}{{ end }}
{{- end }}
{{- end }}
{{- end }}

{{- /* what git and git-board run with. The token is read by a helper that
       answers for the forge's own host alone. */ -}}
{{- define "git-board.env" -}}
- { name: HOME, value: /data/home }
- { name: GIT_TERMINAL_PROMPT, value: "0" }
{{- with .Values.board.me }}
- { name: GIT_BOARD_ME, value: {{ . | quote }} }
{{- end }}
{{- with .Values.board.postgresSecret }}
- name: GIT_BOARD_DATASTORE
  valueFrom: { secretKeyRef: { name: {{ . | quote }}, key: url } }
{{- end }}
{{- if .Values.repository.existingSecret }}
- name: REPOSITORY_TOKEN
  valueFrom: { secretKeyRef: { name: {{ .Values.repository.existingSecret | quote }}, key: token } }
- { name: GIT_CONFIG_COUNT, value: "1" }
- { name: GIT_CONFIG_KEY_0, value: {{ printf "credential.https://%s.helper" (include "git-board.host" .) | quote }} }
- { name: GIT_CONFIG_VALUE_0, value: '!f() { [ "$1" = get ] || exit 0; echo username=x-access-token; echo "password=$REPOSITORY_TOKEN"; }; f' }
{{- end }}
{{- end }}

{{- define "git-board.host" -}}
{{- if .Values.library.organizations }}{{ first .Values.library.organizations | splitList "/" | first }}{{ else }}{{ index (splitList "/" .Values.repository.url) 2 }}{{ end }}
{{- end }}

{{- define "git-board.sealed" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities: { drop: [ALL] }
{{- end }}

{{- /* the clone's folder has the repository's name: the board shows it */ -}}
{{- define "git-board.clone" -}}
{{- if .Values.library.organizations }}/data/library{{ else -}}
/data/repositories/{{ .Values.repository.url | trimSuffix "/" | base | trimSuffix ".git" }}
{{- end }}
{{- end }}
