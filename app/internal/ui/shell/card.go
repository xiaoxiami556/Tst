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
	d.SavePicture = s.savePicture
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

// pinPicture pins the screenshot as an always-on-top floating window that
// outlives the card; several can be pinned at once. Drag to move, resize by
// its edges, the slider button cycles opacity.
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
	d := mygo.Screen.DisplayMatching(card.ContentBounds())
	r := pictureBounds(pic.Width, pic.Height, d)
	// Stagger repeats so a second pin is not hidden under the first.
	r.X += 24 * (len(s.pins) % 5)
	r.Y += 24 * (len(s.pins) % 5)
	opacity := 1.0
	var win *mygo.Window
	win = mygo.NewWindow(mygo.WindowOptions{Title: locales.ImagePin(), Position: &mygo.Point{X: r.X, Y: r.Y}, Width: r.Width, Height: r.Height,
		MinWidth: 120, MinHeight: 80, UseContentSize: true, Panel: true, AlwaysOnTop: true, Transparent: shared.PanelsSquare, CornerRadius: shared.PanelRadius(), TitleBarStyle: mygo.TitleBarHidden,
		HideWindowButtons: true, DisableMinimize: true, DisableMaximize: true, DisableFullScreen: true,
		Content: ui.View(func(c *ui.Context) {
			c.Root().Background(kit.Colors(c).Paper)
			pane := ui.Box(c).Fill().DragWindow()
			pane.Children(func() {
				ui.Image(c, bitmap).Fill().Fit(ui.Contain)
				if kit.PictureClose(c, assets.Sliders, locales.ImageOpacity(), pane.Hovered()).Absolute().Top(kit.Space(2)).Right(kit.Space(11)).Clicked() {
					switch opacity {
					case 1:
						opacity = .7
					case .7:
						opacity = .45
					default:
						opacity = 1
					}
					win.SetOpacity(opacity)
				}
				if kit.PictureClose(c, assets.Close, locales.Close(), pane.Hovered()).Absolute().Top(kit.Space(2)).Right(kit.Space(2)).Clicked() {
					win.Close()
				}
			})
		})})
	s.pins = append(s.pins, win)
	win.OnClosed(func() {
		s.pins = slices.DeleteFunc(s.pins, func(w *mygo.Window) bool { return w == win })
	})
}

// savePicture asks where to keep the screenshot and writes it as PNG.
// It reports false when the user cancels.
func (s *Shell) savePicture() (bool, error) {
	png := s.core.Image.PNG
	if png == nil {
		return false, nil
	}
	home, _ := os.UserHomeDir()
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Title:       locales.ImageSave(),
		DefaultPath: filepath.Join(home, "Pictures", screenshotName(time.Now())),
		Filters:     []mygo.FileFilter{{Name: "PNG", Extensions: []string{"png"}}},
	})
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
