package snippets

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func names(t *testing.T, base, folder string) string {
	t.Helper()
	all, err := List(base, folder)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, s := range all {
		out = append(out, s.Kind+":"+s.Name+"="+s.Code)
	}
	return strings.Join(out, "|")
}

func TestSaveAndList(t *testing.T) {
	base := t.TempDir()
	if got := names(t, base, Folder); got != "" {
		t.Errorf("before there is a folder: %q", got)
	}
	for _, s := range [][3]string{{"top users", "laravel", "User::all()"}, {"Sum", "php", "<?php\necho 1;"}, {"a/b: c?", "javascript", "1\n"}, {"mails", "regex", `{"pattern":"x"}`}} {
		if _, err := Save(base, Folder, s[0], s[1], s[2], false); err != nil {
			t.Errorf("%v: %v", s, err)
		}
	}
	for file, text := range map[string]string{"README.md": "x", ".hidden.php": "x", "ours.go": "\ufefffmt.Println(1)\r\n"} {
		_ = os.WriteFile(filepath.Join(base, Folder, file), []byte(text), 0o644)
	}
	if got, want := names(t, base, Folder), `javascript:a-b- c-=1|regex:mails={"pattern":"x"}|go:ours=fmt.Println(1)|php:Sum=<?php`+"\necho 1;"+`|laravel:top users=User::all()`; got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
	if b, _ := os.ReadFile(filepath.Join(base, Folder, "top users.laravel.php")); string(b) != "<?php\n\nUser::all()\n" {
		t.Errorf("on disk: %q", b)
	}

	if _, err := Save(base, Folder, "Sum", "php", "echo 2;", false); !errors.Is(err, ErrExists) {
		t.Errorf("it was replaced without asking: %v", err)
	}
	if _, err := Save(base, Folder, "Sum", "php", "echo 2;", true); err != nil {
		t.Error(err)
	}
	if got := names(t, base, Folder); !strings.Contains(got, "php:Sum=echo 2;") {
		t.Errorf("not replaced: %s", got)
	}
	for _, bad := range []string{"README.md", "../go.mod", ".hidden.php", "none.php"} {
		if err := Delete(base, Folder, bad); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", bad, err)
		}
	}
	if err := Delete(base, Folder, "Sum.php"); err != nil || strings.Contains(names(t, base, Folder), "Sum") {
		t.Errorf("not deleted: %v", err)
	}
	if files, _ := os.ReadDir(filepath.Join(base, Folder)); len(files) != 6 {
		t.Errorf("%d files", len(files))
	}
}

func TestSaveRefuses(t *testing.T) {
	base := t.TempDir()
	for _, s := range [][3]string{{"", "php", "1"}, {" ./ ", "php", "1"}, {"a", "ruby", "1"}, {"a", "php", " \n"}, {"a.laravel", "php", "1"}, {"a", "php", strings.Repeat("x", maxSize)}} {
		if file, err := Save(base, Folder, s[0], s[1], s[2], false); err == nil {
			t.Errorf("%.20q was saved as %s", s, file)
		}
	}
	if file, err := Save(base, "", "nul", "php", "1", false); err != nil || file != "_nul.php" {
		t.Errorf("%s %v", file, err)
	}
}

// A project from somebody else may have links that lead out of it
func TestLinksDontLeadOut(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("making links needs a right there")
	}
	base, out := t.TempDir(), t.TempDir()
	secret := filepath.Join(out, "secret.py")
	_ = os.WriteFile(secret, []byte("token"), 0o600)
	if err := os.Symlink(out, filepath.Join(base, Folder)); err != nil {
		t.Fatal(err)
	}
	if all, _ := List(base, Folder); len(all) != 0 {
		t.Errorf("listed what is outside: %+v", all)
	}
	if _, err := Save(base, Folder, "a", "python", "1", false); err == nil {
		t.Error("wrote outside the project")
	}
	_ = os.Remove(filepath.Join(base, Folder))
	_ = os.Mkdir(filepath.Join(base, Folder), 0o755)
	_ = os.Symlink(secret, filepath.Join(base, Folder, "a.py"))
	if got := names(t, base, Folder); got != "" {
		t.Errorf("read what is outside: %s", got)
	}
}
