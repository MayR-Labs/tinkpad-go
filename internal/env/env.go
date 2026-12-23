// Package env decides which environment variables reach which code.
//
// The daemon outlives the shell that started it, so it must not hand that
// shell's variables to other projects: a DATABASE_URL meant for one would then
// be used by all. It keeps only what programs need to work at all, and a
// project's pads get the variables of the shell the project was opened from.
package env

import (
	"runtime"
	"strings"
)

var names = set("HOME USER LOGNAME PATH SHELL LANG LANGUAGE TMPDIR TMP TEMP TZ SSH_AUTH_SOCK DISPLAY WAYLAND_DISPLAY DBUS_SESSION_BUS_ADDRESS " +
	"HTTP_PROXY HTTPS_PROXY ALL_PROXY NO_PROXY http_proxy https_proxy all_proxy no_proxy SSL_CERT_FILE SSL_CERT_DIR NODE_EXTRA_CA_CERTS " +
	"VIRTUAL_ENV PUB_CACHE FLUTTER_ROOT PHPRC PHP_INI_SCAN_DIR COMPOSER_HOME NO_COLOR " +
	"GOPATH GOBIN GOENV GOCACHE GOMODCACHE GOTOOLCHAIN GOPRIVATE GONOPROXY GONOSUMDB " + // and not GOPROXY, which may hold a password
	"SYSTEMROOT SYSTEMDRIVE WINDIR COMSPEC PATHEXT APPDATA LOCALAPPDATA PROGRAMDATA ALLUSERSPROFILE PUBLIC USERPROFILE USERNAME USERDOMAIN HOMEDRIVE HOMEPATH COMPUTERNAME OS NUMBER_OF_PROCESSORS")

var prefixes = []string{"LC_", "XDG_", "NVM_", "FNM_", "VOLTA_", "ASDF_", "MISE_", "PYENV_", "CONDA_", "HERD_", "PROGRAMFILES", "COMMONPROGRAMFILES", "PROCESSOR_"}

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(s) {
		m[n] = true
	}
	return m
}

// Basic keeps the variables programs need to run: where things are, the
// language, proxies and version managers. Nothing of a project.
func Basic(environ []string) []string {
	out := []string{}
	for _, kv := range environ {
		name, _, ok := strings.Cut(kv, "=")
		if !ok || name == "" {
			continue
		}
		if runtime.GOOS == "windows" {
			name = strings.ToUpper(name)
		}
		keep := names[name]
		for _, p := range prefixes {
			keep = keep || strings.HasPrefix(name, p)
		}
		if keep {
			out = append(out, kv)
		}
	}
	return out
}

// Get reads a variable from a list
func Get(environ []string, name string) string {
	for i := len(environ) - 1; i >= 0; i-- {
		k, v, _ := strings.Cut(environ[i], "=")
		if k == name || (runtime.GOOS == "windows" && strings.EqualFold(k, name)) {
			return v
		}
	}
	return ""
}

// With returns a copy with variables set, given as name, value pairs
func With(environ []string, pairs ...string) []string {
	out := make([]string, 0, len(environ)+len(pairs)/2)
next:
	for _, kv := range environ {
		k, _, _ := strings.Cut(kv, "=")
		for i := 0; i < len(pairs); i += 2 {
			if k == pairs[i] || (runtime.GOOS == "windows" && strings.EqualFold(k, pairs[i])) {
				continue next
			}
		}
		out = append(out, kv)
	}
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, pairs[i]+"="+pairs[i+1])
	}
	return out
}
