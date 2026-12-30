{{- define "app.name" -}}
{{- if contains .Chart.Name .Release.Name }}{{ .Release.Name | trunc 50 | trimSuffix "-" }}{{ else }}{{ printf "%s-%s" .Release.Name .Chart.Name | trunc 50 | trimSuffix "-" }}{{ end }}
{{- end }}

{{- define "app.selector" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "app.labels" -}}
{{ include "app.selector" . }}
app.kubernetes.io/version: {{ .Values.image.tag | default .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "app.image" -}}
{{ .Values.image.repository }}:{{ .Values.image.tag | default .Chart.AppVersion }}
{{- end }}

{{- define "app.secretName" -}}
{{ .Values.existingSecret | default (include "app.name" .) }}
{{- end }}

{{- define "app.config" -}}
{{- range list (list "db" "dsn") (list "redis" "password") (list "auth" "jwt" "key") }}
{{- $v := $.Values.config }}
{{- range . }}{{ $v = get ($v | default dict) . }}{{ end }}
{{- if $v }}{{ fail (printf "config.%s is a secret: use existingSecret or secrets" (join "." .)) }}{{ end }}
{{- end }}
{{- toYaml .Values.config }}
{{- end }}

{{- define "app.podSecurity" -}}
automountServiceAccountToken: false
securityContext:
  runAsNonRoot: true
  runAsUser: 65532
  runAsGroup: 65532
  seccompProfile: {type: RuntimeDefault}
{{- with .Values.imagePullSecrets }}
imagePullSecrets: {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .Values.nodeSelector }}
nodeSelector: {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .Values.tolerations }}
tolerations: {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .Values.affinity }}
affinity: {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}

{{- define "app.containerSecurity" -}}
securityContext:
  allowPrivilegeEscalation: false
  readOnlyRootFilesystem: true
  capabilities: {drop: [ALL]}
{{- end }}

{{- /* app.deployment (list $ role values): the Deployment of one role. */ -}}
{{- define "app.deployment" -}}
{{- $ := index . 0 }}{{ $role := index . 1 }}{{ $v := index . 2 -}}
apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ include "app.name" $ }}-{{ $role }}
  labels:
    {{- include "app.labels" $ | nindent 4 }}
    app.kubernetes.io/component: {{ $role }}
spec:
  replicas: {{ $v.replicas }}
  selector:
    matchLabels:
      {{- include "app.selector" $ | nindent 6 }}
      app.kubernetes.io/component: {{ $role }}
  strategy:
    rollingUpdate: {maxUnavailable: 0, maxSurge: 1}
  template:
    metadata:
      labels:
        {{- include "app.labels" $ | nindent 8 }}
        app.kubernetes.io/component: {{ $role }}
      annotations:
        # A changed configuration or secret starts new pods.
        checksum/config: {{ include "app.config" $ | sha256sum }}
        checksum/secrets: {{ toJson $.Values.secrets | sha256sum }}
        {{- with $.Values.podAnnotations }}
        {{- toYaml . | nindent 8 }}
        {{- end }}
    spec:
      {{- include "app.podSecurity" $ | nindent 6 }}
      terminationGracePeriodSeconds: {{ $.Values.terminationGracePeriodSeconds }}
      {{- with $v.readinessGates }}
      readinessGates: {{- toYaml . | nindent 8 }}
      {{- end }}
      containers:
        - name: {{ $role }}
          image: {{ include "app.image" $ }}
          imagePullPolicy: {{ $.Values.image.pullPolicy }}
          args: [{{ $role }}, --config=/etc/app/config.yaml, "--http.addr=:8080", "--admin.addr=:8081"]
          envFrom:
            - secretRef: {name: {{ include "app.secretName" $ }}}
          ports:
            {{- if eq $role "serve" }}
            - {name: http, containerPort: 8080}
            {{- end }}
            - {name: admin, containerPort: 8081}
          startupProbe:
            httpGet: {path: /livez, port: admin}
            periodSeconds: 1
            failureThreshold: 60
          livenessProbe:
            httpGet: {path: /livez, port: admin}
            periodSeconds: 10
          readinessProbe:
            httpGet: {path: /readyz, port: admin}
            periodSeconds: 5
            timeoutSeconds: 2 # past admin.readiness_timeout, so the answer names the failed check
          resources: {{- toYaml $v.resources | nindent 12 }}
          {{- include "app.containerSecurity" $ | nindent 10 }}
          volumeMounts:
            - {name: config, mountPath: /etc/app, readOnly: true}
      volumes:
        - name: config
          configMap: {name: {{ include "app.name" $ }}}
{{- end }}
