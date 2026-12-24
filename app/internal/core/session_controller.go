package core

import (
	"context"
	"errors"
	"log"
	"os/exec"
	"slices"
	"time"

	"tomoru/internal/live"
	"tomoru/internal/translate"
)

type SessionController struct {
	Running  bool
	Err      error
	State    live.State
	NoteAt   time.Time
	Since    int
	Updated  time.Time
	Started  bool
	QuietFor time.Duration

	work         *tasks
	startSession func(live.Config, func(live.State)) (Session, error)
	changed      func()
	now          func() time.Time
	hideAfter    func() time.Duration
	onState      func(live.State)
	onStarted    func()
	onStopped    func()
	onEnded      func()
	onIdle       func()
	pauseAfter   func() time.Duration
	heard        time.Time
	idle         *time.Timer
	session      Session
	ending       *ending
	endedWaiters []chan struct{}
	prepare      context.CancelFunc
	reports      *sessionReports
	run          int
}

type ending struct {
	session Session
	prepare context.CancelFunc
	reports *sessionReports
}

type sessionRequest struct {
	Config  live.Config
	Prepare func(context.Context, *live.Config) error
	Ready   func(context.Context) (translate.Translator, error)
	Local   bool
	Err     error
}

func (s *SessionController) start(r sessionRequest) {
	if s.work.ctx.Err() != nil {
		return
	}
	s.stop()
	s.run++
	run := s.run
	s.Err, s.Started, s.QuietFor = r.Err, true, 0
	s.State, s.Since = live.State{Phase: live.PhaseStarting}, 0
	defer s.changed()
	if r.Err != nil {
		log.Println("session:", r.Err)
		return
	}
	if r.Local {
		s.State.Phase = live.PhaseLoading
	}
	ctx, cancel := context.WithCancel(s.work.ctx)
	s.prepare, s.Running = cancel, true
	s.onStarted()
	reports := &sessionReports{}
	s.reports = reports
	r.Config.Context = ctx
	s.work.Go(func() {
		var tr translate.Translator
		err := ctx.Err()
		if err == nil && r.Prepare != nil {
			err = r.Prepare(ctx, &r.Config)
		}
		if err == nil {
			err = ctx.Err()
		}
		if err == nil {
			tr, err = r.Ready(ctx)
		}
		s.work.Post(func() {
			if s.run != run || ctx.Err() != nil {
				return
			}
			defer s.changed()
			if err == nil {
				r.Config.Translator = tr
				if ep, ok := tr.(*translate.Endpoint); ok {
					r.Config.Parallel = ep.Parallel
				}
				s.session, err = s.startSession(r.Config, func(st live.State) {
					st = reports.store(st, s.now)
					s.work.Post(func() {
						if s.run == run {
							s.apply(st)
						}
					})
				})
			}
			if err != nil {
				log.Println("session:", err)
				s.retire()
				s.onStopped()
				s.prepare, s.reports, s.Running, s.Err, s.State = nil, nil, false, err, live.State{}
			}
		})
	})
}

func (s *SessionController) retire() {
	s.run++
	s.stopIdle()
	if s.prepare != nil {
		s.prepare()
	}
}

func (s *SessionController) pause() bool {
	if !s.Running {
		return false
	}
	if s.session == nil {
		s.stop()
		s.onEnded()
		return true
	}
	e := &ending{session: s.session, prepare: s.prepare, reports: s.reports}
	s.run++
	s.stopIdle()
	s.ending = e
	s.work.Go(func() {
		e.session.Finish()
		s.work.Post(func() { s.ended(e) })
	})
	s.session, s.prepare, s.reports, s.Running = nil, nil, nil, false
	s.State, s.NoteAt = live.State{}, time.Now()
	return true
}

func (s *SessionController) ended(e *ending) {
	if s.ending != e {
		return
	}
	s.ending = nil
	s.close(e)
	s.notifyEnded()
	s.onEnded()
	s.changed()
}

// waitEnded returns a channel closed once a paused session has finished
// its last sentence and released its model.
func (s *SessionController) waitEnded() <-chan struct{} {
	done := make(chan struct{})
	if s.ending == nil {
		close(done)
		return done
	}
	s.endedWaiters = append(s.endedWaiters, done)
	return done
}

func (s *SessionController) notifyEnded() {
	for _, done := range s.endedWaiters {
		close(done)
	}
	s.endedWaiters = nil
}

func (s *SessionController) close(e *ending) {
	e.prepare()
	s.reports = e.reports
	s.onStopped()
	s.reports = nil
}

func (s *SessionController) endNow() {
	e := s.ending
	if e == nil {
		return
	}
	s.ending = nil
	e.session.Close()
	s.close(e)
	s.notifyEnded()
}

func (s *SessionController) stop() {
	s.endNow()
	if !s.Running {
		return
	}
	s.retire()
	if s.session != nil {
		s.session.Close()
	}
	s.onStopped()
	s.session, s.prepare, s.reports, s.Running = nil, nil, nil, false
	s.State, s.NoteAt = live.State{}, time.Now()
}

func (s *SessionController) apply(st live.State) {
	prev := s.State
	s.State = st
	s.onState(st)
	switch {
	case st.Phase == live.PhaseStopped:
		s.stopIdle()
		if s.session != nil {
			s.session.Close()
		}
		if s.prepare != nil {
			s.prepare()
		}
		s.onStopped()
		s.session, s.prepare, s.reports, s.Running = nil, nil, nil, false
		if st.Err != nil {
			log.Println("session:", st.Err)
		}
		s.Err = st.Err
		if exit := (*exec.ExitError)(nil); s.Err == nil || errors.As(s.Err, &exit) {
			s.Err = errExited
		}
	case st.Phase == live.PhaseListening && prev.Phase != live.PhaseListening:
		s.NoteAt, s.heard = time.Now(), time.Now()
		s.watchIdle()
	case st.Phase == prev.Phase && !sameText(st, prev):
		if after := s.hideAfter(); after > 0 && time.Since(s.Updated) >= after {
			s.Since = lastID(prev.Lines) + 1
		}
		s.Updated, s.heard = time.Now(), time.Now()
	}
	if st.Phase == live.PhaseStopped || !sameShown(st, prev) {
		s.changed()
	}
}

func (s *SessionController) rewatchIdle() {
	if s.Running && s.State.Phase == live.PhaseListening {
		s.watchIdle()
	}
}

func (s *SessionController) watchIdle() {
	s.stopIdle()
	after := s.pauseAfter()
	if after <= 0 {
		return
	}
	var idle *time.Timer
	idle = time.AfterFunc(after-time.Since(s.heard), func() {
		s.work.Post(func() {
			switch {
			case s.idle != idle:
			case time.Since(s.heard) < s.pauseAfter():
				s.watchIdle()
			default:
				s.QuietFor = s.pauseAfter()
				s.onIdle()
			}
		})
	})
	s.idle = idle
}

func (s *SessionController) stopIdle() {
	if s.idle != nil {
		s.idle.Stop()
		s.idle = nil
	}
}

var errExited = exitedError{}

type exitedError struct{}

func (exitedError) Error() string { return "the engine exited" }
func IsExited(err error) bool     { return err == errExited }
func sameText(a, b live.State) bool {
	return a.Pending == b.Pending && a.PendingPreview == b.PendingPreview && a.Draft == b.Draft && slices.Equal(a.Lines, b.Lines)
}

func sameShown(a, b live.State) bool {
	return a.Phase == b.Phase && sameText(a, b) && a.PendingLang == b.PendingLang && a.Voice == b.Voice && a.Slow == b.Slow &&
		a.Err == b.Err && a.Stats.Lines == b.Stats.Lines && a.Stats.SpeechSeconds == b.Stats.SpeechSeconds && a.Stats.Chars == b.Stats.Chars
}

func lastID(lines []live.Line) int {
	if len(lines) == 0 {
		return 0
	}
	return lines[len(lines)-1].ID
}
