package detect

import (
	"fmt"
	"net/netip"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Live says that a project's code may reach something that isn't there to be
// played with: its settings say production, or its database is on another
// computer.
type Live struct {
	Production bool   `json:"production,omitempty"`
	Why        string `json:"why"` // never holds a password: only a setting's name and a host
}

var (
	envLine  = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_]\w*)\s*=\s*(.*?)\s*$`)
	envNames = strings.Fields("APP_ENV NODE_ENV GO_ENV DJANGO_ENV FLASK_ENV PYTHON_ENV DART_ENV ENVIRONMENT DEPLOY_ENV ENV")
	isLive   = regexp.MustCompile(`(?i)^(prod|production|live)$`)

	storeName = regexp.MustCompile(`^(?:\w+_)?(?:DATABASE|DB|POSTGRES|POSTGRESQL|PG|MYSQL|MARIADB|MONGO|MONGODB|MSSQL|SQLSERVER|REDIS)_?(?:URL|URI|DSN|HOST|HOSTNAME|SERVER)$|^DIRECT_URL$`)
	hostName  = regexp.MustCompile(`(?:HOST|HOSTNAME|SERVER)$`)
	inURL     = regexp.MustCompile(`^(?:jdbc:)?([\w+.-]+)://(?:[^/]*@)?(\[[^\]]+\]|[^:/?#,]*)`)
	inGo      = regexp.MustCompile(`@tcp\((\[[^\]]+\]|[^:)]+)`) // the MySQL driver of Go
	inPairs   = regexp.MustCompile(`(?i)(?:^|[\s;])(?:host|server|data source)\s*=\s*(?:tcp:)?([^\s;,]+)`)

	djangoDebug = regexp.MustCompile(`(?m)^DEBUG\s*(?::\s*bool\s*)?=\s*False\b`)
	djangoHost  = regexp.MustCompile(`(?m)^[^#\n]*['"]HOST['"]\s*:\s*['"]([^'"\n]+)['"]`)
)

// LiveIn looks at a project's settings as they are now, and at the variables
// its pads get, which win over its files. It returns nil when nothing says
// that something live is near.
func LiveIn(root string, environ []string) *Live {
	type value struct{ text, from string }
	vars := map[string]value{}
	put := func(from string, lines []string, clean bool) {
		for _, line := range lines {
			m := envLine.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			if clean {
				m[2] = unquote(m[2])
			}
			vars[m[1]] = value{m[2], from}
		}
	}
	put("Its .env", strings.Split(text(root, ".env"), "\n"), true)
	if !isLaravel(root) { // Laravel doesn't read it
		put("Its .env.local", strings.Split(text(root, ".env.local"), "\n"), true)
	}
	put("The shell it was opened from", environ, false)

	var out Live
	why := []string{}
	for _, name := range envNames {
		if v := vars[name]; isLive.MatchString(v.text) {
			out.Production = true
			why = append(why, fmt.Sprintf("%s says %s=%s", v.from, name, v.text))
			break
		}
	}
	module := DjangoSettings(root)
	if module != "" {
		if v := vars["DJANGO_SETTINGS_MODULE"]; v.text != "" && v.from != "Its .env" && v.from != "Its .env.local" {
			module = v.text
		}
		file := filepath.FromSlash(strings.ReplaceAll(module, ".", "/"))
		code := text(root, file+".py") + "\n" + text(root, filepath.Join(file, "__init__.py"))
		last := module[strings.LastIndexByte(module, '.')+1:]
		switch {
		case out.Production:
		case isLive.MatchString(last):
			out.Production = true
			why = append(why, "Django runs with the settings "+module)
		case djangoDebug.MatchString(code):
			out.Production = true
			why = append(why, "Its Django settings say DEBUG = False")
		}
		if m := djangoHost.FindStringSubmatch(code); m != nil && remote(m[1]) {
			return done(out, append(why, "Its Django settings use a database on "+m[1]))
		}
	}
	names := []string{}
	for name := range vars {
		if storeName.MatchString(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		if strings.EqualFold(vars["DB_CONNECTION"].text, "sqlite") && strings.HasPrefix(name, "DB_") {
			continue // left over from another kind of database
		}
		if host := hostOf(name, vars[name].text); remote(host) {
			why = append(why, fmt.Sprintf("%s uses a database on %s (%s)", vars[name].from, host, name))
			break
		}
	}
	return done(out, why)
}

func done(l Live, why []string) *Live {
	if len(why) == 0 {
		return nil
	}
	l.Why = strings.Join(why, ". ")
	return &l
}

// unquote reads a value as .env files write them
func unquote(s string) string {
	if s != "" && (s[0] == '"' || s[0] == '\'') {
		if end := strings.IndexByte(s[1:], s[0]); end >= 0 {
			return s[1 : end+1]
		}
	}
	if i := strings.Index(s, " #"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// hostOf finds the computer a setting points to
func hostOf(name, v string) string {
	if v == "" || strings.Contains(v, "${") || v[0] == '/' {
		return ""
	}
	if m := inURL.FindStringSubmatch(v); m != nil {
		if s := strings.ToLower(m[1]); strings.HasPrefix(s, "sqlite") || s == "file" {
			return ""
		}
		return m[2]
	}
	for _, re := range []*regexp.Regexp{inGo, inPairs} {
		if m := re.FindStringSubmatch(v); m != nil {
			return m[1]
		}
	}
	if !hostName.MatchString(name) || strings.ContainsAny(v, " @=;") {
		return ""
	}
	if host, _, ok := strings.Cut(v, ":"); ok && strings.Count(v, ":") == 1 {
		return host
	}
	return v
}

// remote says whether a host is another computer. A name without a dot is
// this one or a container beside it, such as "mysql".
func remote(host string) bool {
	host = strings.ToLower(strings.Trim(strings.TrimSuffix(host, "."), "[]"))
	if ip, err := netip.ParseAddr(host); err == nil {
		return !ip.IsLoopback() && !ip.IsUnspecified()
	}
	if !strings.Contains(host, ".") || strings.HasPrefix(host, "/") || host == "host.docker.internal" {
		return false
	}
	for _, own := range []string{".localhost", ".local", ".test"} {
		if strings.HasSuffix(host, own) {
			return false
		}
	}
	return true
}
