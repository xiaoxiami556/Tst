package translate

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/image/draw"
)

const MaxSide = 2048

const MinSide = 1000

const imageTimeout = 2 * time.Minute

var sharedPictures atomic.Pointer[http.Client]

func (e *Endpoint) pictureClient() *http.Client {
	if c := e.pictures.Load(); c != nil {
		return c
	}
	if e.Client != nil {
		return e.Client
	}
	sharedPictures.CompareAndSwap(nil, (&Endpoint{}).anew(imageTimeout))
	return sharedPictures.Load()
}

func (e *Endpoint) switchPictureClient(stalled, fresh *http.Client) {
	if e.Client != nil || e.pictures.Load() != nil {
		e.pictures.Store(fresh)
	} else {
		sharedPictures.CompareAndSwap(stalled, fresh)
	}
	stalled.CloseIdleConnections()
}

var errLooping = errors.New("translate: the model repeats itself")

var ErrNoPictures = errors.New("translate: the model reads no pictures")

func (e *Endpoint) TranslateImage(ctx context.Context, pic []byte, tgt string, terms []Term, onDelta func(string)) (string, error) {
	if !e.format().ReadsPictures() {
		return "", ErrNoPictures
	}
	pic, err := fit(pic, cmp.Or(e.ImageSide, MaxSide))
	if err != nil {
		return "", err
	}
	parts := []map[string]any{
		{"type": "image_url", "image_url": map[string]string{"url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(pic)}},
		{"type": "text", "text": e.format().image(tgt, terms)},
	}
	body := e.request([]message{{"user", parts}}, 0, 2048)
	s, err := e.readImage(ctx, body, onDelta, true)
	return Dedupe(s), err
}

// RecognizeImage reads the text in the picture verbatim, keeping its line
// breaks and order, without translating it.
func (e *Endpoint) RecognizeImage(ctx context.Context, pic []byte, onDelta func(string)) (string, error) {
	if !e.format().ReadsPictures() {
		return "", ErrNoPictures
	}
	pic, err := fit(pic, cmp.Or(e.ImageSide, MaxSide))
	if err != nil {
		return "", err
	}
	parts := []map[string]any{
		{"type": "image_url", "image_url": map[string]string{"url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(pic)}},
		{"type": "text", "text": e.format().ocr()},
	}
	body := e.request([]message{{"user", parts}}, 0, 2048)
	// No Dedupe: repeated lines are part of the text as written.
	return e.readImage(ctx, body, onDelta, false)
}

func (e *Endpoint) readImage(ctx context.Context, body chatRequest, onDelta func(string), dedupe bool) (string, error) {
	if e.ImageWait <= 0 {
		return e.readOne(ctx, body, nil, onDelta, dedupe)
	}
	reused := e.pictureClient()
	var fresh *http.Client
	defer func() {
		if fresh != nil {
			e.switchPictureClient(reused, fresh)
		}
	}()
	stalled := time.NewTimer(6 * e.ImageWait)
	defer stalled.Stop()
	return hedge(ctx, e.ImageWait, stalled.C, onDelta, func(ctx context.Context, n attempt, onDelta func(string)) (string, error) {
		if n == first {
			return e.readOne(ctx, body, reused, onDelta, dedupe)
		}
		fresh = e.anew(imageTimeout)
		return e.readOne(ctx, body, fresh, onDelta, dedupe)
	})
}

func (e *Endpoint) readOne(ctx context.Context, body chatRequest, client *http.Client, onDelta func(string), dedupe bool) (string, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	s, cut, err := e.complete(ctx, body, client, imageTimeout, func(s string) {
		// Looping detection is for translation only (dedupe): recognized
		// text may legitimately repeat a line, as in logs and tables, and
		// must not be cut short as if the model were repeating itself.
		if dedupe && looping(s) {
			cancel(errLooping)
		} else if onDelta != nil {
			if dedupe {
				s = Dedupe(s)
			}
			onDelta(s)
		}
	})
	if err != nil && errors.Is(context.Cause(ctx), errLooping) {
		err = nil
	}
	// A reply cut off at max_tokens says so, instead of ending silently.
	return unfinished(s, cut, err)
}

func (e *Endpoint) anew(timeout time.Duration) *http.Client {
	c := http.Client{Timeout: timeout}
	if e.Client != nil {
		c = *e.Client
	}
	t := c.Transport
	if t == nil {
		t = http.DefaultTransport
	}
	if t, ok := t.(*http.Transport); ok {
		c.Transport = t.Clone()
	}
	return &c
}

func looping(s string) bool {
	lines := strings.Split(s, "\n")
	lines = lines[:len(lines)-1]
	n, last := 0, ""
	for _, l := range slices.Backward(lines) {
		t := strings.TrimSpace(l)
		switch {
		case t == "":
			continue
		case last == "":
			last, n = t, 1
		case t == last:
			n++
		default:
			return false
		}
		if n == 3 {
			return true
		}
	}
	return false
}

func chatOCRPrompt() string {
	return "Transcribe all the text in the image exactly as written, in its original language. Keep the line breaks and reading order. Output only the text, with no translation and no explanation. If there is no text, output nothing."
}

func indexOCRPrompt() string {
	return "请逐字抄录图片中的全部文本，保持原文语言、换行和阅读顺序。只输出原文，不要翻译，不要有任何额外说明。图片中没有文本时不要输出任何内容。"
}

func chatImagePrompt(tgt string, terms []Term) string {
	s := fmt.Sprintf("Translate all the text in the image into %s. Output only the translation.", enName(tgt))
	if len(terms) > 0 {
		pairs := make([]string, len(terms))
		for i, t := range terms {
			pairs[i] = t.Src + " → " + t.Tgt
		}
		s += " Render these names as given: " + strings.Join(pairs, "; ") + "."
	}
	return s
}

func indexImagePrompt(tgt string, terms []Term) string {
	if len(terms) == 0 {
		return fmt.Sprintf("请将图片中的文本翻译为%s，直接输出翻译结果。", zhName(tgt))
	}
	pairs := make([]string, len(terms))
	for i, t := range terms {
		pairs[i] = t.Src + "→" + t.Tgt
	}
	return fmt.Sprintf("请将图片中的文本翻译为%s，并且严格遵循所有约束要求。\n\n【约束要求】\n1. 【硬性要求】专名/术语对照: %s\n只输出译文，不要有任何额外说明。",
		zhName(tgt), strings.Join(pairs, "、"))
}

func fit(pic []byte, max int) ([]byte, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(pic))
	if err != nil {
		return nil, fmt.Errorf("translate: the picture: %w", err)
	}
	long := cfg.Width
	if cfg.Height > long {
		long = cfg.Height
	}
	to := long
	switch {
	case long > max:
		to = max
	case long > 0 && long < MinSide:
		to = min(long*min((MinSide+long-1)/long, 3), max)
	}
	if to == long {
		return pic, nil
	}
	src, err := png.Decode(bytes.NewReader(pic))
	if err != nil {
		return nil, fmt.Errorf("translate: the picture: %w", err)
	}
	w, h := cfg.Width*to/long, cfg.Height*to/long
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var b bytes.Buffer
	if err := png.Encode(&b, dst); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func Dedupe(s string) string {
	lines := strings.Split(s, "\n")
	out := lines[:0]
	last := ""
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t != "" && t == last {
			continue
		}
		if t != "" {
			last = t
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}
