package core

import (
	"cmp"
	"context"
	"errors"
	"image"
	"log"
	"time"

	"tomoru/internal/engine"
	"tomoru/internal/models"
	"tomoru/internal/prefs"
	"tomoru/internal/translate"
)

func readsPictures(id string, endpoints []prefs.Endpoint) bool {
	if m, ok := models.ByID(id); ok {
		return !m.ASR && m.Projector != ""
	}
	if eid, ok := prefs.EndpointOf(id); ok {
		for _, e := range endpoints {
			if e.ID == eid {
				return e.Vision != prefs.VisionNo && formatOf(e).ReadsPictures()
			}
		}
		return false
	}
	_, cloud := CloudSizeByID(id)
	return cloud
}

func imageEngineFrom(id string, endpoints []prefs.Endpoint) string {
	if readsPictures(id, endpoints) {
		return id
	}
	return "cloud"
}

func (c *Core) ImageEngines() []Engine {
	var es []Engine
	for _, e := range c.Engines(MT) {
		if readsPictures(e.ID, c.Prefs.Endpoints) && (e.Model == nil || c.ModelStatus(e.ID).State == models.Ready) {
			es = append(es, e)
		}
	}
	return es
}

var ErrNoLocalVision = errors.New("no local vision model is downloaded")

func (c *Core) SetImageEngine(id string) {
	if id == c.Prefs.ImageMT && c.Prefs.ImageMTChosen {
		return
	}
	c.Prefs.ImageMT, c.Prefs.ImageMTChosen = id, true
	c.settingsChanged()
}

// readyLocalVision is the downloaded on-device model pictures should use.
// The subtitles' own model comes first when it reads pictures, so the two
// share one running model instead of conflicting; then the default picture
// model, then the best ready one.
func (c *Core) readyLocalVision() (string, bool) {
	ready := func(id string) bool {
		m, ok := models.ByID(id)
		return ok && !m.ASR && m.Projector != "" && c.ModelStatus(id).State == models.Ready
	}
	for _, id := range []string{c.serving(), c.Active(MT), c.Prefs.MT, c.Prefs.ImageMT} {
		if ready(id) {
			return id, true
		}
	}
	best, score := "", -1
	for _, m := range models.All {
		if m.ASR || m.Projector == "" || c.ModelStatus(m.ID).State != models.Ready {
			continue
		}
		if mtQuality[m.ID] > score {
			best, score = m.ID, mtQuality[m.ID]
		}
	}
	return best, best != ""
}

// RecommendedVision is the local vision model to offer for download.
func (c *Core) RecommendedVision() Engine {
	if mt := c.RecommendedBundle().MT; mt.Model != nil && mt.Model.Projector != "" {
		return mt
	}
	e, _ := c.Engine(MT, "local-2b")
	return e
}

// ImageEngineID resolves which engine pictures use. A downloaded local
// vision model wins over the cloud unless the user explicitly picked
// another picture engine; with none downloaded it reports
// ErrNoLocalVision instead of quietly sending the picture to the cloud.
func (c *Core) ImageEngineID() (string, error) {
	if c.Prefs.ImageMTChosen && c.Prefs.ImageMT != "" {
		return c.Prefs.ImageMT, nil
	}
	if id, ok := c.readyLocalVision(); ok {
		return id, nil
	}
	if m, ok := models.ByID(c.Prefs.ImageMT); ok && !m.ASR && m.Projector != "" {
		return c.Prefs.ImageMT, nil // chosen in the guide; ErrModelMissing prompts the download
	}
	return c.RecommendedVision().ID, ErrNoLocalVision
}

func (c *Core) serving() string {
	mt := c.heldEngines()[1]
	if _, local := models.ByID(mt); local {
		return mt
	}
	return ""
}

type ImageView struct {
	PNG     []byte
	Area    image.Rectangle
	Text    string
	Running bool
	Err     error
	Via     string
	// Switched says the subtitles were paused so this picture could use a
	// different on-device model; they resume when it finishes.
	Switched bool
	run      int
}

func (v ImageView) ID() int { return v.run }

type ImageService struct {
	Image         ImageView
	imageCancel   context.CancelFunc
	selectCancel  context.CancelFunc
	selectNext    func([]byte, image.Rectangle, error)
	work          *tasks
	endpoint      *translate.Endpoint
	selectPicture func(context.Context) ([]byte, image.Rectangle, error)
	changed       func()
	translated    func(via string, used translate.Usage, took time.Duration)
	release       func()
}

type imageRoute struct {
	via      string
	open     func(context.Context) (*translate.Endpoint, error)
	done     func()
	switched bool
}

// imageSwitch tracks subtitles paused for a picture translation, so they
// can resume afterwards whatever the outcome.
type imageSwitch struct{ restore bool }

func (c *Core) TranslateImage(pic []byte) { c.translateImage(pic, false) }

// RetryImageSwitchingSubtitles retries the current picture, pausing the
// subtitles for this once even when automatic switching is off.
func (c *Core) RetryImageSwitchingSubtitles() {
	if pic := c.Image.PNG; pic != nil {
		at := c.Image.Area
		c.translateImage(pic, true)
		c.Image.Area = at
	}
}

// ImageSwitchAvailable reports whether pausing the subtitles would let the
// current picture use its on-device model.
func (c *Core) ImageSwitchAvailable() bool {
	serving := c.serving()
	return serving != "" && serving != c.Image.Via
}

func (c *Core) emailModelBusy(id string) bool {
	c.emailMu.Lock()
	defer c.emailMu.Unlock()
	return c.emailModel != "" && c.emailModel != id
}

func (c *Core) translateImage(pic []byte, forceSwitch bool) {
	tgt := c.ImageTgt()
	var terms []translate.Term
	if tgt == c.Prefs.Tgt {
		for _, t := range c.Scene().Terms {
			terms = append(terms, translate.Term{Src: t.Src, Tgt: t.Tgt})
		}
	}
	restore := c.imageSwitch != nil && c.imageSwitch.restore
	var r imageRoute
	if e := c.ImageService.endpoint; e != nil {
		r.via, r.open = c.Prefs.ImageMT, func(context.Context) (*translate.Endpoint, error) { return e, nil }
	} else if id, err := c.ImageEngineID(); err != nil {
		r.via, r.open = id, func(context.Context) (*translate.Endpoint, error) { return nil, err }
	} else if _, local := models.ByID(id); local && c.emailModelBusy(id) {
		// An email is being written with another on-device model; switching
		// the server would break it, and the picture must not go to the cloud.
		r.via, r.open = id, func(context.Context) (*translate.Endpoint, error) { return nil, ErrModelBusy }
	} else {
		serving, lookup := c.serving(), c.lookupTranslating()
		conflict := local && (serving != "" && serving != id || lookup != "" && lookup != id)
		switch {
		case conflict && (forceSwitch || c.Prefs.ImageSwitchesModel()):
			// Pause the subtitles (letting the last sentence finish), close a
			// lookup using the other model, and resume afterwards.
			if lookup != "" && lookup != id {
				c.CloseLookup()
			}
			c.yieldServer(id)
			restore = restore || c.Running
			c.Stop()
			ended := c.SessionController.waitEnded()
			r.open, r.via = c.EngineService.imageEndpoint(id, "", c.Prefs.Endpoints)
			open := r.open
			r.open = func(ctx context.Context) (*translate.Endpoint, error) {
				select {
				case <-ended:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				return open(ctx)
			}
			r.switched = true
		case conflict:
			r.open, r.via = c.EngineService.imageEndpoint(id, cmp.Or(serving, lookup), c.Prefs.Endpoints)
		default:
			r.open, r.via = c.EngineService.imageEndpoint(id, cmp.Or(serving, lookup), c.Prefs.Endpoints)
			if local {
				c.yieldServer(id)
			}
		}
	}
	if restore || r.switched {
		state := &imageSwitch{restore: restore}
		c.imageSwitch = state
		r.done = func() { c.finishImageSwitch(state) }
	} else {
		c.imageSwitch = nil
	}
	c.ImageService.translate(pic, tgt, terms, r)
}

func (c *Core) finishImageSwitch(state *imageSwitch) {
	if c.imageSwitch != state {
		return // a newer picture took over the pause
	}
	c.imageSwitch = nil
	if state.restore && !c.Running && !c.closed {
		c.Start()
	}
}

func (c *Core) releaseServer() {
	if c.serving() == "" && !c.onDemandServer() && c.deps.Server != nil {
		c.deps.Server.Stop()
	}
}

func (c *Core) ImageTgt() string {
	if c.Prefs.ImageTgt != "" {
		return c.Prefs.ImageTgt
	}
	return c.Prefs.Tgt
}

func (c *Core) SetImageSize(w, h int) {
	if w == c.Prefs.ImageW && h == c.Prefs.ImageH {
		return
	}
	c.Prefs.ImageW, c.Prefs.ImageH = w, h
	c.SavePrefs()
}

func (c *Core) SetImageTgt(l string) {
	if l == c.ImageTgt() {
		return
	}
	c.Prefs.ImageTgt = l
	if l == c.Prefs.Tgt {
		c.Prefs.ImageTgt = ""
	}
	c.settingsChanged()
	if pic := c.Image.PNG; pic != nil {
		at := c.Image.Area
		c.TranslateImage(pic)
		c.Image.Area = at
	}
	c.RetryLookup()
}

func (s *ImageService) translate(pic []byte, tgt string, terms []translate.Term, r imageRoute) {
	if s.work.ctx.Err() != nil {
		return
	}
	s.stopImage()
	run := s.Image.run + 1
	pic = append([]byte(nil), pic...)
	s.Image = ImageView{PNG: pic, Running: pic != nil, Via: r.via, Switched: r.switched, run: run}
	defer s.changed()
	if pic == nil {
		return
	}
	ctx, cancel := context.WithCancel(s.work.ctx)
	s.imageCancel = cancel
	s.work.Go(func() {
		defer cancel()
		if r.done != nil {
			defer s.work.Post(r.done)
		}
		stream := func(text string) {
			s.work.Post(func() {
				if s.Image.run == run && s.Image.Running && ctx.Err() == nil {
					s.Image.Text = text
					s.changed()
				}
			})
		}
		via, start := r.via, time.Now()
		var spent tokens
		ctx := spent.count(ctx)
		e, err := r.open(ctx)
		var text string
		if err == nil {
			text, err = e.TranslateImage(ctx, pic, tgt, terms, stream)
		}
		cancelled := ctx.Err() != nil
		s.work.Post(func() {
			if s.Image.run != run || cancelled {
				return
			}
			s.Image.Text, s.Image.Err, s.Image.Running, s.Image.Via = text, err, false, via
			s.imageCancel = nil
			if err != nil {
				log.Println("image:", via, err)
			}
			if err == nil && s.translated != nil {
				s.translated(via, spent.used(), time.Since(start))
			}
			s.changed()
		})
	})
}

func (s *ImageService) CloseImage() {
	s.stopImage()
	via := s.Image.Via
	s.Image = ImageView{run: s.Image.run + 1}
	if _, local := models.ByID(via); local && s.release != nil {
		s.release()
	}
	s.changed()
}

func (s *ImageService) usesServer() bool {
	_, local := models.ByID(s.Image.Via)
	return local && s.Image.PNG != nil
}

func (s *ImageService) stopImage() {
	if s.imageCancel != nil {
		s.imageCancel()
		s.imageCancel = nil
	}
}

func (s *ImageService) selectImage(done func([]byte, image.Rectangle, error)) {
	if s.selectPicture == nil || s.work.ctx.Err() != nil {
		return
	}
	if s.selectCancel != nil {
		s.selectNext = done
		s.selectCancel()
		return
	}
	ctx, cancel := context.WithCancel(s.work.ctx)
	s.selectCancel = cancel
	s.work.Go(func() {
		pic, at, err := s.selectPicture(ctx)
		s.work.Post(func() {
			cancel()
			s.selectCancel = nil
			if next := s.selectNext; next != nil {
				s.selectNext = nil
				s.selectImage(next)
				return
			}
			done(pic, at, err)
		})
	})
}

func (c *Core) CanSelect() bool {
	return c.Screen == PermissionGranted && c.ImageService.selectPicture != nil
}

func (c *Core) chooseImageEngineOnce() {
	if c.Prefs.ImageMT == "" {
		c.Prefs.ImageMT = imageEngineFrom(c.Prefs.MT, c.Prefs.Endpoints)
	}
}

const (
	screenDialogWait = time.Hour
	accessDialogWait = 2 * time.Minute
	prepareWait      = 2 * time.Minute
)

func (c *Core) SelectImage(shown func()) {
	c.ImageService.selectImage(func(pic []byte, at image.Rectangle, err error) {
		switch {
		case errors.Is(err, context.Canceled):
		case err != nil:
			log.Println(err)
			c.screenCheckedAt = time.Time{}
			c.CheckScreen()
		default:
			c.TranslateImage(pic)
			c.Image.Area = at
			shown()
		}
	})
}

func (c *Core) CheckScreen() {
	if c.ScreenAsking || time.Since(c.screenCheckedAt) < RefreshEvery {
		return
	}
	c.screenCheckedAt = time.Now()
	c.ask(10*time.Second, c.setScreen, "screen-access")
}

func (c *Core) RequestScreen() {
	if c.ScreenAsking {
		return
	}
	c.ScreenAsking = true
	c.changed()
	c.ask(screenDialogWait, func(evs []engine.Event) { c.ScreenAsking = false; c.setScreen(evs) }, "request-screen-access")
}

func (c *Core) setScreen(evs []engine.Event) {
	c.screenCheckedAt = time.Now()
	if len(evs) > 0 {
		c.Screen = Permission(evs[len(evs)-1].State)
	}
}
