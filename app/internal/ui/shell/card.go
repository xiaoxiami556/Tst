package shell

import (
	"bytes"
	"image"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"tomoru/internal/core"
	"tomoru/internal/ui/assets"
	"tomoru/internal/ui/imagecard"
	"tomoru/internal/ui/kit"
	"tomoru/internal/ui/shared"
	"tomoru/locales"
)

const cardGap = 8

func (s *Shell) showImage() {
	if s.image != nil {
		return
	}
	s.ClosePanel()
	at, selected := s.selected()
	centered := !selected
	if !selected {
		at = s.tray.Bounds()
	}
	work := mygo.Screen.DisplayMatching(at).WorkArea
	prefs := s.core.Preferences()
	w, h := cardSize(prefs.ImageW, prefs.ImageH, work)
	if pic, _, err := image.DecodeConfig(bytes.NewReader(s.core.Image.PNG)); err == nil && prefs.ImageH <= 0 {
		h = min(h, imagecard.FitHeight(w, pic.Width, pic.Height))
	}
	x, y, _ := cardPlace(at, centered, w, h, work)
	var card *mygo.Window
	d := imagecard.New(s.core, func() { card.Close() }, s.TranslateImage)
	d.Peek = func() { s.pinPicture(card) }
	d.CopyPicture = func() error { return mygo.Clipboard.WriteImage(s.core.Image.PNG) }
	d.SavePicture = func(done func(bool, error)) {
		s.savePicture(card, s.core.Image.PNG, done)
	}
	card = mygo.NewWindow(mygo.WindowOptions{Title: locales.ImageTitle(), Position: &mygo.Point{X: x, Y: y}, Width: w, Height: h,
		MinWidth: imagecard.MinWidth, MinHeight: imagecard.MinHeight,
		UseContentSize: true, Panel: true, Transparent: shared.PanelsSquare, CornerRadius: shared.PanelRadius(), TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true,
		DisableMinimize: true, DisableMaximize: true, DisableFullScreen: true,
		Content: ui.View(d.View)})
	s.image = card
	resized := false
	card.OnResize(func() {
		if cw, ch := card.ContentSize(); cw != w || ch != h {
			w, h, resized = cw, ch, true
		}
	})
	card.OnClosed(func() {
		if resized {
			s.core.SetImageSize(w, h)
		}
		if s.image == card {
			s.image = nil
			s.core.CloseImage()
		}
	})
}

func cardSize(w, h int, work mygo.Rectangle) (int, int) {
	if w <= 0 || h <= 0 {
		w, h = imagecard.Width, imagecard.Height
	}
	w = min(max(w, imagecard.MinWidth), work.Width-2*cardGap)
	h = min(max(h, imagecard.MinHeight), work.Height-2*cardGap)
	return w, h
}

func cardPlace(at mygo.Rectangle, centered bool, w, h int, work mygo.Rectangle) (x, y int, above bool) {
	if at.Width == 0 && at.Height == 0 {
		return work.X + (work.Width-w)/2, work.Y + (work.Height-h)/2, false
	}
	x = at.X
	if centered {
		x = at.X + at.Width/2 - w/2
	}
	y = at.Y + at.Height + cardGap
	if y+h > work.Y+work.Height && at.Y-cardGap-h >= work.Y {
		y, above = at.Y-cardGap-h, true
	}
	x = max(work.X, min(x, work.X+work.Width-w))
	y = max(work.Y, min(y, work.Y+work.Height-h))
	return x, y, above
}

func (s *Shell) selected() (mygo.Rectangle, bool) {
	a := s.core.Image.Area
	return mygo.Rectangle{X: a.Min.X, Y: a.Min.Y, Width: a.Dx(), Height: a.Dy()}, !a.Empty()
}

type pin struct {
	win     *mygo.Window
	through bool
}

// pinPicture pins the screenshot on screen where it was taken, at its
// original size (snow-shot style), as an always-on-top window that
// outlives the card; several can be pinned at once. Drag to move, edges
// resize, double-click closes, right-click has copy/save/translate/
// recognize/zoom/opacity/click-through.
func (s *Shell) pinPicture(card *mygo.Window) {
	png := s.core.Image.PNG
	pic, _, err := image.DecodeConfig(bytes.NewReader(png))
	if err != nil {
		return
	}
	bitmap, err := ui.DecodeBitmap(png)
	if err != nil {
		return
	}
	area, taken := s.selected()
	var r mygo.Rectangle
	if taken {
		r = area
	} else {
		d := mygo.Screen.DisplayMatching(card.ContentBounds())
		r = pictureBounds(pic.Width, pic.Height, d)
		r.X += 24 * (len(s.pins) % 5)
		r.Y += 24 * (len(s.pins) % 5)
	}
	r.Width, r.Height = max(r.Width, 120), max(r.Height, 80)
	home := r
	opacity := 1.0
	p := &pin{}
	scroll := ui.ScrollState{Y: pinScrollMid}
	zoom := func(f float64) {
		b := p.win.ContentBounds()
		w := int(math.Round(float64(b.Width) * f))
		h := int(math.Round(float64(b.Height) * f))
		if w < 80 || h < 60 {
			return
		}
		p.win.SetBounds(mygo.Rectangle{X: b.X + (b.Width-w)/2, Y: b.Y + (b.Height-h)/2, Width: w, Height: h})
	}
	cycleOpacity := func() {
		switch opacity {
		case 1:
			opacity = .7
		case .7:
			opacity = .45
		default:
			opacity = 1
		}
		p.win.SetOpacity(opacity)
	}
	p.win = mygo.NewWindow(mygo.WindowOptions{Title: locales.ImagePinScreen(), Position: &mygo.Point{X: r.X, Y: r.Y}, Width: r.Width, Height: r.Height,
		MinWidth: 80, MinHeight: 60, UseContentSize: true, Panel: true, AlwaysOnTop: true, Transparent: shared.PanelsSquare, CornerRadius: shared.PanelRadius(), TitleBarStyle: mygo.TitleBarHidden,
		HideWindowButtons: true, DisableMinimize: true, DisableMaximize: true, DisableFullScreen: true,
		Content: ui.View(func(c *ui.Context) {
			c.Root().Background(kit.Colors(c).Paper)
			// The wheel zooms: a hidden scroll range reports its
			// movement, which becomes a zoom step around the centre.
			if scroll.Y != pinScrollMid {
				zoom(math.Exp(float64(pinScrollMid-scroll.Y) / 400))
				scroll.Y = pinScrollMid
			}
			h := float32(p.win.ContentBounds().Height)
			ui.Scroll(c).TrackScroll(&scroll).ScrollbarAxes(false, false).Children(func() {
				ui.Box(c).Height(h + 2*pinScrollMid).Children(func() {
					pinPane(c, s, p, png, bitmap, h, zoom, cycleOpacity, home)
				})
			})
		})})
	s.pins = append(s.pins, p)
	p.win.OnClosed(func() {
		s.pins = slices.DeleteFunc(s.pins, func(q *pin) bool { return q == p })
	})
}

const pinScrollMid = 200

func pinPane(c *ui.Context, s *Shell, p *pin, png []byte, bitmap *ui.Bitmap, h float32, zoom func(float64), cycleOpacity func(), home mygo.Rectangle) {
	pane := ui.Box(c).Absolute().Left(0).Right(0).Top(pinScrollMid).Height(h).DragWindow()
	pane.ContextMenu(func(m *ui.Menu) {
		if m.Item(locales.ImageCopyPicture()).Chosen() {
			mygo.Clipboard.WriteImage(png)
		}
		if m.Item(locales.ImageSave()).Chosen() {
			s.savePicture(p.win, png, nil)
		}
		m.Separator()
		if m.Item(locales.ImageTranslateAction()).Chosen() {
			s.pinAction(png, core.ImageTranslate)
		}
		if m.Item(locales.ImageRecognizeText()).Chosen() {
			s.pinAction(png, core.ImageOCR)
		}
		m.Separator()
		if m.Item(locales.ImageZoomInPin()).Chosen() {
			zoom(1.25)
		}
		if m.Item(locales.ImageZoomOutPin()).Chosen() {
			zoom(.8)
		}
		if m.Item(locales.ImageZoomReset()).Chosen() {
			p.win.SetBounds(home)
		}
		if m.Item(locales.ImageOpacity()).Chosen() {
			cycleOpacity()
		}
		if m.Item(locales.ImageClickThrough()).Checked(p.through).Chosen() {
			p.through = !p.through
			p.win.SetIgnoreMouseEvents(p.through)
			s.redraw()
		}
		m.Separator()
		if m.Item(locales.Close()).Chosen() {
			p.win.Close()
		}
	})
	if pane.WindowDoubleClicked() {
		p.win.Close()
	}
	pane.Children(func() {
		ui.Image(c, bitmap).Fill().Fit(ui.Contain)
		if kit.PictureClose(c, assets.Sliders, locales.ImageOpacity(), pane.Hovered()).Absolute().Top(kit.Space(2)).Right(kit.Space(11)).Clicked() {
			cycleOpacity()
		}
		if kit.PictureClose(c, assets.Close, locales.Close(), pane.Hovered()).Absolute().Top(kit.Space(2)).Right(kit.Space(2)).Clicked() {
			p.win.Close()
		}
	})
}

// pinAction translates or recognizes a pinned picture through the card,
// reusing its result when the card already holds this picture.
func (s *Shell) pinAction(png []byte, mode core.ImageMode) {
	if bytes.Equal(png, s.core.Image.PNG) {
		s.core.SwitchImageMode(mode)
	} else if mode == core.ImageOCR {
		s.core.RecognizeImage(png)
	} else {
		s.core.TranslateImage(png)
	}
	s.showImage()
}

// restorePins turns click-through off on every pin (the tray item is the
// way back, since a through pin takes no clicks itself).
func (s *Shell) restorePins() {
	for _, p := range s.pins {
		if p.through {
			p.through = false
			p.win.SetIgnoreMouseEvents(false)
		}
	}
	s.redraw()
}

func (s *Shell) pinsThrough() bool {
	return slices.ContainsFunc(s.pins, func(p *pin) bool { return p.through })
}

// savePicture asks where to keep the screenshot and writes it as PNG,
// reporting through done (on the UI thread) whether it was saved;
// canceling reports false with no error.
//
// The dialog runs off the UI thread, like the other dialogs in the
// app, parented to the card or pin it came from. Showing it
// synchronously from the card's view instead blocked the frame that
// handled the click: Dialog.Save posts to the main thread and pumps
// events while it waits, which fights the streaming redraws of a
// running translation or recognition, so the dialog could not be
// used until the run finished. The picture bytes are snapshotted by
// the caller, so the run keeps streaming while the dialog is open
// and canceling it changes nothing.
func (s *Shell) savePicture(parent *mygo.Window, png []byte, done func(bool, error)) {
	if png == nil {
		if done != nil {
			done(false, nil)
		}
		return
	}
	png = append([]byte(nil), png...)
	home, _ := os.UserHomeDir()
	opts := mygo.SaveDialogOptions{
		Parent:      parent,
		Title:       locales.ImageSave(),
		DefaultPath: filepath.Join(home, "Pictures", screenshotName(time.Now())),
		Filters:     []mygo.FileFilter{{Name: "PNG", Extensions: []string{"png"}}},
	}
	go func() {
		saved, err := savePicturePNG(opts, png)
		if done == nil {
			return
		}
		mygo.RunOnMain(func() {
			done(saved, err)
			if parent != nil {
				parent.Update(func() {})
			}
		})
	}()
}

func savePicturePNG(opts mygo.SaveDialogOptions, png []byte) (bool, error) {
	path, err := mygo.Dialog.Save(opts)
	if err != nil || path == "" {
		return false, err
	}
	if !strings.HasSuffix(strings.ToLower(path), ".png") {
		path += ".png"
	}
	return true, writePNG(path, png)
}

func screenshotName(t time.Time) string {
	return "Tst-" + t.Format("20060102-150405") + ".png"
}

func writePNG(path string, png []byte) error {
	return os.WriteFile(path, png, 0o644)
}

func pictureBounds(w, h int, d mygo.Display) mygo.Rectangle {
	scale := max(d.ScaleFactor, 1)
	wa := d.WorkArea
	pw, ph := float64(w)/scale, float64(h)/scale
	k := min(1, .9*float64(wa.Width)/pw, .9*float64(wa.Height)/ph)
	dw, dh := int(math.Round(pw*k)), int(math.Round(ph*k))
	return mygo.Rectangle{X: wa.X + (wa.Width-dw)/2, Y: wa.Y + (wa.Height-dh)/2, Width: dw, Height: dh}
}
