package env

import (
	"slices"
	"testing"
)

func TestBasicKeepsNothingOfAProject(t *testing.T) {
	got := Basic([]string{"PATH=/bin", "HOME=/me", "DATABASE_URL=secret", "APP_KEY=secret", "LC_ALL=C", "NVM_DIR=/n", "AWS_SECRET_ACCESS_KEY=secret", "TINKPAD_HOME=/x", "bad"})
	if want := []string{"PATH=/bin", "HOME=/me", "LC_ALL=C", "NVM_DIR=/n"}; !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestWith(t *testing.T) {
	got := With([]string{"A=1", "B=2", "A=3"}, "A", "4", "C", "5")
	if !slices.Equal(got, []string{"B=2", "A=4", "C=5"}) || Get(got, "A") != "4" || Get(got, "Z") != "" {
		t.Errorf("got %v", got)
	}
}
