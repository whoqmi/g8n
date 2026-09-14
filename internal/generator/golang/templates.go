package golang

const enumHelperSource = `func envContains(values []string, v string) bool {
	for _, item := range values {
		if item == v {
			return true
		}
	}

	return false
}
`

const expandHelperSource = `var envVarRefRx = regexp.MustCompile("\\$\\{(?P<name>[A-Za-z_][A-Za-z0-9_]*)\\}")

func expandVars(s string, m map[string]string) string {
	return envVarRefRx.ReplaceAllStringFunc(s, func(ref string) string {
		idx := envVarRefRx.SubexpIndex("name")
		sub := envVarRefRx.FindStringSubmatch(ref)[idx]

		if v, ok := m[sub]; ok && v != "" {
			return v
		}

		return ref
	})
}
`

const floatRxSource = `var floatValueRx = regexp.MustCompile(%q)
`

const urlHelperSource = `var hostSchemes = map[string]struct{}{"http": {}, "https": {}, "ws": {}, "wss": {}, "ftp": {}}

// isValidURL reports whether s is an absolute URL with a valid host, port and
// escapes, matching what the TypeScript loader accepts.
func isValidURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}

	if !u.IsAbs() {
		return false
	}

	// url.Parse leaves the opaque part unvalidated, so mailto:a%% would slip through.
	if u.Opaque != "" {
		if _, err := url.PathUnescape(u.Opaque); err != nil {
			return false
		}
	}

	if _, ok := hostSchemes[strings.ToLower(u.Scheme)]; ok && u.Hostname() == "" {
		return false
	}

	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n > %d {
			return false
		}
	}

	return true
}
`
