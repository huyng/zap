package github

import (
	"strings"
	"testing"
)

// assets builds a release from bare names.
func assets(names ...string) []Asset {
	out := make([]Asset, 0, len(names))
	for _, n := range names {
		out = append(out, Asset{Name: n})
	}
	return out
}

func TestSelectAsset(t *testing.T) {
	tests := []struct {
		name    string
		assets  []string
		goos    string
		goarch  string
		want    string
		wantErr bool
	}{
		{
			name:   "picks the matching architecture",
			assets: []string{"tool-linux-amd64.tar.gz", "tool-linux-arm64.tar.gz"},
			goos:   "linux", goarch: "arm64",
			want: "tool-linux-arm64.tar.gz",
		},
		{
			name:   "dash separated",
			assets: []string{"nvim-linux-arm64.tar.gz", "nvim-linux-amd64.tar.gz"},
			goos:   "linux", goarch: "arm64",
			want: "nvim-linux-arm64.tar.gz",
		},
		{
			name:   "underscore separated",
			assets: []string{"tool_linux_aarch64.tar.gz", "tool_linux_x86_64.tar.gz"},
			goos:   "linux", goarch: "arm64",
			want: "tool_linux_aarch64.tar.gz",
		},
		{
			name:   "macos spelled osx",
			assets: []string{"tool-osx-arm64.tar.gz", "tool-linux-arm64.tar.gz"},
			goos:   "darwin", goarch: "arm64",
			want: "tool-osx-arm64.tar.gz",
		},

		// The bug this replaces: "win" is inside "darwin", so a darwin build
		// used to be installed on a Windows host.
		{
			name:   "a darwin build is not a windows build",
			assets: []string{"tool-darwin-amd64.tar.gz"},
			goos:   "windows", goarch: "amd64",
			wantErr: true,
		},
		{
			name:   "windows still matches win",
			assets: []string{"tool-win-amd64.zip", "tool-darwin-amd64.zip"},
			goos:   "windows", goarch: "amd64",
			want: "tool-win-amd64.zip",
		},

		// Architecture must match too, or an amd64 binary lands on arm64.
		{
			name:   "other architecture is refused",
			assets: []string{"tool-linux-x86_64.tar.gz"},
			goos:   "linux", goarch: "arm64",
			wantErr: true,
		},
		{
			name:   "386 does not match x86_64",
			assets: []string{"tool-linux-x86_64.tar.gz", "tool-linux-i386.tar.gz"},
			goos:   "linux", goarch: "386",
			want: "tool-linux-i386.tar.gz",
		},

		// "any" states a portable build.
		{
			name:   "any platform",
			assets: []string{"tool-any-any.tar.gz"},
			goos:   "linux", goarch: "arm64",
			want: "tool-any-any.tar.gz",
		},
		{
			name:   "any architecture, real os",
			assets: []string{"tool-linux-any.tar.gz", "tool-linux-amd64.tar.gz"},
			goos:   "linux", goarch: "arm64",
			want: "tool-linux-any.tar.gz",
		},
		{
			name:   "a concrete match beats any",
			assets: []string{"tool-any-any.tar.gz", "tool-linux-arm64.tar.gz"},
			goos:   "linux", goarch: "arm64",
			want: "tool-linux-arm64.tar.gz",
		},
		{
			name:   "a name saying nothing is portable too",
			assets: []string{"tool.tar.gz"},
			goos:   "linux", goarch: "arm64",
			want: "tool.tar.gz",
		},

		// A universal macOS binary runs on either architecture.
		{
			name:   "universal on arm64",
			assets: []string{"tool-macos-universal.tar.gz", "tool-macos-x86_64.tar.gz"},
			goos:   "darwin", goarch: "arm64",
			want: "tool-macos-universal.tar.gz",
		},
		{
			name:   "universal on amd64",
			assets: []string{"tool-macos-universal.tar.gz", "tool-macos-arm64.tar.gz"},
			goos:   "darwin", goarch: "amd64",
			want: "tool-macos-universal.tar.gz",
		},
		{
			name:   "universal2 is the same idea",
			assets: []string{"tool-darwin-universal2.tar.gz"},
			goos:   "darwin", goarch: "arm64",
			want: "tool-darwin-universal2.tar.gz",
		},
		{
			name:   "universal is a darwin idea only",
			assets: []string{"tool-linux-arm64.tar.gz", "tool-linux-universal.tar.gz"},
			goos:   "linux", goarch: "arm64",
			want: "tool-linux-arm64.tar.gz",
		},

		// Side files are never candidates.
		{
			name:   "checksums ignored",
			assets: []string{"tool-linux-arm64.tar.gz.sha256sum", "tool-linux-arm64.tar.gz"},
			goos:   "linux", goarch: "arm64",
			want: "tool-linux-arm64.tar.gz",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SelectAsset(assets(tc.assets...), tc.goos, tc.goarch)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %q", got.Name)
				}
				// The error should say what the release does publish.
				for _, n := range tc.assets {
					if !strings.Contains(err.Error(), n) {
						t.Errorf("error does not mention %q: %v", n, err)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Name != tc.want {
				t.Fatalf("got %q, want %q", got.Name, tc.want)
			}
		})
	}
}

func TestHasToken(t *testing.T) {
	tests := []struct {
		name, token string
		want        bool
	}{
		{"tool-linux-arm64.tar.gz", "linux", true},
		{"tool_linux_arm64.tar.gz", "linux", true},
		{"toollinuxarm64.tar.gz", "linux", false},
		{"tool-darwin-amd64.tar.gz", "win", false},
		{"tool-win-amd64.zip", "win", true},
		{"tool-windows-amd64.zip", "win", false},
		{"tool-linux-x86_64.tar.gz", "x86_64", true},
		{"tool-linux-arm64e.tar.gz", "arm64", false},
	}

	for _, tc := range tests {
		if got := hasToken(tc.name, tc.token); got != tc.want {
			t.Errorf("hasToken(%q, %q) = %v, want %v", tc.name, tc.token, got, tc.want)
		}
	}
}
