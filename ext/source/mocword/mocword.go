// Package mocword is a completion source for the next English word, from
// mocword (https://github.com/high-moctane/mocword), which must be installed
// with its data ($MOCWORD_DATA). It is a port of ddc-source-mocword
// (https://github.com/Shougo/ddc-source-mocword).
//
// The words typed before the cursor are the query: camelCase, snake_case and
// UPPER_CASE words are split, so that the next word fits the identifier.
package mocword

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Shougo/goda-cmp.vim/cmp"
	"github.com/Shougo/goda.vim/sdk"
)

// Params are the parameters of the source.
type Params struct {
	// CommandPath is the mocword command (default "mocword").
	CommandPath string `json:"commandPath"`
}

type source struct {
	p Params
	// The process, started by Init; one query at a time.
	st *state
}

type state struct {
	mu   sync.Mutex
	cmd  *exec.Cmd
	in   io.WriteCloser
	out  chan string   // the answers, a line each
	quit chan struct{} // closed to stop the reader of the answers
	dead chan struct{} // closed when the process ended
	// stale counts the answers still to come for the requests that gave up
	// waiting: they come first.
	stale int
	// started: when it was started last; closed: Close was called.
	started time.Time
	closed  bool
}

// restartInterval is the least time between two starts of mocword.
const restartInterval = time.Second

// New returns the source, named "mocword".
func New(p Params) cmp.Source {
	if p.CommandPath == "" {
		p.CommandPath = "mocword"
	}
	return source{p: p, st: &state{}}
}

func (source) Name() string { return "mocword" }

// WithParams sets the parameters from Vim script (sourceParams); another
// command is another process.
func (s source) WithParams(p cmp.Params) (any, error) {
	np, err := cmp.PatchParams(s.p, p)
	if err != nil {
		return nil, err
	}
	return New(np), nil
}

// Init starts mocword.
func (s source) Init(context.Context, sdk.Host) error {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	return s.start()
}

func (s source) start() error {
	s.st.started = time.Now()
	cmd := exec.Command(s.p.CommandPath, "--limit", "100")
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("cannot start %s (is it installed and in $PATH?): %w", s.p.CommandPath, err)
	}
	out, quit, dead := make(chan string), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(dead)
		defer func() { _ = cmd.Wait() }()
		for r := bufio.NewReader(stdout); ; {
			l, err := r.ReadString('\n')
			if err != nil {
				return
			}
			select {
			case out <- l:
			case <-quit:
				return
			}
		}
	}()
	s.st.cmd, s.st.in, s.st.out, s.st.quit, s.st.dead, s.st.stale = cmd, in, out, quit, dead, 0
	return nil
}

// stop stops the process.
func (s source) stop() {
	if s.st.cmd == nil {
		return
	}
	s.st.in.Close()
	_ = s.st.cmd.Process.Kill()
	close(s.st.quit)
	<-s.st.dead
	s.st.cmd = nil
}

// Close stops mocword.
func (s source) Close(context.Context) error {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	s.st.closed = true
	s.stop()
	return nil
}

func (s source) Gather(ctx context.Context, _ sdk.Host, c *cmp.Context) (cmp.Gathered, error) {
	start := c.KeywordStart()
	complete := c.Input[start:]
	sentence, offset := extractWords(complete)
	query := c.Input
	if offset > 0 {
		query = sentence
	}
	line, err := s.ask(ctx, query)
	if err != nil {
		return cmp.Gathered{}, err
	}
	preceding := complete[:offset]
	var items []cmp.Item
	for w := range strings.FieldsSeq(line) {
		items = append(items, cmp.Item{Word: preceding + w})
	}
	return cmp.Gathered{Start: start, Items: items}, nil
}

// ask sends a query and reads the answer, one line of words. mocword is
// started again when it ended.
func (s source) ask(ctx context.Context, query string) (string, error) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	if s.st.cmd == nil {
		if s.st.closed || time.Since(s.st.started) < restartInterval {
			return "", errors.New("mocword is not running")
		}
		if err := s.start(); err != nil {
			return "", err
		}
	}
	// The answers of the requests that gave up come first.
	for s.st.stale > 0 {
		if _, err := s.answer(ctx); err != nil {
			return "", err
		}
		s.st.stale--
	}
	if _, err := io.WriteString(s.st.in, strings.ReplaceAll(query, "\n", " ")+"\n"); err != nil {
		s.stop()
		return "", err
	}
	line, err := s.answer(ctx)
	if err != nil {
		s.st.stale++
	}
	return line, err
}

// answer is the next line of mocword.
func (s source) answer(ctx context.Context) (string, error) {
	select {
	case l := <-s.st.out:
		return l, nil
	case <-s.st.dead:
		s.stop()
		return "", errors.New("mocword ended")
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

var (
	upperCase = regexp.MustCompile(`[A-Z][A-Z]+`)
	camelCase = regexp.MustCompile(`([A-Z]?[a-z]+|[A-Z][a-z]*)`)
	snakeCase = regexp.MustCompile(`[a-z][a-z]*`)
	nonAlpha  = regexp.MustCompile(`[^a-zA-Z]+$`)
)

// extractWords splits an identifier into words, and returns them as a
// sentence and where the last, unfinished word starts.
func extractWords(s string) (string, int) {
	m := upperCase.FindAllString(s, -1)
	if m == nil {
		m = camelCase.FindAllString(s, -1)
	}
	if m == nil {
		m = snakeCase.FindAllString(s, -1)
	}
	if m == nil {
		return s, 0
	}
	sentence := strings.Join(m, " ")
	if nonAlpha.MatchString(s) {
		return sentence + " ", len(s)
	}
	return sentence, strings.LastIndex(s, m[len(m)-1])
}

var (
	_ cmp.Initializer = source{}
	_ cmp.Closer      = source{}
)
