package detect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const manage = "import os\nos.environ.setdefault('DJANGO_SETTINGS_MODULE', 'site_.settings')\n"

func TestAt(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		kinds string
	}{
		"laravel":          {map[string]string{"artisan": "", "bootstrap/app.php": "", "composer.json": "{}", "package.json": "{}"}, "laravel php node"},
		"php":              {map[string]string{"composer.json": "{}"}, "php"},
		"django":           {map[string]string{"manage.py": manage}, "django python"},
		"django brackets":  {map[string]string{"manage.py": `os.environ["DJANGO_SETTINGS_MODULE"] = "a.b"`}, "django python"},
		"other manage.py":  {map[string]string{"manage.py": "print(1)", "requirements.txt": ""}, "python"},
		"node":             {map[string]string{"package.json": "\ufeff{}"}, "node"},
		"broken json":      {map[string]string{"package.json": "{"}, ""},
		"dart":             {map[string]string{"pubspec.yaml": "name: a"}, "dart"},
		"go":               {map[string]string{"go.mod": "module a", "package.json": "{}"}, "go node"},
		"virtual env only": {map[string]string{".venv/pyvenv.cfg": ""}, "python"},
		"nothing":          {map[string]string{"notes.txt": ""}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, c.files)
			got := ""
			if p := At(root); p != nil {
				got = strings.Join(p.Kinds, " ")
			}
			if got != c.kinds {
				t.Errorf("got %q, want %q", got, c.kinds)
			}
		})
	}
}

func TestFind(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"composer.json": "{}", "app/Models/User.php": "", "web/package.json": "{}", "web/src/x.js": ""})
	real, _ := filepath.EvalSymlinks(root)
	if p := Find(filepath.Join(root, "app", "Models")); p == nil || p.Root != real || p.Kinds[0] != "php" {
		t.Errorf("from inside: %+v", p)
	}
	if p := Find(filepath.Join(root, "web", "src")); p == nil || p.Kinds[0] != "node" {
		t.Errorf("the nearest one has to win: %+v", p)
	}
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	if p := Find(filepath.Join(root, "app")); p != nil {
		t.Errorf("the home folder isn't a project: %+v", p)
	}
}

func TestLive(t *testing.T) {
	laravel := map[string]string{"artisan": "", "bootstrap/app.php": ""}
	for name, c := range map[string]struct {
		files   map[string]string
		environ []string
		want    string // with ! before it for production
	}{
		"nothing":            {nil, nil, ""},
		"production":         {map[string]string{".env": "APP_NAME=x\r\nAPP_ENV = \"prod\"\r\n"}, nil, "!Its .env says APP_ENV=prod"},
		"node":               {map[string]string{".env": "export NODE_ENV=production # now"}, nil, "!Its .env says NODE_ENV=production"},
		"local":              {map[string]string{".env": "APP_ENV=local\nDB_HOST=127.0.0.1\nREDIS_HOST=redis\nDATABASE_URL=postgres://a:b@localhost:5432/x"}, nil, ""},
		"commented out":      {map[string]string{".env": "# APP_ENV=production\nMY_APP_ENV=production"}, nil, ""},
		"remote host":        {map[string]string{".env": "DB_HOST=db.example.com:3306"}, nil, "Its .env uses a database on db.example.com (DB_HOST)"},
		"remote address":     {map[string]string{".env": "PGHOST=10.0.0.4"}, nil, "Its .env uses a database on 10.0.0.4 (PGHOST)"},
		"url":                {map[string]string{".env": `DATABASE_URL="postgresql://me:p@ss#1@db.example.com:5432/x?a=b"`}, nil, "Its .env uses a database on db.example.com (DATABASE_URL)"},
		"srv":                {map[string]string{".env": "MONGODB_URI=mongodb+srv://me:pw@c0.example.net/x"}, nil, "Its .env uses a database on c0.example.net (MONGODB_URI)"},
		"go dsn":             {map[string]string{".env": "DB_DSN=me:pw@tcp(db.example.com:3306)/x"}, nil, "Its .env uses a database on db.example.com (DB_DSN)"},
		"pairs":              {map[string]string{".env": "DATABASE_URL=user=me password=pw host=db.example.com"}, nil, "Its .env uses a database on db.example.com (DATABASE_URL)"},
		"files and sockets":  {map[string]string{".env": "DATABASE_URL=file:./dev.db\nDB_URL=sqlite:///x.db\nPGHOST=/var/run/postgresql\nMYSQL_HOST=[::1]\nDB_SERVER=${HOST}"}, nil, ""},
		"both":               {map[string]string{".env": "APP_ENV=production\nDB_HOST=db.example.com"}, nil, "!Its .env says APP_ENV=production. Its .env uses a database on db.example.com (DB_HOST)"},
		"sqlite in Laravel":  {map[string]string{".env": "DB_CONNECTION=sqlite\nDB_HOST=db.example.com"}, nil, ""},
		".env.local wins":    {map[string]string{".env": "DB_HOST=db.example.com", ".env.local": "DB_HOST=localhost"}, nil, ""},
		"not in Laravel":     {map[string]string{"artisan": laravel["artisan"], "bootstrap/app.php": "", ".env": "DB_HOST=db.example.com", ".env.local": "DB_HOST=localhost"}, nil, "Its .env uses a database on db.example.com (DB_HOST)"},
		"the shell wins":     {map[string]string{".env": "APP_ENV=production"}, []string{"APP_ENV=local"}, ""},
		"only the shell":     {nil, []string{"DATABASE_URL=mysql://me:pw@db.example.com/x"}, "The shell it was opened from uses a database on db.example.com (DATABASE_URL)"},
		"django debug":       {map[string]string{"manage.py": manage, "site_/settings.py": "DEBUG = False\n"}, nil, "!Its Django settings say DEBUG = False"},
		"django while tried": {map[string]string{"manage.py": manage, "site_/settings.py": "DEBUG = True\nDATABASES = {'default': {'HOST': 'localhost'}}\n"}, nil, ""},
		"django host":        {map[string]string{"manage.py": manage, "site_/settings.py": "DATABASES = {'default': {\n  # 'HOST': 'old.example.com',\n  'HOST': 'db.example.com'}}\n"}, nil, "Its Django settings use a database on db.example.com"},
		"django module":      {map[string]string{"manage.py": manage}, []string{"DJANGO_SETTINGS_MODULE=shop.settings.production"}, "!Django runs with the settings shop.settings.production"},
	} {
		root := t.TempDir()
		write(t, root, c.files)
		got := ""
		if l := LiveIn(root, c.environ); l != nil {
			got = map[bool]string{true: "!"}[l.Production] + l.Why
		}
		if got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, c.want)
		}
	}
}
