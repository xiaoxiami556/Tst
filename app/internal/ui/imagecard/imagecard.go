package imagecard

import (
	"errors"
	"math"
	"net"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"tomoru/internal/core"
	"tomoru/internal/translate"
	"tomoru/internal/ui/assets"
	"tomoru/internal/ui/kit"
	"tomoru/internal/ui/shared"
	"tomoru/locales"
)

const (
	Width, Height       = 440, 440
	MinWidth, MinHeight = 340, 344
)

const (
	thumbHeight = 168
	thumbShare  = .45
)

const (
	headHeight  = 44
	footHeight  = 28
	frameHeight = 16 + 4*12 + 28 // gaps and the screenshot actions row
	lineSpacing = 1.4
	lineHeight  = kit.TextBody * lineSpacing
	fitLines    = 4
)

func FitHeight(w, pw, ph int) int {
	thumb := thumbSize(float32(w), pw, ph)
	h := headHeight + thumb + fitLines*lineHeight + footHeight + frameHeight
	return max(int(math.Ceil(float64(h))), MinHeight)
}

func thumbSize(w float32, pw, ph int) float32 {
	inner := w - 2*kit.Space(4) - 2*kit.Space(2)
	return min(thumbHeight, inner*float32(ph)/float32(max(pw, 1))) + 2*kit.Space(2)
}

type Card struct {
	core  *core.Core
	close func()
	pick  func()

	Peek        func()
	CopyPicture func() error
	SavePicture func() (bool, error)

	pic         int
	bitmap      *ui.Bitmap
	copied      time.Time
	copyOCRDone int
	note        string
	noted       time.Time
	md          markdown.Options
	scroll      ui.ScrollState
}

func New(k *core.Core, close func(), pick func()) *Card {
	return &Card{core: k, close: close, pick: pick, pic: -1, copyOCRDone: -1}
}

func (d *Card) View(c *ui.Context) {
	kit.Paper(c)
	if id := d.core.Image.ID(); id != d.pic {
		d.pic, d.bitmap, d.scroll.Y = id, nil, 0
		if b, err := ui.DecodeBitmap(d.core.Image.PNG); err == nil {
			d.bitmap = b
		}
	}
	p := kit.Colors(c)
	c.Root().Background(p.Paper)
	ui.Column(c).Fill().Padding(0, kit.Space(4), kit.Space(4)).Gap(kit.Space(3)).Children(func() {
		d.head(c)
		if d.core.Image.PNG == nil {
			d.allow(c)
			return
		}
		d.thumbnail(c)
		d.actions(c)
		ui.Column(c).Grow(1).Basis(0).MinHeight(0).Gap(kit.Space(3)).Children(func() { d.translation(c) })
		d.foot(c)
	})
}

func (d *Card) head(c *ui.Context) {
	k, p := d.core, kit.Colors(c)
	ui.Row(c).Gap(kit.Space(2)).Padding(kit.Space(4), 0, 0).AlignItems(ui.Center).DragWindow().Children(func() {
		kit.Icon(c, assets.Picture, kit.IconSizeButton).TextColor(p.LanternText)
		ui.Text(c, locales.ImageTitle()).FontSize(kit.TextBody).FontWeight(kit.WeightBold).TextColor(p.Ink).SingleLine()
		ui.Spacer(c)
		if k.Image.PNG != nil {
			tgt := k.ImageTgt()
			kit.Picker(c, shared.LangName(tgt), kit.Choices(tgt, shared.LangChoices(k.TargetLangs()), shared.LangName, k.SetImageTgt)).
				Label(locales.TranslateInto())
		}
		if kit.IconButton(c, kit.Close, kit.Small, assets.Close, locales.Close()).Clicked() {
			d.close()
		}
	})
}

func (d *Card) allow(c *ui.Context) {
	k, p := d.core, kit.Colors(c)
	k.CheckScreen()
	c.After(core.RefreshEvery)
	ui.Column(c).Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(kit.Space(2)).Padding(0, kit.Space(4), kit.Space(8)).Children(func() {
		ui.Text(c, locales.GuideSelectTitle()).FontSize(kit.TextBody).FontWeight(kit.WeightBold).TextColor(p.Ink)
		switch {
		case k.CanSelect():
			if kit.Button(c, kit.Primary, kit.Small, assets.Picture, locales.TranslateScreen()).Margin(kit.Space(2), 0, 0).Clicked() {
				d.pick()
			}
		case k.Screen == core.PermissionDenied:
			kit.Caption(c, locales.GuideSelectSettings()).TextAlign(ui.Center)
			if kit.Button(c, kit.Primary, kit.Small, nil, locales.OpenSystemSettings()).Margin(kit.Space(2), 0, 0).Clicked() {
				kit.GuideScreenRecording()
			}
		default:
			kit.Caption(c, shared.OnEach(locales.ScreenSelectWhy(), locales.ScreenSelectWhy(), locales.ScreenSelectWhyLinux())).TextAlign(ui.Center)
			label := locales.ScreenSelectTurnOn()
			if k.ScreenAsking {
				label = locales.ScreenSelectAsking()
			}
			if kit.Off(c, kit.Button(c, kit.Primary, kit.Small, assets.Picture, label), k.ScreenAsking || k.Screen == core.PermissionUnchecked).Margin(kit.Space(2), 0, 0).Clicked() {
				k.RequestScreen()
			}
		}
	})
}

func (d *Card) thumbnail(c *ui.Context) {
	if d.bitmap == nil {
		return
	}
	p := kit.Colors(c)
	w, ch := c.Size()
	pw, ph := d.bitmap.Size()
	h := min(thumbSize(w, pw, ph), thumbShare*ch) - 2*kit.Space(2)
	b := ui.ButtonBase(c).Label(locales.ImageZoomIn()).Tooltip(locales.ImageZoomIn()).Cursor(ui.CursorPointer).
		Radius(kit.RadiusInner).Background(p.Sand).Padding(kit.Space(2)).Clip()
	b.Children(func() {
		ui.Image(c, d.bitmap).Height(h).FillWidth().Fit(ui.Contain)
		badge(c, assets.ZoomIn).Opacity(b.AnimateTo("hint", hint(b.Hovered()), kit.Fade))
	})
	if b.Clicked() && d.Peek != nil {
		d.Peek()
	}
}

func badge(c *ui.Context, icon *ui.SVG) ui.Element {
	p := kit.Colors(c)
	return ui.Box(c).Absolute().Right(kit.Space(3)).Bottom(kit.Space(3)).Size(24, 24).Radius(kit.Pill(24)).
		Background(p.Paper.Alpha(.92)).Center().Children(func() {
		kit.Icon(c, icon, kit.TextCaption).TextColor(p.Ink)
	})
}

func hint(hovered bool) float32 {
	if hovered {
		return 1
	}
	return .7
}

// actions is the unified screenshot toolbar: translate, save the
// original, pin it, copy its OCR text, or copy the original picture.
func (d *Card) actions(c *ui.Context) {
	k := d.core
	if d.Peek != nil && c.Shortcut(0, ui.KeyF) {
		d.Peek()
	}
	// Copy-OCR requested before recognition finished: copy as soon as
	// the recognized text is complete.
	if k.Image.CopyOCR && !k.Image.Running && d.copyOCRDone != k.Image.ID() {
		d.copyOCRDone = k.Image.ID()
		if k.Image.OCR != "" && k.Image.Err == nil {
			c.Services().WriteClipboard(k.Image.OCR)
			d.flash(c, locales.ImageCopiedOCR())
		}
	}
	mode := k.Image.Mode
	kind := func(m core.ImageMode) kit.Kind {
		if mode == m {
			return kit.Primary
		}
		return kit.Plain
	}
	ui.Row(c).Gap(kit.Space(2)).AlignItems(ui.Center).Wrap().Children(func() {
		if kit.Button(c, kind(core.ImageTranslate), kit.Small, assets.Languages, locales.ImageTranslateAction()).Clicked() && mode != core.ImageTranslate {
			k.SwitchImageMode(core.ImageTranslate)
		}
		if d.SavePicture != nil && kit.Button(c, kit.Plain, kit.Small, assets.Download, locales.ImageSave()).Clicked() {
			if saved, err := d.SavePicture(); err != nil {
				d.flash(c, locales.ImageSaveFailed())
			} else if saved {
				d.flash(c, locales.ImageSaved())
			}
		}
		if d.Peek != nil && kit.Button(c, kit.Plain, kit.Small, assets.Pin, locales.ImagePinScreen()).Clicked() {
			d.Peek()
		}
		if kit.Button(c, kind(core.ImageOCR), kit.Small, assets.Scan, locales.ImageCopyOCR()).Clicked() {
			k.RequestCopyOCR()
		}
		if d.CopyPicture != nil && kit.Button(c, kit.Plain, kit.Small, assets.Copy, locales.ImageCopyPicture()).Clicked() {
			if err := d.CopyPicture(); err == nil {
				d.flash(c, locales.ImageCopiedPicture())
			} else {
				d.flash(c, locales.ImageSaveFailed())
			}
		}
	})
	if left := d.noted.Add(2 * time.Second).Sub(c.Now()); left > 0 {
		kit.Caption(c, d.note)
		c.After(left)
	}
}

func (d *Card) flash(c *ui.Context, note string) {
	d.note, d.noted = note, c.Now()
}

func (d *Card) translation(c *ui.Context) {
	k := d.core
	im := k.Image
	shown := im.Text
	if im.Mode == core.ImageOCR {
		shown = im.OCR
	}
	switch {
	case shown != "":
		if d.scroll.Y >= d.scroll.MaxY {
			d.scroll.Y = math.MaxFloat32
		}
		kit.BesideScrollbar(ui.Scroll(c)).TrackScroll(&d.scroll).Shrink(1).MinHeight(0).Children(func() {
			if im.Mode == core.ImageOCR {
				// Verbatim: keep the recognized line breaks, no markdown.
				ui.Text(c, shown).FontSize(kit.TextBody).TextColor(kit.Colors(c).Ink)
			} else {
				shared.Translated(c, shown, im.Running, kit.Colors(c).Ink, &d.md)
			}
		})
	case im.Running:
		if im.Mode == core.ImageOCR {
			kit.Caption(c, locales.ImageRecognizing())
		} else {
			shared.Translating(c)
		}
		if im.Switched {
			kit.Caption(c, locales.ImageSwitching())
		}
	}
	if im.Err == nil || im.ErrMode != im.Mode {
		return
	}
	if errors.Is(im.Err, core.ErrNoLocalVision) {
		rec := k.RecommendedVision()
		ui.Column(c).Gap(kit.Space(2)).Children(func() {
			kit.Warning(c, locales.ImageLocalFirst())
			ui.Row(c).Gap(kit.Space(3)).AlignItems(ui.Center).Wrap().Children(func() {
				if kit.Button(c, kit.Primary, kit.Small, assets.Download, locales.ImageDownloadModel(shared.EngineName(rec))).Clicked() {
					k.Download(rec.ID)
				}
				if kit.Button(c, kit.Plain, kit.Small, assets.Cloud, locales.ImageUseCloud()).Clicked() {
					k.SetImageEngine("cloud")
					if im.Mode == core.ImageOCR {
						k.RecognizeImage(im.PNG)
					} else {
						k.TranslateImage(im.PNG)
					}
				}
			})
		})
		return
	}
	ui.Row(c).Gap(kit.Space(3)).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(kit.Space(1)).Children(func() {
			if errors.Is(im.Err, translate.ErrEmpty) {
				if im.Mode == core.ImageOCR {
					kit.Warning(c, locales.ImageOCRNoText())
				} else {
					kit.Warning(c, locales.ImageNoText())
				}
				return
			}
			via, _ := k.Engine(core.MT, im.Via)
			why := im.Err.Error()
			var ne net.Error
			switch {
			case errors.Is(im.Err, core.ErrModelMissing) || errors.Is(im.Err, core.ErrModelsMoving) || errors.Is(im.Err, core.ErrModelBusy) || errors.Is(im.Err, core.ErrNoEndpoint) || errors.Is(im.Err, core.ErrNoVision) || errors.As(im.Err, new(core.LocalError)):
				why = shared.ErrorText(im.Err)
			case via.Cloud && (errors.As(im.Err, &ne) && ne.Timeout() || errors.Is(im.Err, translate.ErrStalled)):
				why = locales.TranslationFailedCloud()
			}
			if via.Endpoint != nil && !errors.Is(im.Err, core.ErrNoEndpoint) {
				kit.Warning(c, locales.ImageEndpointFailed(shared.EngineName(via)))
			} else if im.Mode == core.ImageOCR {
				kit.Warning(c, locales.ImageOCRFailed())
			} else {
				kit.Warning(c, locales.ImageFailed())
			}
			kit.Caption(c, why).MaxLines(2)
		})
		if errors.Is(im.Err, core.ErrModelBusy) && k.ImageSwitchAvailable() {
			if kit.Button(c, kit.Primary, kit.Small, assets.Picture, locales.ImagePauseRetry()).Clicked() {
				k.RetryImageSwitchingSubtitles()
			}
		} else if kit.Button(c, kit.Plain, kit.Small, assets.Reset, locales.Retry()).Clicked() {
			if im.Mode == core.ImageOCR {
				k.RecognizeImage(im.PNG)
			} else {
				k.TranslateImage(im.PNG)
			}
		}
	})
}

func note(k *core.Core) string {
	id := k.Image.Via
	if id == "" {
		id, _ = k.ImageEngineID()
	}
	via, _ := k.Engine(core.MT, id)
	switch {
	case via.Model != nil:
		return locales.ImageNoteLocal()
	case via.Endpoint != nil:
		return locales.ImageNoteEndpoint(shared.EngineName(via))
	}
	return locales.ImageNote()
}

func (d *Card) foot(c *ui.Context) {
	k := d.core
	ui.Row(c).Gap(kit.Space(3)).AlignItems(ui.Center).Children(func() {
		kit.CaptionLink(c, note(k), "Index-Translate", core.CloudRepo).Grow(1).MaxLines(2).Tooltip(locales.ImageKept())
		if k.Image.Mode == core.ImageOCR && k.Image.OCR != "" && !k.Image.Running {
			if kit.Button(c, kit.Primary, kit.Small, assets.Languages, locales.ImageTranslateRecognized()).Clicked() {
				k.TranslateRecognized()
			}
		}
		label, icon := locales.Copy(), assets.Copy
		if left := d.copied.Add(1500 * time.Millisecond).Sub(c.Now()); left > 0 {
			label, icon = locales.Copied(), assets.Check
			c.After(left)
		}
		shown := k.Image.Text
		if k.Image.Mode == core.ImageOCR {
			shown = k.Image.OCR
		}
		if kit.Off(c, kit.Button(c, kit.Plain, kit.Small, icon, label), shown == "").Clicked() {
			c.Services().WriteClipboard(shown)
			d.copied = c.Now()
		}
	})
}
