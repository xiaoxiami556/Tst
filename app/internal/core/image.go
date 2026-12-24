package core

import (
	"bytes"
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
// A model already serving the subtitles comes first when it reads pictures,
// so the two share one running model instead of conflicting; then the best
// ready one, Qwen3-VL ahead of the dedicated translation models.
func (c *Core) readyLocalVision() (string, bool) {
	ready := func(id string) bool {
		m, ok := models.ByID(id)
		return ok && !m.ASR && m.Projector != "" && c.ModelStatus(id).State == models.Ready
	}
	if id := c.serving(); ready(id) {
		return id, true
	}
	best, score := "", -1
	for _, m := range models.All {
		if m.ASR || m.Projector == "" || c.ModelStatus(m.ID).State != models.Ready {
			continue
		}
		if visionQuality[m.ID] > score {
			best, score = m.ID, visionQuality[m.ID]
		}
	}
	return best, best != ""
}

// RecommendedVision is the local vision model to offer for download.
func (c *Core) RecommendedVision() Engine {
	if mt := c.RecommendedBundle().MT; mt.Model != nil && mt.Model.Projector != "" {
		return mt
	}
	e, _ := c.Engine(MT, "qwen3-vl-4b")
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

// ImageMode is what the picture card is showing: its translation or the
// text recognized in it.
type ImageMode int

const (
	ImageTranslate ImageMode = iota
	ImageOCR
)

type ImageView struct {
	PNG     []byte
	Area    image.Rectangle
	Mode    ImageMode
	Text    string
	OCR     string
	Running bool
	Err     error
	// ErrMode is the mode Err belongs to, so switching the card to the
	// other mode does not show one mode's failure under the other's label.
	ErrMode ImageMode
	Via     string
	// Switched says the subtitles were paused so this picture could use a
	// different on-device model; they resume when it finishes.
	Switched bool
	// CopyOCR asks the card to copy the recognized text once it is
	// ready (the toolbar's copy-OCR action and Alt+Shift+O).
	CopyOCR bool
	run     int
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
	// ended closes once subtitles paused for this picture have finished
	// their last sentence; restoring before then would cut it off.
	ended <-chan struct{}
}

// imageSwitch tracks subtitles paused for a picture translation, so they
// can resume afterwards whatever the outcome.
type imageSwitch struct{ restore bool }

func (c *Core) TranslateImage(pic []byte) { c.runImage(pic, false, ImageTranslate) }

// RecognizeImage reads the text in the picture verbatim, through the same
// engine choice as picture translation: a downloaded local vision model
// first, the cloud only when the user picked it.
func (c *Core) RecognizeImage(pic []byte) { c.runImageJob(pic, false, ImageOCR, "", true) }

// RequestCopyOCR copies the picture's recognized text: at once when it
// is already on the card, otherwise after recognizing it now.
func (c *Core) RequestCopyOCR() {
	if c.Image.PNG == nil {
		return
	}
	if c.Image.OCR != "" && !c.Image.Running || c.Image.Running && c.Image.Mode == ImageOCR {
		c.Image.CopyOCR, c.Image.Mode = true, ImageOCR
		c.changed()
		return
	}
	c.RecognizeImage(c.Image.PNG)
}

// TranslateRecognized translates the recognized text into the picture
// card's target language, on the same engine.
func (c *Core) TranslateRecognized() {
	if c.Image.OCR != "" && c.Image.PNG != nil {
		c.runImageText(c.Image.PNG, c.Image.OCR)
	}
}

// SwitchImageMode shows the picture card's other mode. When that mode
// has no result yet it runs now, cancelling a run of the mode being left
// instead of letting it finish under the new mode's label; with a result
// already there it only switches the view.
func (c *Core) SwitchImageMode(mode ImageMode) {
	if mode == c.Image.Mode || c.Image.PNG == nil {
		return
	}
	shown := c.Image.Text
	if mode == ImageOCR {
		shown = c.Image.OCR
	}
	if shown == "" {
		c.runImage(c.Image.PNG, false, mode)
		return
	}
	c.Image.Mode = mode
	c.changed()
}

// RetryImageSwitchingSubtitles retries the current picture, pausing the
// subtitles for this once even when automatic switching is off.
func (c *Core) RetryImageSwitchingSubtitles() {
	if pic := c.Image.PNG; pic != nil {
		c.runImage(pic, true, c.Image.Mode)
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

func (c *Core) runImage(pic []byte, forceSwitch bool, mode ImageMode) {
	c.runImageJob(pic, forceSwitch, mode, "", false)
}

// runImageText translates recognized text on the picture engine, so the
// local model already serving the card is reused instead of contended.
func (c *Core) runImageText(pic []byte, recognized string) {
	c.runImageJob(pic, false, ImageTranslate, recognized, false)
}

func (c *Core) runImageJob(pic []byte, forceSwitch bool, mode ImageMode, recognized string, copyOCR bool) {
	tgt := c.ImageTgt()
	var terms []translate.Term
	if mode == ImageTranslate && tgt == c.Prefs.Tgt {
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
			r.switched, r.ended = true, ended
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
		if r.ended == nil {
			r.ended = c.SessionController.waitEnded()
		}
	} else {
		c.imageSwitch = nil
	}
	c.ImageService.run(pic, mode, tgt, terms, recognized, copyOCR, r)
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
		c.deps.Server.Release()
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
	if pic := c.Image.PNG; pic != nil && c.Image.Mode == ImageTranslate {
		c.TranslateImage(pic)
	} else {
		c.Image.Text = ""
	}
	c.RetryLookup()
}

func (s *ImageService) run(pic []byte, mode ImageMode, tgt string, terms []translate.Term, recognized string, copyOCR bool, r imageRoute) {
	if s.work.ctx.Err() != nil {
		if r.done != nil {
			r.done()
		}
		return
	}
	s.stopImage()
	run := s.Image.run + 1
	same := pic != nil && bytes.Equal(pic, s.Image.PNG)
	at, text, ocr := s.Image.Area, s.Image.Text, s.Image.OCR
	pic = append([]byte(nil), pic...)
	s.Image = ImageView{PNG: pic, Running: pic != nil, Mode: mode, Via: r.via, Switched: r.switched, CopyOCR: copyOCR, run: run}
	if same {
		// The same picture again (the other action, a retry, a new target
		// language): keep its place and the result already on the card.
		s.Image.Area, s.Image.Text, s.Image.OCR = at, text, ocr
	}
	defer s.changed()
	if pic == nil {
		// No picture (an empty clipboard): the subtitles may already have
		// been paused for it, so finish the switch and let them resume,
		// once the paused session has finished its last sentence.
		if r.done != nil {
			if r.ended == nil {
				r.done()
			} else {
				s.work.Go(func() {
					select {
					case <-r.ended:
						s.work.Post(r.done)
					case <-s.work.ctx.Done():
					}
				})
			}
		}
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
					if mode == ImageOCR {
						s.Image.OCR = text
					} else {
						s.Image.Text = text
					}
					s.changed()
				}
			})
		}
		via, start := r.via, time.Now()
		var spent tokens
		ctx := spent.count(ctx)
		e, err := r.open(ctx)
		var text string
		if err == nil && recognized != "" {
			text, err = e.Translate(ctx, translate.Request{Tgt: tgt, Text: recognized, Written: true, Terms: terms}, stream)
		} else if err == nil && mode == ImageOCR {
			text, err = e.RecognizeImage(ctx, pic, stream)
		} else if err == nil {
			text, err = e.TranslateImage(ctx, pic, tgt, terms, stream)
		}
		cancelled := ctx.Err() != nil
		s.work.Post(func() {
			if s.Image.run != run {
				return
			}
			if cancelled {
				// Cancelled with this run still on the card (the subtitles
				// were started by hand during a picture pause): clear
				// Running and offer a retry, instead of leaving the card
				// running forever and holding the model.
				s.Image.Err, s.Image.ErrMode, s.Image.Running = ctx.Err(), mode, false
				s.imageCancel = nil
				s.changed()
				return
			}
			if mode == ImageOCR {
				s.Image.OCR = text
			} else {
				s.Image.Text = text
			}
			s.Image.Err, s.Image.ErrMode, s.Image.Running, s.Image.Via = err, mode, false, via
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

// Selecting reports whether a region selection is in progress, so
// mouse-button shortcuts stay out of its way.
func (c *Core) Selecting() bool { return c.ImageService.selectCancel != nil }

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

func (c *Core) SelectImage(shown func()) { c.SelectImageMode(shown, ImageTranslate) }

// SelectImageMode lets the user pick a region and runs mode on it.
func (c *Core) SelectImageMode(shown func(), mode ImageMode) {
	c.ImageService.selectImage(func(pic []byte, at image.Rectangle, err error) {
		switch {
		case errors.Is(err, context.Canceled):
		case err != nil:
			log.Println(err)
			c.screenCheckedAt = time.Time{}
			c.CheckScreen()
		default:
			c.runImageJob(pic, false, mode, "", mode == ImageOCR)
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
