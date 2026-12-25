{{- define "xscan-controller.name" -}}
{{- .Chart.Name -}}
{{- end -}}

{{- define "xscan-controller.fullname" -}}
{{- .Release.Name -}}-{{- .Chart.Name -}}
{{- end -}}

{{- define "xscan-controller.labels" -}}
app.kubernetes.io/name: {{ include "xscan-controller.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{- define "xscan-controller.selectorLabels" -}}
app.kubernetes.io/name: {{ include "xscan-controller.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}
