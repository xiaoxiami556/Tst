package models

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestServerWaitCancelsRequests(t *testing.T) {
	for _, stage := range []string{"/health", "/v1/models"} {
		t.Run(stage, func(t *testing.T) {
			started := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != stage {
					w.WriteHeader(http.StatusOK)
					return
				}
				close(started)
				if stage == "/v1/models" {
					w.WriteHeader(http.StatusOK)
					w.(http.Flusher).Flush()
				}
				<-r.Context().Done()
			}))
			defer srv.Close()
			p := &process{url: srv.URL, model: "test.gguf", done: make(chan struct{})}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- p.wait(ctx) }()
			select {
			case <-started:
			case <-time.After(3 * time.Second):
				t.Fatal("request never started")
			}
			cancel()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("cancelled request: %v", err)
				}
			case <-time.After(time.Second):
				t.Fatal("cancellation did not interrupt the request")
			}
		})
	}
}

func TestServerExitInterruptsHealth(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()
	exited := make(chan struct{})
	p := &process{url: srv.URL, done: exited}
	done := make(chan error, 1)
	go func() { done <- p.wait(context.Background()) }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("request never started")
	}
	close(exited)
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("exited process reported ready")
		}
	case <-time.After(time.Second):
		t.Fatal("process exit did not interrupt the request")
	}
}

func TestServerRequestTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer srv.Close()
	_, err := serverRequest(context.Background(), &http.Client{Timeout: 25 * time.Millisecond}, srv.URL)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unresponsive health request: %v", err)
	}
}

func TestSleeper(t *testing.T) {
	if os.Getenv("TOMORU_SLEEPER") == "" {
		t.Skip("the child of TestServerStopReapsChild")
	}
	time.Sleep(time.Minute)
}

func TestServerStopReapsChild(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestSleeper$")
	cmd.Env = append(os.Environ(), "TOMORU_SLEEPER=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	s := &Server{cur: &process{cmd: cmd, done: done}}
	t.Cleanup(s.Stop)
	s.Stop()
	if s.cur != nil {
		t.Fatal("stopped server remains current")
	}
	select {
	case <-done:
	default:
		t.Fatal("Stop returned before reaping the child")
	}
	s.Stop()
}

func TestServerReleaseLeavesTheExitToStop(t *testing.T) {
	s, exited := releasedSleeper(t)
	stopped := make(chan struct{})
	go func() { s.Stop(); close(stopped) }()
	select {
	case <-stopped:
		t.Fatal("Stop returned before the released child exited")
	case <-time.After(50 * time.Millisecond):
	}
	close(exited)
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("Stop kept waiting after the child exited")
	}
}

func TestEnsureStartsAfterTheReleasedChildExits(t *testing.T) {
	s, exited := releasedSleeper(t)
	s.bin = "does-not-exist"
	done := make(chan error, 1)
	go func() { _, err := s.Ensure(context.Background(), "model"); done <- err }()
	select {
	case <-done:
		t.Fatal("Ensure started before the released child exited")
	case <-time.After(50 * time.Millisecond):
	}
	close(exited)
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("started a missing binary")
		}
	case <-time.After(time.Second):
		t.Fatal("Ensure kept waiting after the child exited")
	}
}

func TestReleaseDoesNotWaitForAnEnsureWaitingOnTheOldChild(t *testing.T) {
	s, _ := releasedSleeper(t)
	s.bin = "does-not-exist"
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := s.Ensure(ctx, "model"); done <- err }()
	time.Sleep(20 * time.Millisecond)
	released := make(chan struct{})
	go func() { s.Release(); close(released) }()
	select {
	case <-released:
	case <-time.After(time.Second):
		t.Fatal("Release waited behind an Ensure waiting for the old child")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled Ensure: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelling did not stop Ensure waiting for the old child")
	}
}

func releasedSleeper(t *testing.T) (*Server, chan struct{}) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestSleeper$")
	cmd.Env = append(os.Environ(), "TOMORU_SLEEPER=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	reaped := make(chan struct{})
	go func() { _ = cmd.Wait(); close(reaped) }()
	t.Cleanup(func() { <-reaped })
	exited := make(chan struct{})
	s := &Server{cur: &process{cmd: cmd, done: exited}}
	released := make(chan struct{})
	go func() { s.Release(); close(released) }()
	select {
	case <-released:
	case <-time.After(time.Second):
		t.Fatal("Release waited for the child to exit")
	}
	if s.cur != nil {
		t.Fatal("released server remains current")
	}
	select {
	case <-reaped:
	case <-time.After(10 * time.Second):
		t.Fatal("Release did not kill the child")
	}
	return s, exited
}

func TestCrasher(t *testing.T) {
	if os.Getenv("TOMORU_CRASHER") == "" {
		t.Skip("the child of TestReapLogsCrash")
	}
	os.Exit(3)
}

func TestReapLogsCrash(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestCrasher$")
	cmd.Env = append(os.Environ(), "TOMORU_CRASHER=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	p := &process{cmd: cmd, done: make(chan struct{})}
	go p.reap(&logs)
	select {
	case <-p.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the crashed child was not reaped")
	}
	if got := logs.String(); got != "models: llama-server exited: exit status 3\n" {
		t.Errorf("log %q", got)
	}
}

func TestReapQuietWhenStopped(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestSleeper$")
	cmd.Env = append(os.Environ(), "TOMORU_SLEEPER=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	p := &process{cmd: cmd, done: make(chan struct{})}
	go p.reap(&logs)
	s := &Server{cur: p}
	s.Stop()
	select {
	case <-p.done:
	default:
		t.Fatal("Stop returned before reaping the child")
	}
	if got := logs.String(); got != "" {
		t.Errorf("a stopped server logged %q", got)
	}
}

func TestEnsureCancelledDoesNotStart(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "started")
	script := filepath.Join(t.TempDir(), "server")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch "+marker+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	s := NewServer(script, nil)
	defer s.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Ensure(ctx, "model"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("cancelled request started a process")
	}
}

func TestEnsureCancelledWhileWaitingForLock(t *testing.T) {
	s := NewServer("does-not-exist", nil)
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &checkedContext{Context: parent, checked: make(chan struct{})}
	s.mu.Lock()
	done := make(chan error, 1)
	go func() { _, err := s.Ensure(ctx, "model"); done <- err }()
	<-ctx.checked
	cancel()
	s.mu.Unlock()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled Ensure attempted to start: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled Ensure stayed blocked")
	}
}

type checkedContext struct {
	context.Context
	checked chan struct{}
	once    sync.Once
}

func (c *checkedContext) Err() error {
	err := c.Context.Err()
	c.once.Do(func() { close(c.checked) })
	return err
}

func TestWarm(t *testing.T) {
	for _, vision := range []string{"", "mmproj.gguf"} {
		var got map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
				t.Errorf("%s %s", r.Method, r.URL.Path)
			}
			json.NewDecoder(r.Body).Decode(&got)
			w.Write([]byte(`{"choices":[]}`))
		}))
		p := &process{url: srv.URL, vision: vision, warmPicture: vision != "", done: make(chan struct{})}
		if err := p.warm(warmChat); err != nil {
			t.Fatal(err)
		}
		srv.Close()
		content := got["messages"].([]any)[0].(map[string]any)["content"]
		parts, picture := content.([]any)
		if picture != (vision != "") {
			t.Errorf("vision %q: content %v", vision, content)
		}
		if picture && !strings.HasPrefix(parts[0].(map[string]any)["image_url"].(map[string]any)["url"].(string), "data:image/png;base64,") {
			t.Errorf("picture %v", parts[0])
		}
	}
}

func TestWarmExit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	defer srv.Close()
	exited := make(chan struct{})
	p := &process{url: srv.URL, done: exited}
	done := make(chan error, 1)
	go func() { done <- p.warm(warmChat) }()
	time.Sleep(50 * time.Millisecond)
	close(exited)
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("exited server warmed")
		}
	case <-time.After(time.Second):
		t.Fatal("exit did not stop warming")
	}
}

// fakeLlama is a stand-in llama-server: it logs each start's arguments,
// serves health, identity and chat, and exits at once when asked to load
// a projector while FAKE_LLAMA_FAIL_VISION is set.
func fakeLlama(t *testing.T) (bin, log string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake server is a python script")
	}
	log = filepath.Join(t.TempDir(), "starts")
	t.Setenv("FAKE_LLAMA_LOG", log)
	bin = filepath.Join(t.TempDir(), "llama-server")
	script := `#!/usr/bin/env python3
import json, os, sys
from http.server import BaseHTTPRequestHandler, HTTPServer
args = sys.argv[1:]
with open(os.environ["FAKE_LLAMA_LOG"], "a") as f:
    f.write(" ".join(args) + "\n")
if "--mmproj" in args and os.environ.get("FAKE_LLAMA_FAIL_VISION"):
    sys.exit(3)
model = os.path.basename(args[args.index("-m") + 1])
port = int(args[args.index("--port") + 1])
class H(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass
    def reply(self, body):
        b = body.encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)
    def do_GET(self):
        if self.path == "/v1/models":
            self.reply(json.dumps({"data": [{"id": model}]}))
        else:
            self.reply("{}")
    def do_POST(self):
        self.rfile.read(int(self.headers.get("Content-Length", 0)))
        self.reply(json.dumps({"choices": [{"message": {"content": "ok"}}]}))
HTTPServer(("127.0.0.1", port), H).serve_forever()
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	return bin, log
}

func starts(t *testing.T, log string) []string {
	t.Helper()
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// A vision-capable model starts with its projector even for text, so a
// later picture request shares the running server instead of restarting
// it and killing the text requests in flight.
func TestEnsureSharesProjector(t *testing.T) {
	bin, log := fakeLlama(t)
	s := NewServer(bin, nil, WithProjectors(func(string) string { return "mmproj.gguf" }))
	defer s.Stop()
	url, err := s.Ensure(context.Background(), "model.gguf")
	if err != nil {
		t.Fatal(err)
	}
	p := s.cur
	if p.vision != "mmproj.gguf" || !slices.Contains(p.cmd.Args, "--mmproj") {
		t.Errorf("text start without the projector: args %q", p.cmd.Args)
	}
	if p.warmPicture {
		t.Error("a text start warmed with a picture")
	}
	again, err := s.EnsureProjector(context.Background(), "model.gguf")
	if err != nil || again != url || s.cur != p {
		t.Errorf("picture request restarted the server: %s, %v, restarted %v", again, err, s.cur != p)
	}
	if got := starts(t, log); len(got) != 1 {
		t.Errorf("%d starts, want one shared server: %q", len(got), got)
	}
	s.Stop()
	if _, err := s.EnsureProjector(context.Background(), "model.gguf"); err != nil {
		t.Fatal(err)
	}
	if !s.cur.warmPicture {
		t.Error("a picture start did not warm with a picture")
	}
}

// If the projector takes the server down while starting for text, text
// retries without it, and a later picture request fails instead of
// restarting the server under the text requests it is serving.
func TestProjectorFailureFallsBackToText(t *testing.T) {
	bin, log := fakeLlama(t)
	t.Setenv("FAKE_LLAMA_FAIL_VISION", "1")
	s := NewServer(bin, nil, WithProjectors(func(string) string { return "mmproj.gguf" }))
	defer s.Stop()
	if _, err := s.Ensure(context.Background(), "model.gguf"); err != nil {
		t.Fatalf("text with a broken projector: %v", err)
	}
	p := s.cur
	if p.vision != "" {
		t.Errorf("fallback still claims vision %q", p.vision)
	}
	if _, err := s.EnsureProjector(context.Background(), "model.gguf"); !errors.Is(err, errNoVision) {
		t.Errorf("picture after the projector failed: %v", err)
	}
	if s.cur != p {
		t.Error("the picture request restarted the text server")
	}
	if got := starts(t, log); len(got) != 2 {
		t.Errorf("%d starts, want the failed vision start and the text retry: %q", len(got), got)
	}
}
