package finder

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"sync"

	"github.com/jparise/gh-find/internal/github"
)

const (
	ansiCyan      = "0;36"
	ansiBoldGreen = "0;1;32"
	ansiWhite     = "0;37"
	ansiYellow    = "0;33"
)

// Output handles all output formatting with optional color and hyperlink support.
type Output struct {
	mu         sync.Mutex
	stdout     io.Writer
	stderr     io.Writer
	colorize   bool
	hyperlinks bool
	null       bool
}

// NewOutput creates a new Output with optional color and hyperlink support.
func NewOutput(stdout, stderr io.Writer, colorize, hyperlinks bool) *Output {
	return &Output{stdout: stdout, stderr: stderr, colorize: colorize, hyperlinks: hyperlinks}
}

func (o *Output) color(code, text string) string {
	if !o.colorize {
		return text
	}
	return "\033[" + code + "m" + text + "\033[0m"
}

type outputWriteError struct{ cause error }

func (e *outputWriteError) Error() string { return e.cause.Error() }
func (e *outputWriteError) Unwrap() error { return e.cause }

// Match writes a file match and returns any cancellation or write error.
func (o *Output) Match(ctx context.Context, repo github.Repository, path string) error {
	repoName := repo.Name
	if repo.ExplicitRef {
		repoName += "@" + repo.Ref
	}

	formatted := fmt.Sprintf("%s/%s:%s",
		o.color(ansiCyan, repo.Owner),
		o.color(ansiBoldGreen, repoName),
		o.color(ansiWhite, path))

	if o.hyperlinks {
		filePath := (&url.URL{Path: path}).EscapedPath()
		link := fmt.Sprintf("%s/blob/%s/%s", repo.URL, url.PathEscape(repo.Ref), filePath)
		formatted = fmt.Sprintf("\033]8;;%s\033\\%s\033]8;;\033\\", link, formatted)
	}

	terminator := "\n"
	if o.null {
		terminator = "\x00"
	}

	o.mu.Lock()
	defer o.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := io.WriteString(o.stdout, formatted+terminator); err != nil {
		return &outputWriteError{err}
	}
	return nil
}

// Warningf writes a formatted warning message to stderr.
func (o *Output) Warningf(format string, args ...any) {
	o.mu.Lock()
	defer o.mu.Unlock()
	fmt.Fprintf(o.stderr, o.color(ansiYellow, "Warning: ")+format+"\n", args...)
}
