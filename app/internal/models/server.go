package models

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tomoru/internal/resource"
)

type Server struct {
	bin         string
	projectorOf func(model string) string
	warm        func(ctx context.Context, url string, picture bool) error

	mu      sync.Mutex
	cur     *process
	exiting <-chan struct{}
	logs    io.Writer
	// noVision holds models whose projector made the server exit while
	// starting for a text-only request: the text retry runs without it,
	// and a later picture request fails instead of restarting the server
	// (and killing the text requests it is serving) to try again.
	noVision map[string]bool
}

type process struct {
	cmd    *exec.Cmd
	model  string
	vision string
	// warmPicture says the request that started this process reads
	// pictures, so warming sends one; a text-only start warms with text
	// even though the projector is loaded for later picture requests.
	warmPicture bool
	port        int
	url         string
	done        chan struct{}
	killed      atomic.Bool

	warming sync.Once
	warmed  chan struct{}
}

type ServerOption func(*Server)

func WithProjectors(of func(model string) string) ServerOption {
	return func(s *Server) { s.projectorOf = of }
}

func WithWarm(warm func(ctx context.Context, url string) error) ServerOption {
	return func(s *Server) {
		s.warm = func(ctx context.Context, url string, _ bool) error { return warm(ctx, url) }
	}
}

func NewServer(bin string, logs io.Writer, opts ...ServerOption) *Server {
	s := &Server{bin: bin, logs: logs, warm: warmChat}
	for _, o := range opts {
		o(s)
	}
	return s
}

func (s *Server) Ensure(ctx context.Context, path string) (string, error) {
	return s.ensure(ctx, path, false)
}

func (s *Server) EnsureProjector(ctx context.Context, path string) (string, error) {
	return s.ensure(ctx, path, true)
}

var errNoVision = errors.New("models: the vision projector could not be loaded")

func (s *Server) ensure(ctx context.Context, path string, sees bool) (string, error) {
	return s.ensureVision(ctx, path, sees, true)
}

// ensureVision serves path, loading its vision projector whenever it has
// one, even for a text-only request: subtitles, email and pictures then
// share the one running model, instead of a picture request restarting
// the server (killing the text requests in flight) to add the projector.
// withVision is false only for the text retry after the projector made
// the server exit while starting, so text keeps working without it.
func (s *Server) ensureVision(ctx context.Context, path string, sees, withVision bool) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var vision string
	if withVision && s.projectorOf != nil {
		vision = s.projectorOf(path)
	}
	port := 0
	s.mu.Lock()
	var p *process
	for {
		if err := ctx.Err(); err != nil {
			s.mu.Unlock()
			return "", err
		}
		if sees && vision != "" && s.noVision[path] {
			s.mu.Unlock()
			return "", errNoVision
		}
		p = s.cur
		same := p != nil && p.model == path && !p.exited()
		if same && (vision == "" || p.vision == vision) {
			break
		}
		if same {
			port = p.port
		}
		s.killLocked()
		if done := s.exiting; done != nil {
			// Wait for the released server outside the mutex, so a
			// Release on the UI thread never blocks behind this start.
			s.mu.Unlock()
			if err := waitExit(ctx, done); err != nil {
				return "", err
			}
			s.mu.Lock()
			if s.exiting == done {
				s.exiting = nil
			}
			continue
		}
		var err error
		if p, err = s.start(path, vision, sees, port); err != nil {
			s.mu.Unlock()
			return "", err
		}
		s.cur = p
		break
	}
	s.mu.Unlock()
	if err := p.wait(ctx); err != nil {
		if ctx.Err() == nil && (port != 0 || !sees && vision != "" && p.exited()) {
			// A reused port another server answers on, or the projector
			// took the server down while starting for a text request:
			// start over, the second time without the projector.
			retryVision := withVision && (sees || vision == "" || !p.exited())
			s.mu.Lock()
			if !retryVision {
				if s.noVision == nil {
					s.noVision = map[string]bool{}
				}
				s.noVision[path] = true
			}
			if s.cur == p {
				s.killLocked()
			}
			s.mu.Unlock()
			return s.ensureVision(ctx, path, sees, retryVision)
		}
		return "", err
	}
	p.warming.Do(func() {
		go func() {
			if err := p.warm(s.warm); err != nil && s.logs != nil {
				fmt.Fprintln(s.logs, "models: warming:", err)
			}
			close(p.warmed)
		}()
	})
	select {
	case <-p.warmed:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	return p.url, nil
}

// Release kills the server without waiting for it to exit, so pausing on
// the UI thread does not freeze; the next start waits for the exit.
func (s *Server) Release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.killLocked()
}

// Stop kills the server and waits for it to exit: moving or deleting
// models and quitting need the files and the process gone.
func (s *Server) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopLocked()
}

func (s *Server) stopLocked() {
	s.killLocked()
	if s.exiting != nil {
		waitAtMost(s.exiting, shutdownWait)
		s.exiting = nil
	}
}

func waitExit(ctx context.Context, done <-chan struct{}) error {
	timer := time.NewTimer(shutdownWait)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

func (s *Server) killLocked() {
	if p := s.cur; p != nil {
		s.cur = nil
		p.killed.Store(true)
		_ = p.cmd.Process.Kill()
		s.exiting = p.done
	}
}

func (s *Server) start(path, vision string, warmPicture bool, port int) (*process, error) {
	if port == 0 {
		var err error
		if port, err = freePort(); err != nil {
			return nil, err
		}
	}
	args := []string{"-m", path, "--host", "127.0.0.1", "--port", strconv.Itoa(port),
		"-c", "4096", "-ngl", "99", "--cache-ram", "0", "-ctxcp", "1"}
	if vision != "" {
		args = append(args, "--mmproj", vision)
	}
	cmd := exec.Command(s.bin, args...)
	resource.Hide(cmd)
	resource.DisableVulkanLayers(cmd)
	cmd.Stdout, cmd.Stderr = s.logs, s.logs
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &process{cmd: cmd, model: path, vision: vision, warmPicture: warmPicture && vision != "", port: port, url: fmt.Sprintf("http://127.0.0.1:%d", port),
		done: make(chan struct{}), warmed: make(chan struct{})}
	go p.reap(s.logs)
	return p, nil
}

func (p *process) reap(logs io.Writer) {
	_ = p.cmd.Wait()
	if st := p.cmd.ProcessState; st != nil && !p.killed.Load() && logs != nil {
		fmt.Fprintln(logs, "models: llama-server exited:", st)
	}
	close(p.done)
}

func (p *process) exited() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (p *process) wait(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	go func() {
		select {
		case <-p.done:
			cancel()
		case <-ctx.Done():
		}
	}()
	client := &http.Client{Timeout: 2 * time.Second}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-p.done:
			return errors.New("models: llama-server exited")
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
		r, err := serverRequest(ctx, client, p.url+"/health")
		if err != nil {
			continue
		}
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			continue
		}
		r, err = serverRequest(ctx, client, p.url+"/v1/models")
		if err != nil {
			return err
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		r.Body.Close()
		if err != nil {
			return err
		}
		if r.StatusCode != http.StatusOK {
			return fmt.Errorf("models: model identity request: HTTP %d", r.StatusCode)
		}
		if !strings.Contains(string(b), filepath.Base(p.model)) {
			return errors.New("models: another server answers on llama-server's port")
		}
		return nil
	}
}

func (p *process) warm(warm func(ctx context.Context, url string, picture bool) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	go func() {
		select {
		case <-p.done:
			cancel()
		case <-ctx.Done():
		}
	}()
	return warm(ctx, p.url, p.warmPicture)
}

func warmChat(ctx context.Context, url string, picture bool) error {
	content := any(warmText)
	if picture {
		content = []map[string]any{
			{"type": "image_url", "image_url": map[string]string{"url": "data:image/png;base64," + warmPicture()}},
			{"type": "text", "text": warmText},
		}
	}
	body, err := json.Marshal(map[string]any{
		"messages":   []map[string]any{{"role": "user", "content": content}},
		"max_tokens": 8, "temperature": 0, "cache_prompt": false,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	io.Copy(io.Discard, io.LimitReader(r.Body, 1<<20))
	if r.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", r.StatusCode)
	}
	return nil
}

const warmText = "把下面的文本翻译成中文，只输出译文，不要解释。\n\nI never thought I would see you again, not after everything that happened at the harbor that night."

var warmPicture = sync.OnceValue(func() string {
	const w, h = 768, 384
	im := image.NewGray(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(24)
			if y%64 > 24 && y%64 < 48 && x%14 < 8 && x > 32 && x < w-32 {
				v = 230
			}
			im.Pix[y*im.Stride+x] = v
		}
	}
	var b bytes.Buffer
	png.Encode(&b, im)
	return base64.StdEncoding.EncodeToString(b.Bytes())
})

func serverRequest(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return client.Do(req)
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
