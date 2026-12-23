package runner

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/MayR-Labs/tinkpad-go/internal/lang"
)

// These need a real project, made for them: TINKPAD_TEST_LARAVEL and
// TINKPAD_TEST_DJANGO name its folder. CI makes both; see scripts/projects.sh.

func framework(t *testing.T, name string) (string, lang.Kind, lang.Program) {
	root := os.Getenv("TINKPAD_TEST_" + strings.ToUpper(name))
	if root == "" {
		t.Skip("no " + name + " project to test with")
	}
	k, _ := lang.KindOf(name)
	return root, k, program(t, k.Lang, root)
}

func TestLaravel(t *testing.T) {
	root, k, p := framework(t, "laravel")
	seed := run(t, Spec{Kind: k, Program: p, Root: root, Code: "User::query()->delete(); User::forceCreate(['name' => 'Ada', 'email' => 'ada@example.com', 'password' => 'x']); User::count()"})
	if got := seed.brief(); got != "=1;" {
		t.Fatalf("%q", got)
	}
	samples(t, "laravel", root, []sample{
		{"model", "User::first()->name", `="Ada";`},
		{"shown model", "User::select('name', 'email')->first()", `=App\Models\User{name:"Ada",email:"ada@example.com"};`},
		{"collection", "User::pluck('name')", `=Illuminate\Support\Collection["Ada"];`},
		{"models", "User::select('name')->get()", `=Illuminate\Database\Eloquent\Collection[App\Models\User{name:"Ada"}];`},
		{"builder", "User::where('name', 'x')", "~Illuminate\\Database\\Eloquent\\Builder<select * from \"users\" where \"name\" = ?>"},
		{"config", "config('database.default')", `="sqlite";`},
		{"dump", "dump(['a' => 1]);", "={a:1};"},
		{"dd", "dd(User::count());", "=1;"},
		{"warning", "$x = []; $x['nope'];", "~!ErrorException:Undefined array key \"nope\"@1;"},
		{"throws", "\nUser::findOrFail(999)", "~!Illuminate\\Database\\Eloquent\\ModelNotFoundException:No query results for model [App\\Models\\User] 999@2;"},
		{"use", "use App\\Models\\User;\nUser::count()", "=1;"},
		{"now", "now()->year > 2000", "=true;"},
		{"unknown class", "Nope::x()", "!Error:Class \"Nope\" not found@1;"},
	})
	r := run(t, Spec{Kind: k, Program: p, Root: root, Code: "User::where('name', 'Ada')->count();\ndd(1)"})
	q := r.data("query")
	if len(q) != 1 || !strings.HasSuffix(q[0]["sql"].(string), `from "users" where "name" = ?`) || q[0]["with"].([]any)[0] != `"Ada"` {
		t.Errorf("queries: %v", q)
	}
	if r.end.Reason != "done" {
		t.Errorf("dd() counts as %q", r.end.Reason)
	}
}

func TestDjango(t *testing.T) {
	root, k, p := framework(t, "django")
	manage := exec.Command(p.Path, "manage.py", "migrate", "--verbosity", "0")
	manage.Dir = root
	if out, err := manage.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	seed := run(t, Spec{Kind: k, Program: p, Root: root, Code: "User.objects.all().delete()\nUser.objects.create_user('ada', 'ada@example.com')\nUser.objects.count()"})
	if got := seed.brief(); got != "=1;" {
		t.Fatalf("%q", got)
	}
	samples(t, "django", root, []sample{
		{"model", "User.objects.first().username", `="ada";`},
		{"shown model", "User.objects.only('username').first()", "~=User{id:"},
		{"query set", "User.objects.values_list('username', flat=True)", `=QuerySet["ada"];`},
		{"settings", "from django.conf import settings\nsettings.ROOT_URLCONF", "~.urls\";"},
		{"await", "(await User.objects.aget(username='ada')).username", `="ada";`},
		{"throws", "\nUser.objects.get(username='x')", "~!DoesNotExist:User matching query does not exist.@2;"},
	})
	r := run(t, Spec{Kind: k, Program: p, Root: root, Code: "User.objects.filter(username='ada').exists()"})
	if q := r.data("query"); len(q) != 1 || !strings.Contains(q[0]["sql"].(string), "auth_user") {
		t.Errorf("queries: %v", q)
	}
}
