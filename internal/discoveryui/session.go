package discoveryui

import (
	"errors"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
)

// session serializes every queued update and Stop. tview's synchronous update
// queue cannot be called after Run returns, so key and screen failures request
// shutdown through this owner instead of stopping the application themselves.
type session struct {
	wake           chan struct{}
	stop           chan struct{}
	done, pumpDone chan struct{}
	screen         *ownedScreen
	err            error
}

func newSession() *session {
	return &session{wake: make(chan struct{}, 1), stop: make(chan struct{}, 1), done: make(chan struct{}), pumpDone: make(chan struct{})}
}
func (s *session) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *session) requestStop() {
	select {
	case s.stop <- struct{}{}:
	default:
	}
}

func (v *View) Start(screen tcell.Screen) error {
	if screen == nil {
		var err error
		screen, err = tcell.NewScreen()
		if err != nil {
			return err
		}
	}
	s := v.session
	s.screen = &ownedScreen{Screen: screen, failed: func() { v.cancel(); s.requestStop() }, closed: make(chan struct{})}
	if err := s.screen.Init(); err != nil {
		s.screen.Fini()
		return err
	}
	v.app.SetScreen(s.screen)
	v.app.EnableMouse(false).EnableMouse(true)
	go func() { defer close(s.done); s.err = v.app.Run() }()
	<-v.ready
	go v.pump()
	return nil
}
func (v *View) pump() {
	s := v.session
	defer close(s.pumpDone)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	ticks := ticker.C
	if v.snapshot().Completed {
		ticks = nil
	}
	for {
		select {
		case <-s.stop:
			v.app.Stop()
			return
		case <-s.wake:
			v.app.QueueUpdateDraw(v.render)
			if v.snapshot().Completed {
				ticker.Stop()
				ticks = nil
			}
			if v.snapshot().Exit {
				v.app.Stop()
				return
			}
		case <-ticks:
			v.app.QueueUpdateDraw(v.renderStatus)
		}
	}
}
func (v *View) Wait() error {
	s := v.session
	<-s.done
	<-s.pumpDone
	if s.err != nil {
		return s.err
	}
	return s.screen.failure
}
func (v *View) RequestClose() { v.session.requestStop() }
func (v *View) Close()        { v.RequestClose(); _ = v.Wait() }

// ownedScreen converts unexpected terminal loss into an ordered stop request.
// This prevents tview from exiting while a synchronous update is pending.
// All terminal input decoding and restoration remain tcell responsibilities.
type ownedScreen struct {
	tcell.Screen
	initialized sync.Once
	finalized   sync.Once
	initErr     error
	failed      func()
	closed      chan struct{}
	failure     error
}

func (s *ownedScreen) Init() error {
	s.initialized.Do(func() { s.initErr = s.Screen.Init() })
	return s.initErr
}
func (s *ownedScreen) Fini() { s.finalized.Do(func() { close(s.closed); s.Screen.Fini() }) }
func (s *ownedScreen) PollEvent() tcell.Event {
	e := s.Screen.PollEvent()
	_, failed := e.(*tcell.EventError)
	if failed || e == nil {
		select {
		case <-s.closed:
			return nil
		default:
		}
		s.failure = errors.New("discovery terminal unavailable")
		s.failed()
		<-s.closed
		return nil
	}
	return e
}
