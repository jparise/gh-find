package finder

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jparise/gh-find/internal/github"
)

func treePaths(entries []github.TreeEntry) []string {
	paths := make([]string, len(entries))
	for i, e := range entries {
		paths[i] = e.Path
	}
	return paths
}

func TestFilterByType(t *testing.T) {
	entries := []github.TreeEntry{
		{Path: "regular", Mode: "100644"},
		{Path: "group-writable", Mode: "100664"},
		{Path: "directory-1", Mode: "040000"},
		{Path: "directory-2", Mode: "040000"},
		{Path: "executable-1", Mode: "100755"},
		{Path: "executable-2", Mode: "100755"},
		{Path: "symlink-1", Mode: "120000"},
		{Path: "symlink-2", Mode: "120000"},
		{Path: "submodule-1", Mode: "160000"},
		{Path: "submodule-2", Mode: "160000"},
	}

	tests := []struct {
		name      string
		entries   []github.TreeEntry
		types     []github.FileType
		wantPaths []string
	}{
		{name: "files", types: []github.FileType{github.FileTypeFile}, wantPaths: treePaths(entries[:2])},
		{name: "directories", types: []github.FileType{github.FileTypeDirectory}, wantPaths: treePaths(entries[2:4])},
		{name: "executables", types: []github.FileType{github.FileTypeExecutable}, wantPaths: treePaths(entries[4:6])},
		{name: "symlinks", types: []github.FileType{github.FileTypeSymlink}, wantPaths: treePaths(entries[6:8])},
		{name: "submodules", types: []github.FileType{github.FileTypeSubmodule}, wantPaths: treePaths(entries[8:])},
		{name: "files or directories", types: []github.FileType{github.FileTypeFile, github.FileTypeDirectory}, wantPaths: treePaths(entries[:4])},
		{name: "executables or symlinks", types: []github.FileType{github.FileTypeExecutable, github.FileTypeSymlink}, wantPaths: treePaths(entries[4:8])},
		{name: "no filter", wantPaths: treePaths(entries)},
		{name: "no matches", entries: entries[:2], types: []github.FileType{github.FileTypeDirectory}},
		{name: "empty input", entries: []github.TreeEntry{}, types: []github.FileType{github.FileTypeFile}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := tt.entries
			if input == nil {
				input = entries
			}
			got := treePaths(filterByType(slices.Clone(input), tt.types))
			if !slices.Equal(got, tt.wantPaths) {
				t.Errorf("got %v, want %v", got, tt.wantPaths)
			}
		})
	}
}

func TestFilterBySize(t *testing.T) {
	entries := []github.TreeEntry{
		{Path: "size-0", Size: 0},
		{Path: "size-100", Size: 100},
		{Path: "size-500", Size: 500},
		{Path: "size-750", Size: 750},
		{Path: "size-1000", Size: 1000},
		{Path: "size-2000", Size: 2000},
	}

	tests := []struct {
		name      string
		entries   []github.TreeEntry
		minSize   int64
		maxSize   int64
		wantPaths []string
	}{
		{name: "minimum", minSize: 500, wantPaths: treePaths(entries[2:])},
		{name: "maximum", maxSize: 1000, wantPaths: treePaths(entries[:5])},
		{name: "range", minSize: 500, maxSize: 1000, wantPaths: treePaths(entries[2:5])},
		{name: "no filter", wantPaths: treePaths(entries)},
		{name: "minimum excludes zero", minSize: 1, wantPaths: treePaths(entries[1:])},
		{name: "impossible range", minSize: 1000, maxSize: 100},
		{name: "empty input", entries: []github.TreeEntry{}, minSize: 100, maxSize: 1000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := tt.entries
			if input == nil {
				input = entries
			}
			got := treePaths(filterBySize(slices.Clone(input), tt.minSize, tt.maxSize))
			if !slices.Equal(got, tt.wantPaths) {
				t.Errorf("got %v, want %v", got, tt.wantPaths)
			}
		})
	}
}

func TestFilterByPattern(t *testing.T) {
	entries := []github.TreeEntry{
		{Path: "main.go"},
		{Path: "cmd/root.go"},
		{Path: "internal/foo/bar.go"},
		{Path: "README.md"},
		{Path: "Test.GO"},
	}

	tests := []struct {
		name       string
		pattern    string
		fullPath   bool
		ignoreCase bool
		wantPaths  []string
	}{
		{
			name:      "simple wildcard basename",
			pattern:   "*.go",
			fullPath:  false,
			wantPaths: []string{"main.go", "cmd/root.go", "internal/foo/bar.go"},
		},
		{
			name:      "glob pattern with fullpath",
			pattern:   "**/*.go",
			fullPath:  true,
			wantPaths: []string{"main.go", "cmd/root.go", "internal/foo/bar.go"},
		},
		{
			name:       "case insensitive",
			pattern:    "*.go",
			fullPath:   false,
			ignoreCase: true,
			wantPaths:  []string{"main.go", "cmd/root.go", "internal/foo/bar.go", "Test.GO"},
		},
		{
			name:      "specific filename",
			pattern:   "README.md",
			fullPath:  false,
			wantPaths: []string{"README.md"},
		},
		{
			name:      "no matches",
			pattern:   "*.py",
			fullPath:  false,
			wantPaths: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := filterByPattern(slices.Clone(entries), tt.pattern, tt.fullPath, tt.ignoreCase)

			if !slices.Equal(treePaths(got), tt.wantPaths) {
				t.Errorf("got %v, want %v", treePaths(got), tt.wantPaths)
			}
		})
	}
}

func TestFilterByExcludes(t *testing.T) {
	entries := []github.TreeEntry{
		{Path: "main.go"},
		{Path: "main_test.go"},
		{Path: "cmd/root.go"},
		{Path: "cmd/root_test.go"},
		{Path: "README.md"},
		{Path: "UPPER_test.go"},
	}

	tests := []struct {
		name       string
		excludes   []string
		fullPath   bool
		ignoreCase bool
		wantPaths  []string
	}{
		{
			name:      "exclude test files basename",
			excludes:  []string{"*_test.go"},
			fullPath:  false,
			wantPaths: []string{"main.go", "cmd/root.go", "README.md"},
		},
		{
			name:      "multiple excludes",
			excludes:  []string{"*_test.go", "README.*"},
			fullPath:  false,
			wantPaths: []string{"main.go", "cmd/root.go"},
		},
		{
			name:     "brace alternatives",
			excludes: []string{"*.{go,md}"},
		},
		{
			name:      "no excludes",
			excludes:  []string{},
			fullPath:  false,
			wantPaths: []string{"main.go", "main_test.go", "cmd/root.go", "cmd/root_test.go", "README.md", "UPPER_test.go"},
		},
		{
			name:      "exclude with fullpath",
			excludes:  []string{"cmd/*"},
			fullPath:  true,
			wantPaths: []string{"main.go", "main_test.go", "README.md", "UPPER_test.go"},
		},
		{
			name:       "case insensitive exclude - single pattern",
			excludes:   []string{"*_TEST.go"},
			fullPath:   false,
			ignoreCase: true,
			wantPaths:  []string{"main.go", "cmd/root.go", "README.md"},
		},
		{
			name:       "case insensitive exclude - multiple patterns",
			excludes:   []string{"*_TEST.go", "readme.*"},
			fullPath:   false,
			ignoreCase: true,
			wantPaths:  []string{"main.go", "cmd/root.go"},
		},
		{
			name:       "case insensitive with fullpath",
			excludes:   []string{"CMD/*"},
			fullPath:   true,
			ignoreCase: true,
			wantPaths:  []string{"main.go", "main_test.go", "README.md", "UPPER_test.go"},
		},
		{
			name:       "case sensitive - should not match different case",
			excludes:   []string{"*_TEST.go"},
			fullPath:   false,
			ignoreCase: false,
			wantPaths:  []string{"main.go", "main_test.go", "cmd/root.go", "cmd/root_test.go", "README.md", "UPPER_test.go"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := filterByExcludes(slices.Clone(entries), tt.excludes, tt.fullPath, tt.ignoreCase)

			if !slices.Equal(treePaths(got), tt.wantPaths) {
				t.Errorf("got %v, want %v", treePaths(got), tt.wantPaths)
			}
		})
	}
}

func TestFindInvalidGlobs(t *testing.T) {
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_HOST", "github.com")
	t.Setenv("GH_DEBUG", "")
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected API request for invalid glob: %s", r.URL.Path)
		http.NotFound(w, r)
	}))

	for _, tt := range []struct {
		pattern, exclude, want string
	}{
		{"[", "", `invalid pattern "["`},
		{"*", "[", `invalid exclude pattern "["`},
	} {
		err := Find(t.Context(), io.Discard, io.Discard, false, false, &Options{
			Pattern:   tt.pattern,
			Excludes:  []string{tt.exclude},
			RepoSpecs: []RepoSpec{{Owner: "example", Repo: "project"}},
			Jobs:      1,
			ClientOpts: github.ClientOptions{
				AuthToken:    "unused",
				DisableCache: true,
				Transport:    server.Client().Transport,
			},
		})
		if err == nil || err.Error() != tt.want {
			t.Errorf("Find() = %v, want %q", err, tt.want)
		}
	}
}

func TestFilterByExtension(t *testing.T) {
	entries := []github.TreeEntry{
		{Path: "main.go"},
		{Path: "README.md"},
		{Path: "config.yaml"},
		{Path: "Test.GO"},
		{Path: "noext"},
	}

	tests := []struct {
		name       string
		extensions []string
		ignoreCase bool
		wantPaths  []string
	}{
		{
			name:       "single extension",
			extensions: []string{".go"},
			wantPaths:  []string{"main.go"},
		},
		{
			name:       "multiple extensions",
			extensions: []string{".go", ".md"},
			wantPaths:  []string{"main.go", "README.md"},
		},
		{
			name:       "case insensitive",
			extensions: []string{".go"},
			ignoreCase: true,
			wantPaths:  []string{"main.go", "Test.GO"},
		},
		{
			name:       "no match",
			extensions: []string{".py"},
			wantPaths:  []string{},
		},
		{
			name:       "empty extensions list",
			extensions: []string{},
			wantPaths:  []string{"main.go", "README.md", "config.yaml", "Test.GO", "noext"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := filterByExtension(slices.Clone(entries), tt.extensions, tt.ignoreCase)

			if !slices.Equal(treePaths(got), tt.wantPaths) {
				t.Errorf("got %v, want %v", treePaths(got), tt.wantPaths)
			}
		})
	}
}

func TestFilterByDate(t *testing.T) {
	now := time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC)
	oneWeekAgo := now.Add(-7 * 24 * time.Hour)
	twoWeeksAgo := now.Add(-14 * 24 * time.Hour)
	threeWeeksAgo := now.Add(-21 * 24 * time.Hour)

	entries := []github.TreeEntry{
		{Path: "recent.go"},
		{Path: "week.go"},
		{Path: "twoweeks.go"},
		{Path: "old.go"},
		{Path: "nodate.go"},
	}
	commitDates := map[string]time.Time{
		entries[0].Path: now,
		entries[1].Path: oneWeekAgo,
		entries[2].Path: twoWeeksAgo,
		entries[3].Path: threeWeeksAgo,
	}

	tests := []struct {
		name          string
		commitDates   map[string]time.Time
		changedAfter  *time.Time
		changedBefore *time.Time
		wantPaths     []string
	}{
		{name: "no filters", wantPaths: treePaths(entries)},
		{name: "changed after", changedAfter: &oneWeekAgo, wantPaths: treePaths(entries[:2])},
		{name: "changed before", changedBefore: &twoWeeksAgo, wantPaths: treePaths(entries[2:4])},
		{name: "date range", changedAfter: &threeWeeksAgo, changedBefore: &oneWeekAgo, wantPaths: treePaths(entries[1:4])},
		{
			name:         "no matches: too old",
			commitDates:  map[string]time.Time{entries[2].Path: twoWeeksAgo, entries[3].Path: threeWeeksAgo},
			changedAfter: &now,
		},
		{
			name:          "no matches: too new",
			commitDates:   map[string]time.Time{entries[0].Path: now, entries[1].Path: oneWeekAgo},
			changedBefore: &threeWeeksAgo,
		},
		{
			name:         "missing commit data",
			commitDates:  map[string]time.Time{entries[0].Path: now, entries[1].Path: oneWeekAgo},
			changedAfter: &twoWeeksAgo,
			wantPaths:    treePaths(entries[:2]),
		},
		{name: "empty commit data", commitDates: map[string]time.Time{}, changedAfter: &oneWeekAgo},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := tt.commitDates
			if input == nil {
				input = commitDates
			}
			got := treePaths(filterByDate(input, slices.Clone(entries), tt.changedAfter, tt.changedBefore))
			if !slices.Equal(got, tt.wantPaths) {
				t.Errorf("got %v, want %v", got, tt.wantPaths)
			}
		})
	}
}

func TestDateSearchUsesSameCommit(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_HOST", "github.com")
	t.Setenv("GH_DEBUG", "")

	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body string
		switch r.Method + " " + r.URL.Path {
		case "GET /repos/acme/project":
			body = `{"name":"project","full_name":"acme/project","owner":{"login":"acme"},"default_branch":"main","size":1}`
		case "GET /repos/acme/project/commits/main":
			body = `{"sha":"` + sha + `"}`
		case "GET /repos/acme/project/git/trees/" + sha:
			body = `{"tree":[{"path":"main.go","mode":"100644"}]}`
		case "POST /graphql":
			var request struct{ Query string }
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Errorf("decode history request: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if !strings.Contains(request.Query, `object(oid:"`+sha+`")`) {
				t.Errorf("history did not query commit %s: %s", sha, request.Query)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			body = `{"data":{"repository":{"object":{"file0":{"nodes":[{"committedDate":"2024-01-15T10:30:00Z"}]}}}}}`
		default:
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	var stdout strings.Builder
	cutoff := time.Unix(0, 0)
	if err := Find(t.Context(), &stdout, io.Discard, false, false, &Options{
		Pattern:      "*",
		RepoSpecs:    []RepoSpec{{Owner: "acme", Repo: "project"}},
		ChangedAfter: &cutoff,
		Null:         true,
		Jobs:         1,
		ClientOpts: github.ClientOptions{
			AuthToken:    "fake-token",
			DisableCache: true,
			Transport:    server.Client().Transport,
		},
	}); err != nil {
		t.Fatal(err)
	}
	if got, want := stdout.String(), "acme/project:main.go\x00"; got != want {
		t.Errorf("Find output = %q, want %q", got, want)
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func outputTestClient(t *testing.T) github.ClientOptions {
	t.Helper()
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_HOST", "github.com")
	t.Setenv("GH_DEBUG", "")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/acme/{repo}", func(w http.ResponseWriter, r *http.Request) {
		repo := r.PathValue("repo")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"name":"`+repo+`","full_name":"acme/`+repo+`","owner":{"login":"acme"},"default_branch":"main","size":1}`)
	})
	mux.HandleFunc("GET /repos/acme/{repo}/git/trees/main", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.PathValue("repo") {
		case "matches":
			_, _ = io.WriteString(w, `{"tree":[{"path":"match.go","mode":"100644"},{"path":"next.go","mode":"100644"}]}`)
		case "no-matches":
			_, _ = io.WriteString(w, `{"tree":[{"path":"README.md","mode":"100644"}]}`)
		default:
			t.Errorf("unexpected tree request after stdout failed: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	server := httptest.NewTestServer(t, mux)
	return github.ClientOptions{
		AuthToken:    "fake-token",
		DisableCache: true,
		Transport:    server.Client().Transport,
	}
}

type cancelWriter struct {
	cancel context.CancelFunc
	writes int
}

func (w *cancelWriter) Write(p []byte) (int, error) {
	w.writes++
	w.cancel()
	return len(p), nil
}

func TestFindCancelsDuringOutput(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stdout := &cancelWriter{cancel: cancel}
	err := Find(ctx, stdout, io.Discard, false, false, &Options{
		Pattern:    "*.go",
		RepoSpecs:  []RepoSpec{{Owner: "acme", Repo: "matches"}},
		Jobs:       1,
		ClientOpts: outputTestClient(t),
	})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Find() = %v, want context.Canceled", err)
	}
	if stdout.writes != 1 {
		t.Errorf("got %d writes, want 1", stdout.writes)
	}
}

func TestFindReturnsStdoutError(t *testing.T) {
	writeErr := errors.New("stdout unavailable")
	err := Find(t.Context(), failingWriter{writeErr}, io.Discard, false, false, &Options{
		Pattern: "*.go",
		RepoSpecs: []RepoSpec{
			{Owner: "acme", Repo: "no-matches"},
			{Owner: "acme", Repo: "matches"},
			{Owner: "acme", Repo: "queued"},
		},
		Jobs:       1,
		ClientOpts: outputTestClient(t),
	})
	if !errors.Is(err, writeErr) {
		t.Fatalf("Find() = %v, want %v", err, writeErr)
	}
}

func TestCancelsWhileWaitingForWorker(t *testing.T) {
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_HOST", "")
	t.Setenv("GH_DEBUG", "")

	synctest.Test(t, func(t *testing.T) {
		var treeStarted, treeCanceled bool
		releaseHandler := make(chan struct{})
		defer close(releaseHandler)
		mux := http.NewServeMux()
		mux.HandleFunc("GET /repos/octocat/{repo}", func(w http.ResponseWriter, r *http.Request) {
			repo := r.PathValue("repo")
			w.Header().Set("Content-Type", "application/json")
			if _, err := io.WriteString(w, `{"name":"`+repo+`","full_name":"octocat/`+repo+`","owner":{"login":"octocat"},"default_branch":"main","size":1}`); err != nil {
				t.Errorf("write repository response: %v", err)
			}
		})
		mux.HandleFunc("GET /repos/octocat/first/git/trees/main", func(_ http.ResponseWriter, r *http.Request) {
			treeStarted = true
			select {
			case <-r.Context().Done():
				treeCanceled = true
			case <-releaseHandler:
			}
		})
		mux.HandleFunc("GET /repos/octocat/second/git/trees/main", func(w http.ResponseWriter, r *http.Request) {
			t.Error("second tree request reached the server")
			http.NotFound(w, r)
		})
		server := httptest.NewTestServer(t, mux)
		opts := &Options{
			Pattern:   "*",
			RepoSpecs: []RepoSpec{{Owner: "octocat", Repo: "first"}, {Owner: "octocat", Repo: "second"}},
			Jobs:      1,
			ClientOpts: github.ClientOptions{
				AuthToken:    "fake-token",
				DisableCache: true,
				Transport:    server.Client().Transport,
			},
		}

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		// Hold the first worker in its cancellation warning to check that Find waits for it.
		warnings, stderr := io.Pipe()
		defer warnings.Close()
		result := make(chan error, 1)
		go func() {
			defer stderr.Close()
			result <- Find(ctx, io.Discard, stderr, false, false, opts)
		}()

		synctest.Wait()
		if !treeStarted {
			t.Fatal("first tree request did not reach the server")
		}
		cancel()
		synctest.Wait()
		if !treeCanceled {
			t.Error("server did not observe cancellation of the first tree request")
		}
		select {
		case err := <-result:
			t.Fatalf("Find returned %v before the first worker finished", err)
		default:
		}

		var logged []byte
		go func() { logged, _ = io.ReadAll(warnings) }()
		synctest.Wait()
		select {
		case err := <-result:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("Find error = %v, want context.Canceled", err)
			}
		default:
			t.Fatal("Find did not return after the first worker finished")
		}
		if strings.Contains(string(logged), "octocat/second:") {
			t.Errorf("second worker started after cancellation: %s", logged)
		}
	})
}
