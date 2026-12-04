{{/*
The address of a host outside the cluster the operator calls with a user's
credential (docs/plans/done/requests-and-chat.md, decisions 11 and 20):
chat.slack.apiURL, requests.linear.apiURL and requests.jira.apiURL. Given a
dict of "name" (the value's name), "url" (its value) and "https" (true when
only https may carry the credential, as the Jira adapter holds), it returns
the URL, or nothing when it is empty, and fails the render on one the
operator would refuse.
*/}}
{{- define "thopus.hostAddress" -}}
{{- $url := toString (.url | default "") }}
{{- if $url }}
{{- $pattern := ternary "^https://[^/?#@[:space:]]+(/[^?#[:space:]]*)?$" "^https?://[^/?#@[:space:]]+(/[^?#[:space:]]*)?$" (.https | default false) }}
{{- if not (regexMatch $pattern $url) }}
{{- fail (printf "%s %q must be an %s address with a host, no user, query or fragment" .name $url (ternary "https" "http or https" (.https | default false))) }}
{{- end }}
{{- $url }}
{{- end }}
{{- end }}
