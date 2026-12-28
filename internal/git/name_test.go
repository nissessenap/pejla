package git

import (
	"path/filepath"
	"testing"
)

func TestName(t *testing.T) {
	dir, git, _ := repo(t)
	folder := filepath.Base(dir)
	check := func(origin, want string) {
		t.Helper()
		if got, err := Name(t.Context(), dir); err != nil || got != want {
			t.Errorf("%s: got %q %v, want %q", origin, got, err, want)
		}
	}
	check("no origin", folder)
	for origin, want := range map[string]string{
		"https://github.com/acme/shop.git": "acme/shop", "https://github.com/acme/shop": "acme/shop", "https://me:hidden@github.com/acme/my.shop/": "acme/my.shop",
		"git@github.com:acme/shop.git": "acme/shop", "ssh://git@github.com/acme/shop.git": "acme/shop",
		"https://me:hidden@example.com/acme/shop.git": folder, "https://example.com/github.com/acme/shop": folder, "/srv/shop": folder,
		"https://github.com.example.com/acme/shop": folder, "https://example.com/x@github.com/acme/shop": folder,
	} {
		git("config", "remote.origin.url", origin)
		check(origin, want)
	}
	if name, err := Name(t.Context(), t.TempDir()); err == nil {
		t.Errorf("no error outside a repo, but %s", name)
	}
}
