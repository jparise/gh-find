package cmd

import (
	"reflect"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jparise/gh-find/internal/finder"
	"github.com/jparise/gh-find/internal/github"
	"github.com/spf13/cobra"
)

func TestOutputMode(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr bool
		want    outputMode
	}{
		{
			name:    "auto",
			value:   "auto",
			wantErr: false,
			want:    outputAuto,
		},
		{
			name:    "always",
			value:   "always",
			wantErr: false,
			want:    outputAlways,
		},
		{
			name:    "never",
			value:   "never",
			wantErr: false,
			want:    outputNever,
		},
		{
			name:    "invalid value",
			value:   "invalid",
			wantErr: true,
		},
		{
			name:    "empty string",
			value:   "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var m outputMode
			err := m.Set(tt.value)

			if tt.wantErr {
				if err == nil {
					t.Errorf("outputMode.Set(%q) expected error, got nil", tt.value)
				}
				return
			}

			if err != nil {
				t.Errorf("outputMode.Set(%q) unexpected error: %v", tt.value, err)
				return
			}

			if m != tt.want {
				t.Errorf("outputMode.Set(%q) = %v, want %v", tt.value, m, tt.want)
			}
		})
	}
}

func TestJobsCount(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr bool
		want    jobsCount
	}{
		{
			name:    "valid minimum",
			value:   "1",
			wantErr: false,
			want:    jobsCount(1),
		},
		{
			name:    "valid maximum",
			value:   strconv.Itoa(maxJobs),
			wantErr: false,
			want:    jobsCount(maxJobs),
		},
		{
			name:    "valid middle",
			value:   "10",
			wantErr: false,
			want:    jobsCount(10),
		},
		{
			name:    "invalid below range",
			value:   "0",
			wantErr: true,
		},
		{
			name:    "invalid above range",
			value:   strconv.Itoa(maxJobs + 1),
			wantErr: true,
		},
		{
			name:    "invalid non-numeric",
			value:   "abc",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var j jobsCount
			err := j.Set(tt.value)

			if tt.wantErr {
				if err == nil {
					t.Errorf("jobsCount.Set(%q) expected error, got nil", tt.value)
				}
				return
			}

			if err != nil {
				t.Errorf("jobsCount.Set(%q) unexpected error: %v", tt.value, err)
				return
			}

			if j != tt.want {
				t.Errorf("jobsCount.Set(%q) = %v, want %v", tt.value, j, tt.want)
			}
		})
	}
}

func TestByteSize(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr bool
		want    byteSize
	}{
		// Plain bytes
		{name: "plain number", value: "1024", want: byteSize(1024)},
		{name: "zero", value: "0", wantErr: true},
		{name: "bytes suffix", value: "500b", want: byteSize(500)},
		{name: "bytes uppercase", value: "500B", want: byteSize(500)},

		// Kilobytes
		{name: "kilobytes", value: "1k", want: byteSize(1024)},
		{name: "kilobytes kb", value: "10kb", want: byteSize(10240)},
		{name: "kilobytes uppercase", value: "5K", want: byteSize(5120)},
		{name: "kilobytes kib", value: "2kib", want: byteSize(2048)},
		{name: "kilobytes uppercase KB", value: "3KB", want: byteSize(3072)},

		// Megabytes
		{name: "megabytes", value: "1m", want: byteSize(1048576)},
		{name: "megabytes mb", value: "5mb", want: byteSize(5242880)},
		{name: "megabytes uppercase", value: "2M", want: byteSize(2097152)},
		{name: "megabytes MiB", value: "3MiB", want: byteSize(3145728)},

		// Gigabytes
		{name: "gigabytes", value: "1g", want: byteSize(1073741824)},
		{name: "gigabytes gb", value: "2gb", want: byteSize(2147483648)},
		{name: "gigabytes uppercase", value: "1G", want: byteSize(1073741824)},
		{name: "gigabytes GiB", value: "1GiB", want: byteSize(1073741824)},

		// Terabytes
		{name: "terabytes", value: "1t", want: byteSize(1099511627776)},
		{name: "terabytes tb", value: "2tb", want: byteSize(2199023255552)},
		{name: "terabytes TiB", value: "1TiB", want: byteSize(1099511627776)},

		// Petabytes
		{name: "petabytes", value: "1p", want: byteSize(1125899906842624)},
		{name: "petabytes pb", value: "1pb", want: byteSize(1125899906842624)},
		{name: "petabytes PiB", value: "1PiB", want: byteSize(1125899906842624)},

		// Whitespace handling
		{name: "leading whitespace", value: "  10m", want: byteSize(10485760)},
		{name: "trailing whitespace", value: "10m  ", want: byteSize(10485760)},
		{name: "whitespace around", value: "  10m  ", want: byteSize(10485760)},
		{name: "whitespace before unit", value: "10 m", want: byteSize(10485760)},

		// Error cases
		{name: "empty string", value: "", wantErr: true},
		{name: "invalid number", value: "abc", wantErr: true},
		{name: "invalid unit", value: "10x", wantErr: true},
		{name: "negative number", value: "-10m", wantErr: true},
		{name: "just a unit", value: "mb", wantErr: true},
		{name: "decimal rejected", value: "1.5k", wantErr: true},
		{name: "overflow", value: "10000p", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b byteSize
			err := b.Set(tt.value)

			if tt.wantErr {
				if err == nil {
					t.Errorf("byteSize.Set(%q) expected error, got nil", tt.value)
				}
				return
			}

			if err != nil {
				t.Errorf("byteSize.Set(%q) unexpected error: %v", tt.value, err)
				return
			}

			if b != tt.want {
				t.Errorf("byteSize.Set(%q) = %v, want %v", tt.value, b, tt.want)
			}
		})
	}
}

func TestExtensionsFlag(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   []string
	}{
		{
			name:   "single extension with dot",
			values: []string{".go"},
			want:   []string{".go"},
		},
		{
			name:   "single extension without dot",
			values: []string{"go"},
			want:   []string{".go"},
		},
		{
			name:   "mixed extensions",
			values: []string{".go", "md", ".txt", "js"},
			want:   []string{".go", ".md", ".txt", ".js"},
		},
		{
			name:   "empty extension",
			values: []string{""},
			want:   []string{"."},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var f extensionsFlag
			for _, v := range tt.values {
				if err := f.Set(v); err != nil {
					t.Errorf("extensionsFlag.Set(%q) unexpected error: %v", v, err)
					return
				}
			}

			if !slices.Equal([]string(f), tt.want) {
				t.Errorf("extensionsFlag = %v, want %v", f, tt.want)
			}
		})
	}
}

func TestExcludeFlag(t *testing.T) {
	const glob = "*.{go,md}"
	cmd := &cobra.Command{}
	var patterns []string
	registerExcludeFlag(cmd, &patterns)
	if err := cmd.ParseFlags([]string{"-E", glob}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(patterns, []string{glob}) {
		t.Errorf("exclude patterns = %q, want [%q]", patterns, glob)
	}
}

func TestRepoTypesFlag(t *testing.T) {
	const (
		archives = "archives"
		forks    = "forks"
	)
	tests := []struct {
		name    string
		values  []string
		wantErr bool
		want    github.RepoTypes
	}{
		{
			name: "default sources",
			want: github.RepoTypes{Sources: true},
		},
		{
			name:   "forks replace default",
			values: []string{forks},
			want:   github.RepoTypes{Forks: true},
		},
		{
			name:    "empty selection",
			values:  []string{""},
			wantErr: true,
		},
		{
			name:    "blank selection",
			values:  []string{" "},
			wantErr: true,
		},
		{
			name:   "mirrors only",
			values: []string{"mirrors"},
			want:   github.RepoTypes{Mirrors: true},
		},
		{
			name:   "archives only",
			values: []string{archives},
			want:   github.RepoTypes{Archives: true},
		},
		{
			name:   "repeated flags",
			values: []string{archives, forks},
			want:   github.RepoTypes{Forks: true, Archives: true},
		},
		{
			name:   "comma-separated types with whitespace",
			values: []string{"sources, forks ,"},
			want:   github.RepoTypes{Sources: true, Forks: true},
		},
		{
			name:   "all (single)",
			values: []string{"all"},
			want:   github.RepoTypes{}.All(),
		},
		{
			name:   "all (mixed)",
			values: []string{"all", "sources"},
			want:   github.RepoTypes{}.All(),
		},
		{
			name:    "invalid type",
			values:  []string{"invalid"},
			wantErr: true,
		},
		{
			name:    "multiline value",
			values:  []string{"forks\ninvalid"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &cobra.Command{}
			var values []string
			registerRepoTypesFlag(cmd, &values)
			var args []string
			for _, value := range tt.values {
				args = append(args, "--repo-types", value)
			}
			if err := cmd.ParseFlags(args); err != nil {
				t.Fatal(err)
			}
			got, err := parseRepoTypes(values)
			if (err != nil) != tt.wantErr {
				t.Fatalf("%q: error = %v, want error: %v", args, err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("%q: selected %v, want %v", args, got, tt.want)
			}
		})
	}
}

func TestParseRepoSpec(t *testing.T) {
	tests := []struct {
		name    string
		spec    string
		want    finder.RepoSpec
		wantErr bool
	}{
		{
			name: "owner only",
			spec: "octocat",
			want: finder.RepoSpec{Owner: "octocat", Repo: "", Ref: ""},
		},
		{
			name: "owner and repo",
			spec: "octocat/hello-world",
			want: finder.RepoSpec{Owner: "octocat", Repo: "hello-world", Ref: ""},
		},
		{
			name: "repo with ref",
			spec: "cli/cli@trunk",
			want: finder.RepoSpec{Owner: "cli", Repo: "cli", Ref: "trunk"},
		},
		{
			name: "repo with empty ref",
			spec: "cli/cli@",
			want: finder.RepoSpec{Owner: "cli", Repo: "cli", Ref: ""},
		},
		{
			name:    "owner with ref not allowed",
			spec:    "octocat@main",
			wantErr: true,
		},
		{
			name:    "too many slashes",
			spec:    "owner/repo/extra",
			wantErr: true,
		},
		{
			name:    "empty string",
			spec:    "",
			wantErr: true,
		},
		{
			name:    "just slash",
			spec:    "/",
			wantErr: true,
		},
		{
			name:    "empty owner",
			spec:    "/repo",
			wantErr: true,
		},
		{
			name:    "empty repo",
			spec:    "owner/",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseRepoSpec(tt.spec)
			if (err != nil) != tt.wantErr {
				t.Errorf("parseRepoSpec(%q) error = %v, wantErr %v", tt.spec, err, tt.wantErr)
				return
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("parseRepoSpec(%q) = %+v, want %+v", tt.spec, got, tt.want)
			}
		})
	}
}

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		wantPattern string
		wantRepos   []finder.RepoSpec
		wantErr     bool
	}{
		{
			name:    "no args",
			args:    []string{},
			wantErr: true,
		},
		{
			name:        "single repo defaults to star pattern",
			args:        []string{"cli/cli"},
			wantPattern: "*",
			wantRepos:   []finder.RepoSpec{{Owner: "cli", Repo: "cli"}},
		},
		{
			name:        "pattern with multiple repos",
			args:        []string{"*.go", "cli/cli", "cli/go-gh"},
			wantPattern: "*.go",
			wantRepos: []finder.RepoSpec{
				{Owner: "cli", Repo: "cli"},
				{Owner: "cli", Repo: "go-gh"},
			},
		},
		{
			name:        "repos with refs",
			args:        []string{"*.go", "cli/cli@main", "golang/go@release-branch.go1.21"},
			wantPattern: "*.go",
			wantRepos: []finder.RepoSpec{
				{Owner: "cli", Repo: "cli", Ref: "main"},
				{Owner: "golang", Repo: "go", Ref: "release-branch.go1.21"},
			},
		},
		{
			name:        "empty pattern defaults to star",
			args:        []string{"", "cli/cli"},
			wantPattern: "*",
			wantRepos:   []finder.RepoSpec{{Owner: "cli", Repo: "cli"}},
		},
		{
			name:    "invalid repo spec",
			args:    []string{"*.go", "owner/repo/extra"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pattern, repos, err := parseArgs(tt.args)

			if tt.wantErr {
				if err == nil {
					t.Errorf("parseArgs(%v) expected error, got nil", tt.args)
				}
				return
			}

			if err != nil {
				t.Errorf("parseArgs(%v) unexpected error: %v", tt.args, err)
				return
			}

			if pattern != tt.wantPattern {
				t.Errorf("parseArgs(%v) pattern = %q, want %q", tt.args, pattern, tt.wantPattern)
			}

			if !reflect.DeepEqual(repos, tt.wantRepos) {
				t.Errorf("parseArgs(%v) repos = %+v, want %+v", tt.args, repos, tt.wantRepos)
			}
		})
	}
}

func TestTimeDuration(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    time.Duration
		wantErr bool
	}{
		// Duration formats
		{
			name:  "hours",
			value: "10h",
			want:  10 * time.Hour,
		},
		{
			name:  "days",
			value: "2d",
			want:  48 * time.Hour,
		},
		{
			name:  "weeks",
			value: "2weeks",
			want:  14 * 24 * time.Hour,
		},

		// Absolute date (converted to duration)
		// synctest fake clock is at 2000-01-01 00:00:00 UTC
		{
			name:  "absolute date",
			value: "1999-12-25T00:00:00Z",
			want:  7 * 24 * time.Hour,
		},

		// Error cases
		{
			name:    "invalid duration",
			value:   "invalid",
			wantErr: true,
		},
		{
			name:    "invalid date",
			value:   "2024-13-45",
			wantErr: true,
		},
		{
			name:    "empty string",
			value:   "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				t.Helper()
				var d timeDuration
				err := d.Set(tt.value)

				if tt.wantErr {
					if err == nil {
						t.Errorf("timeDuration.Set(%q) expected error, got nil", tt.value)
					}
					return
				}

				if err != nil {
					t.Errorf("timeDuration.Set(%q) unexpected error: %v", tt.value, err)
					return
				}

				got := time.Duration(d)
				if got != tt.want {
					t.Errorf("got %v, want %v", got, tt.want)
				}
			})
		})
	}
}

func TestParseByteSizeAllowsZero(t *testing.T) {
	if got, err := parseByteSize("0"); err != nil || got != 0 {
		t.Errorf("parseByteSize(0) = %d, %v; want 0, nil", got, err)
	}
}
