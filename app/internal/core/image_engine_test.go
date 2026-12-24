package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tomoru/internal/prefs"
	"tomoru/internal/translate"
)

func TestImageEngineUpgrade(t *testing.T) {
	for _, tc := range []struct {
		name, mt, image, want string
		vision                prefs.Vision
	}{
		{"cloud", "cloud", "", "cloud", 0},
		{"local model", "local-9b", "", "local-9b", 0},
		{"API not tested", "custom:a", "", "custom:a", prefs.VisionUnknown},
		{"API reading pictures", "custom:a", "", "custom:a", prefs.VisionYes},
		{"API reading none", "custom:a", "", "cloud", prefs.VisionNo},
		{"API gone", "custom:gone", "", "cloud", 0},
		{"chosen before", "local-9b", "cloud", "cloud", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := prefs.Default("zh-Hans")
			p.Onboarded, p.MT, p.ImageMT = true, tc.mt, tc.image
			p.Endpoints = []prefs.Endpoint{{ID: "a", Name: "A", URL: "http://a", Model: "m", Vision: tc.vision}}
			c := New(p, Deps{Post: func(func()) {}})
			if c.Prefs.ImageMT != tc.want {
				t.Errorf("pictures with %q, want %q", c.Prefs.ImageMT, tc.want)
			}
			c.SetEngine("cloud")
			if c.Prefs.ImageMT != tc.want {
				t.Errorf("after choosing the subtitles' engine: pictures with %q, want %q", c.Prefs.ImageMT, tc.want)
			}
		})
	}
}

func TestImageEngineInGuide(t *testing.T) {
	c, _, m, _, _ := engineCore(t)
	m.ready["local-2b"] = true
	c.Choose(MT, "local-2b")
	if c.Prefs.ImageMT != "local-2b" {
		t.Errorf("in the guide: pictures with %q", c.Prefs.ImageMT)
	}
	c.Choose(MT, "cloud")
	c.UpdatePrefs(func(p *prefs.Prefs) { p.Onboarded = true })
	c.Choose(MT, "local-2b")
	if c.Prefs.ImageMT != "cloud" {
		t.Errorf("after the guide: pictures with %q", c.Prefs.ImageMT)
	}
}

func TestImageEngineMenu(t *testing.T) {
	c, _, m, _, _ := engineCore(t)
	c.Prefs.Endpoints = []prefs.Endpoint{
		{ID: "new", Name: "Not tested"},
		{ID: "sees", Name: "Reads", Vision: prefs.VisionYes},
		{ID: "text", Name: "Text only", Vision: prefs.VisionNo},
		{ID: "hymt", Name: "Hy-MT2", Format: "hy-mt"},
	}
	ids := func() []string {
		var out []string
		for _, e := range c.ImageEngines() {
			out = append(out, e.ID)
		}
		return out
	}
	if got, want := ids(), []string{"cloud-2b", "cloud-9b", "cloud", "custom:new", "custom:sees"}; !slices.Equal(got, want) {
		t.Errorf("nothing downloaded: %q, want %q", got, want)
	}
	m.ready["local-2b"], m.ready["sensevoice-small"], m.ready["hy-mt3-1.8b"] = true, true, true
	if got, want := ids(), []string{"local-2b", "cloud-2b", "cloud-9b", "cloud", "custom:new", "custom:sees"}; !slices.Equal(got, want) {
		t.Errorf("2B downloaded: %q, want %q", got, want)
	}
	c.SetImageEngine("custom:sees")
	if c.Prefs.ImageMT != "custom:sees" {
		t.Errorf("chosen %q", c.Prefs.ImageMT)
	}
}

func TestImageEngineOnly(t *testing.T) {
	var cloudAsked atomic.Int32
	var model atomic.Value
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cloudAsked.Add(1)
		var body struct{ Model string }
		json.NewDecoder(r.Body).Decode(&body)
		model.Store(body.Model)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"云端\"}}]}\n\n")
	}))
	defer cloud.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "busy", http.StatusServiceUnavailable)
	}))
	defer api.Close()
	c, f, m, srv, _ := engineCore(t)
	c.EngineService.imageCloud = func() *translate.Endpoint {
		return &translate.Endpoint{URL: cloud.URL, Model: "m", Format: translate.Index}
	}
	c.Prefs.Onboarded = true
	pic := picture()
	done := func() {
		t.Helper()
		for deadline := time.Now().Add(2 * time.Second); c.Image.Running; {
			if time.Now().After(deadline) {
				t.Fatalf("still translating: %+v", c.Image)
			}
			f.flush(t, 1)
		}
	}

	m.ready["local-2b"], m.ready["local-9b"] = true, true
	c.SetEngine("local-9b")
	srv.url = cloud.URL // the local server answers like the cloud fake
	c.TranslateImage(pic)
	done()
	if c.Image.Via != "local-9b" || len(srv.ensured) == 0 {
		t.Errorf("a ready local vision model should win over the cloud default: %+v, served %q", c.Image, srv.ensured)
	}
	c.SetImageEngine("cloud-9b")
	c.TranslateImage(pic)
	done()
	if c.Image.Via != "cloud-9b" || model.Load() != "Index-Translate-9B" {
		t.Errorf("pictures with the cloud's 9B: %+v, asked for %v", c.Image, model.Load())
	}
	c.SetImageEngine("cloud")

	id := c.SaveEndpoint(prefs.Endpoint{Name: "Mine", URL: api.URL, Model: "m"}, "key")
	c.SetImageEngine(prefs.EndpointEngine(id))
	asked := cloudAsked.Load()
	c.TranslateImage(pic)
	done()
	if c.Image.Err == nil || c.Image.Via != prefs.EndpointEngine(id) || cloudAsked.Load() != asked {
		t.Errorf("the API failed: %+v; the cloud asked %d times more", c.Image, cloudAsked.Load()-asked)
	}

	off := false
	c.Prefs.ImageAutoSwitch = &off
	c.Start()
	f.flush(t, 1)
	c.SetImageEngine("local-2b")
	ensured := len(srv.ensured)
	c.TranslateImage(pic)
	done()
	if !errors.Is(c.Image.Err, ErrModelBusy) || len(srv.ensured) != ensured {
		t.Errorf("9B translating the subtitles: %+v, served %q", c.Image, srv.ensured)
	}
	releases := srv.releases
	c.CloseImage()
	if srv.releases != releases {
		t.Errorf("closing the card stopped the subtitles' llama-server")
	}
}

func translatePicture(t *testing.T, c *Core, f *fake) ImageView {
	t.Helper()
	c.TranslateImage(picture())
	for deadline := time.Now().Add(2 * time.Second); c.Image.Running; {
		if time.Now().After(deadline) {
			t.Fatalf("still translating: %+v", c.Image)
		}
		f.flush(t, 1)
	}
	return c.Image
}

func TestImageEngineDeleted(t *testing.T) {
	c, f, m, _, _ := engineCore(t)
	c.Prefs.Onboarded = true
	m.ready["local-2b"] = true
	c.SetImageEngine("local-2b")
	c.DeleteModel("local-2b")
	if c.Prefs.ImageMT != "local-2b" {
		t.Errorf("model deleted: pictures with %q", c.Prefs.ImageMT)
	}
	if im := translatePicture(t, c, f); !errors.Is(im.Err, ErrModelMissing) || im.Via != "local-2b" {
		t.Errorf("model deleted: %+v", im)
	}

	id := c.SaveEndpoint(prefs.Endpoint{Name: "Mine", URL: "http://127.0.0.1:1", Model: "m"}, "")
	c.SetImageEngine(prefs.EndpointEngine(id))
	undo := c.DeleteEndpoint(id)
	if c.Prefs.ImageMT != prefs.EndpointEngine(id) {
		t.Errorf("API deleted: pictures with %q", c.Prefs.ImageMT)
	}
	if im := translatePicture(t, c, f); !errors.Is(im.Err, ErrNoEndpoint) {
		t.Errorf("API deleted: %+v", im)
	}
	undo()
	if _, ok := c.Prefs.Endpoint(id); !ok || c.Prefs.ImageMT != prefs.EndpointEngine(id) {
		t.Errorf("deleting undone: pictures with %q", c.Prefs.ImageMT)
	}
}

func TestEndpointReadsPictures(t *testing.T) {
	var sent atomic.Value
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "image_url") {
			sent.Store(string(b))
			if strings.Contains(string(b), `"model":"text`) {
				http.Error(w, `{"error":"unknown variant image_url"}`, http.StatusBadRequest)
				return
			}
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"大家晚上好。\"}}]}\n\n")
	}))
	defer api.Close()
	c, f, _, _, _ := engineCore(t)
	c.Prefs.Onboarded = true
	test := func(e prefs.Endpoint) TestResult {
		t.Helper()
		c.TestEndpoint("dialog", e, "")
		f.flush(t, 1)
		return c.Tests["dialog"]
	}

	id := c.SaveEndpoint(prefs.Endpoint{Name: "Mine", URL: api.URL, Model: "text"}, "")
	c.SetImageEngine(prefs.EndpointEngine(id))
	saved, _ := c.Prefs.Endpoint(id)
	e := *saved
	if r := test(e); r.Err != nil || r.Vision != prefs.VisionNo {
		t.Fatalf("text only: %+v", r)
	}
	if body, _ := sent.Load().(string); !strings.Contains(body, "data:image/png;base64,") {
		t.Errorf("no picture sent: %.200s", body)
	}
	if e, _ := c.Prefs.Endpoint(id); e.Vision != prefs.VisionNo || c.Prefs.ImageMT != prefs.EndpointEngine(id) {
		t.Errorf("found text only: kept %v, pictures with %q", e.Vision, c.Prefs.ImageMT)
	}
	if im := translatePicture(t, c, f); !errors.Is(im.Err, ErrNoVision) {
		t.Errorf("found text only, a picture: %+v", im)
	}

	e.Model = "sees"
	if r := test(e); r.Vision != prefs.VisionYes {
		t.Fatalf("reads pictures: %+v", r)
	}
	if e, _ := c.Prefs.Endpoint(id); e.Vision != prefs.VisionNo {
		t.Errorf("another model tested, the one saved now %v", e.Vision)
	}
	c.SaveEndpoint(e, "")
	if e, _ := c.Prefs.Endpoint(id); e.Vision != prefs.VisionYes {
		t.Errorf("saved as tested: %v", e.Vision)
	}

	added := prefs.Endpoint{Name: "New", URL: api.URL + "/v1", Model: "text-2"}
	test(added)
	added.ID = c.SaveEndpoint(added, "")
	if e, _ := c.Prefs.Endpoint(added.ID); e.Vision != prefs.VisionNo {
		t.Errorf("a new one tested, then saved: %v", e.Vision)
	}
	added.Model = "other"
	c.SaveEndpoint(added, "")
	if e, _ := c.Prefs.Endpoint(added.ID); e.Vision != prefs.VisionUnknown {
		t.Errorf("its model changed: %v", e.Vision)
	}

	e.URL = "http://127.0.0.1:1"
	if r := test(e); r.Err == nil || r.Vision != prefs.VisionUnknown {
		t.Errorf("unreachable: %+v", r)
	}
}

func TestVisionOf(t *testing.T) {
	for status, want := range map[int]prefs.Vision{
		http.StatusBadRequest: prefs.VisionNo, http.StatusUnprocessableEntity: prefs.VisionNo,
		http.StatusInternalServerError: prefs.VisionNo, http.StatusTooManyRequests: prefs.VisionUnknown,
		http.StatusBadGateway: prefs.VisionUnknown, http.StatusServiceUnavailable: prefs.VisionUnknown,
		http.StatusGatewayTimeout: prefs.VisionUnknown,
	} {
		if got := visionOf(&translate.StatusError{Status: status}); got != want {
			t.Errorf("%d: %v, want %v", status, got, want)
		}
	}
}

func TestEndpointNoPictures(t *testing.T) {
	var pictures atomic.Int32
	var line atomic.Value
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "image_url") {
			pictures.Add(1)
		} else {
			line.Store(string(b))
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"大家晚上好。\"}}]}\n\n")
	}))
	defer api.Close()
	c, f, _, _, _ := engineCore(t)
	c.Prefs.Onboarded = true
	id := c.SaveEndpoint(prefs.Endpoint{Name: "Mine", URL: api.URL, Model: "m"}, "")
	c.SetImageEngine(prefs.EndpointEngine(id))
	saved, _ := c.Prefs.Endpoint(id)
	e := *saved
	e.Format = "hy-mt"

	c.TestEndpoint("dialog", e, "")
	f.flush(t, 1)
	if r := c.Tests["dialog"]; r.Err != nil || r.Text != "大家晚上好。" || r.Vision != prefs.VisionNo || pictures.Load() != 0 {
		t.Fatalf("test %+v, %d pictures sent", r, pictures.Load())
	}
	if body, _ := line.Load().(string); !strings.Contains(body, "【待翻译文本】") {
		t.Errorf("not asked as Hy-MT: %.300s", body)
	}
	c.SaveEndpoint(e, "")
	if c.Prefs.ImageMT != prefs.EndpointEngine(id) {
		t.Errorf("saved as Hy-MT: pictures with %q", c.Prefs.ImageMT)
	}
	if im := translatePicture(t, c, f); !errors.Is(im.Err, ErrNoVision) || pictures.Load() != 0 {
		t.Errorf("saved as Hy-MT, a picture: %+v, %d sent", im, pictures.Load())
	}
}

func picture() []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	return b.Bytes()
}

func TestImageLocalFirst(t *testing.T) {
	var cloudAsked atomic.Int32
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cloudAsked.Add(1)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"云端\"}}]}\n\n")
	}))
	defer cloud.Close()
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"本地\"}}]}\n\n")
	}))
	defer local.Close()
	c, f, m, srv, _ := engineCore(t)
	c.EngineService.imageCloud = func() *translate.Endpoint {
		return &translate.Endpoint{URL: cloud.URL, Model: "m", Format: translate.Index}
	}
	c.Prefs.Onboarded = true
	srv.url = local.URL

	// No local vision model ready and none chosen: no silent cloud.
	c.SetEngine("cloud")
	if im := translatePicture(t, c, f); !errors.Is(im.Err, ErrNoLocalVision) || cloudAsked.Load() != 0 {
		t.Errorf("no local model: %+v, cloud asked %d", im, cloudAsked.Load())
	}
	// Explicitly choosing the cloud is honored.
	c.SetImageEngine("cloud")
	if im := translatePicture(t, c, f); im.Via != "cloud" || cloudAsked.Load() != 1 {
		t.Errorf("cloud chosen: %+v, cloud asked %d", im, cloudAsked.Load())
	}

	// A ready local vision model beats a cloud subtitle engine and a
	// non-vision local one, without an explicit picture choice.
	c.Prefs.ImageMT, c.Prefs.ImageMTChosen = "cloud", false
	m.ready["local-2b"], m.ready["hy-mt3-1.8b"] = true, true
	c.SetEngine("hy-mt3-1.8b")
	if im := translatePicture(t, c, f); im.Via != "local-2b" || im.Text != "本地" || cloudAsked.Load() != 1 {
		t.Errorf("local ready: %+v, cloud asked %d", im, cloudAsked.Load())
	}
	// An explicitly chosen local model is used as chosen.
	m.ready["local-9b"] = true
	c.SetImageEngine("local-9b")
	if im := translatePicture(t, c, f); im.Via != "local-9b" {
		t.Errorf("local chosen: %+v", im)
	}
}

func TestImageSharesSubtitleModel(t *testing.T) {
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"本地\"}}]}\n\n")
	}))
	defer local.Close()
	c, f, m, srv, _ := engineCore(t)
	c.Prefs.Onboarded = true
	srv.url = local.URL
	m.ready["local-2b"], m.ready["local-9b"] = true, true
	c.SetEngine("local-9b")
	c.Prefs.ImageMT, c.Prefs.ImageMTChosen = "local-2b", false
	c.Start()
	f.flush(t, 1)
	if im := translatePicture(t, c, f); im.Via != "local-9b" || im.Err != nil || im.Switched {
		t.Errorf("shared model: %+v", im)
	}
	if !c.Running {
		t.Error("subtitles stopped for a shared model")
	}
	for _, path := range srv.ensured {
		if path != m.Path("local-9b") {
			t.Errorf("ensured %q, want only the subtitles' model", srv.ensured)
		}
	}
}

func TestImageAutoSwitchRestoresSubtitles(t *testing.T) {
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"本地\"}}]}\n\n")
	}))
	defer local.Close()
	c, f, m, srv, _ := engineCore(t)
	c.Prefs.Onboarded = true
	srv.url = local.URL
	m.ready["hy-mt3-1.8b"], m.ready["local-2b"] = true, true
	c.SetEngine("hy-mt3-1.8b")
	c.SetImageEngine("local-2b") // explicit choice beats sharing
	c.Start()
	f.flush(t, 1)
	sessions := len(f.sessions)
	im := translatePicture(t, c, f)
	f.until(t, func() bool { return c.Running && len(f.sessions) > sessions })
	if im.Via != "local-2b" || im.Err != nil || !im.Switched {
		t.Errorf("switched picture: %+v", im)
	}
	if !c.Running || len(f.sessions) <= sessions {
		t.Errorf("subtitles not restored: running %v, sessions %d -> %d", c.Running, sessions, len(f.sessions))
	}
	if c.Prefs.MT != "hy-mt3-1.8b" || c.Prefs.ImageMT != "local-2b" {
		t.Errorf("choices changed: MT %q, image %q", c.Prefs.MT, c.Prefs.ImageMT)
	}
}

func TestImageAutoSwitchRestoresOnError(t *testing.T) {
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer broken.Close()
	c, f, m, srv, _ := engineCore(t)
	c.Prefs.Onboarded = true
	srv.url = broken.URL
	m.ready["hy-mt3-1.8b"], m.ready["local-2b"] = true, true
	c.SetEngine("hy-mt3-1.8b")
	c.SetImageEngine("local-2b")
	c.Start()
	f.flush(t, 1)
	im := translatePicture(t, c, f)
	f.until(t, func() bool { return c.Running })
	if im.Err == nil || !im.Switched {
		t.Errorf("failed picture: %+v", im)
	}
	if !c.Running {
		t.Error("subtitles not restored after the picture failed")
	}
}

func TestImageForceSwitchOnce(t *testing.T) {
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"本地\"}}]}\n\n")
	}))
	defer local.Close()
	c, f, m, srv, _ := engineCore(t)
	c.Prefs.Onboarded = true
	off := false
	c.Prefs.ImageAutoSwitch = &off
	srv.url = local.URL
	m.ready["hy-mt3-1.8b"], m.ready["local-2b"] = true, true
	c.SetEngine("hy-mt3-1.8b")
	c.SetImageEngine("local-2b")
	c.Start()
	f.flush(t, 1)
	if im := translatePicture(t, c, f); !errors.Is(im.Err, ErrModelBusy) || !c.Running || !c.ImageSwitchAvailable() {
		t.Fatalf("switch off: %+v, running %v", im, c.Running)
	}
	c.RetryImageSwitchingSubtitles()
	for deadline := time.Now().Add(2 * time.Second); c.Image.Running; {
		if time.Now().After(deadline) {
			t.Fatalf("still translating: %+v", c.Image)
		}
		f.flush(t, 1)
	}
	f.until(t, func() bool { return c.Running })
	if c.Image.Err != nil || !c.Image.Switched {
		t.Errorf("forced switch: %+v", c.Image)
	}
	if c.Prefs.ImageSwitchesModel() {
		t.Error("the one-off switch turned the setting on")
	}
}

func recognizePicture(t *testing.T, c *Core, f *fake) ImageView {
	t.Helper()
	c.RecognizeImage(picture())
	for deadline := time.Now().Add(2 * time.Second); c.Image.Running; {
		if time.Now().After(deadline) {
			t.Fatalf("still recognizing: %+v", c.Image)
		}
		f.flush(t, 1)
	}
	return c.Image
}

func TestRecognizeLocalFirst(t *testing.T) {
	var cloudAsked atomic.Int32
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cloudAsked.Add(1)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"云端原文\"}}]}\n\n")
	}))
	defer cloud.Close()
	var prompts []string
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		prompts = append(prompts, string(b))
		answer := "クラウド：行くぞ。"
		if !strings.Contains(string(b), "逐字抄录") {
			answer = "克劳德：走吧。"
		}
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", answer)
	}))
	defer local.Close()
	c, f, m, srv, _ := engineCore(t)
	c.EngineService.imageCloud = func() *translate.Endpoint {
		return &translate.Endpoint{URL: cloud.URL, Model: "m", Format: translate.Index}
	}
	c.Prefs.Onboarded = true
	srv.url = local.URL

	// No local vision model ready: OCR must not quietly go to the cloud.
	c.SetEngine("cloud")
	if im := recognizePicture(t, c, f); !errors.Is(im.Err, ErrNoLocalVision) || cloudAsked.Load() != 0 || im.Mode != ImageOCR {
		t.Errorf("no local model: %+v, cloud asked %d", im, cloudAsked.Load())
	}
	// Explicitly choosing the cloud is honored.
	c.SetImageEngine("cloud")
	if im := recognizePicture(t, c, f); im.Via != "cloud" || im.OCR != "云端原文" || cloudAsked.Load() != 1 {
		t.Errorf("cloud chosen: %+v, cloud asked %d", im, cloudAsked.Load())
	}
	// A ready local vision model wins without an explicit choice.
	c.Prefs.ImageMT, c.Prefs.ImageMTChosen = "cloud", false
	m.ready["local-2b"] = true
	if im := recognizePicture(t, c, f); im.Via != "local-2b" || im.OCR != "クラウド：行くぞ。" || cloudAsked.Load() != 1 {
		t.Errorf("local ready: %+v, cloud asked %d", im, cloudAsked.Load())
	}
	// Translating the recognized text feeds the text itself, on the same
	// engine, and keeps the recognized text on the card.
	c.TranslateRecognized()
	for deadline := time.Now().Add(2 * time.Second); c.Image.Running; {
		if time.Now().After(deadline) {
			t.Fatalf("still translating recognized: %+v", c.Image)
		}
		f.flush(t, 1)
	}
	if c.Image.Mode != ImageTranslate || c.Image.Text != "克劳德：走吧。" || c.Image.OCR != "クラウド：行くぞ。" {
		t.Errorf("translated recognized: %+v", c.Image)
	}
	if last := prompts[len(prompts)-1]; !strings.Contains(last, "クラウド：行くぞ。") || strings.Contains(last, "image_url") {
		t.Errorf("recognized text not fed as text: %s", last)
	}
}

// An empty clipboard (no picture) must not leave the subtitles paused:
// they were stopped for a picture that never arrived.
func TestImageNoPictureRestoresSubtitles(t *testing.T) {
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"本地\"}}]}\n\n")
	}))
	defer local.Close()
	c, f, m, srv, _ := engineCore(t)
	c.Prefs.Onboarded = true
	srv.url = local.URL
	m.ready["hy-mt3-1.8b"], m.ready["local-2b"] = true, true
	c.SetEngine("hy-mt3-1.8b")
	c.SetImageEngine("local-2b")
	c.Start()
	f.flush(t, 1)
	for _, run := range []func([]byte){c.TranslateImage, c.RecognizeImage} {
		sessions := len(f.sessions)
		run(nil)
		f.until(t, func() bool { return c.Running && len(f.sessions) > sessions })
		if c.Image.PNG != nil || c.Image.Running {
			t.Errorf("no picture: %+v", c.Image)
		}
		if !c.Running {
			t.Error("subtitles not restored after no picture")
		}
	}
}

// A stale picture engine id errors; it never quietly becomes the cloud.
func TestImageUnknownEngineNeverCloud(t *testing.T) {
	var cloudAsked atomic.Int32
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cloudAsked.Add(1)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"云端\"}}]}\n\n")
	}))
	defer cloud.Close()
	c, f, _, _, _ := engineCore(t)
	c.EngineService.imageCloud = func() *translate.Endpoint {
		return &translate.Endpoint{URL: cloud.URL, Model: "m", Format: translate.Index}
	}
	c.Prefs.Onboarded = true
	c.SetImageEngine("gone-engine")
	if im := translatePicture(t, c, f); !errors.Is(im.Err, ErrNoEndpoint) || im.Via != "gone-engine" {
		t.Errorf("unknown engine: %+v", im)
	}
	if im := recognizePicture(t, c, f); !errors.Is(im.Err, ErrNoEndpoint) || im.Via != "gone-engine" {
		t.Errorf("unknown engine, OCR: %+v", im)
	}
	if cloudAsked.Load() != 0 {
		t.Errorf("the cloud was asked %d times for an unknown engine", cloudAsked.Load())
	}
}

// Starting the subtitles by hand during a picture pause cancels the
// picture and clears its Running, instead of leaving the card running
// (and holding the model) forever.
func TestImageManualStartClearsRunning(t *testing.T) {
	var asked atomic.Bool
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		asked.Store(true)
		<-r.Context().Done()
	}))
	defer slow.Close()
	c, f, m, srv, _ := engineCore(t)
	c.Prefs.Onboarded = true
	srv.url = slow.URL
	m.ready["hy-mt3-1.8b"], m.ready["local-2b"] = true, true
	c.SetEngine("hy-mt3-1.8b")
	c.SetImageEngine("local-2b")
	c.Start()
	f.flush(t, 1)
	c.TranslateImage(picture())
	f.until(t, asked.Load)
	if c.Running || !c.Image.Running {
		t.Fatalf("paused for the picture: subtitles %v, image %+v", c.Running, c.Image)
	}
	c.Start()
	f.until(t, func() bool { return c.Running && !c.Image.Running })
	if !errors.Is(c.Image.Err, context.Canceled) || c.Image.ErrMode != ImageTranslate {
		t.Errorf("cancelled picture: %+v", c.Image)
	}
}

// Switching mode while a run is in flight starts the target mode (the
// old run is cancelled), rather than relabelling the running job.
func TestSwitchImageModeWhileRunning(t *testing.T) {
	asked := make(chan struct{})
	var once atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "逐字抄录") {
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"原文\"}}]}\n\n")
			return
		}
		if once.CompareAndSwap(false, true) {
			close(asked)
		}
		<-r.Context().Done()
	}))
	defer srv.Close()
	c, f := newCore(t)
	c.ImageService.endpoint = &translate.Endpoint{URL: srv.URL, Model: "m", Format: translate.Index}
	c.TranslateImage(picture())
	<-asked
	c.SwitchImageMode(ImageOCR)
	if c.Image.Mode != ImageOCR || !c.Image.Running {
		t.Fatalf("switched while running: %+v", c.Image)
	}
	f.until(t, func() bool { return !c.Image.Running })
	if c.Image.OCR != "原文" || c.Image.Err != nil || c.Image.Mode != ImageOCR {
		t.Errorf("recognized after switching: %+v", c.Image)
	}
}

// One mode's error stays bound to that mode when the card switches away.
func TestImageErrorBoundToMode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "逐字抄录") {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"译文\"}}]}\n\n")
	}))
	defer srv.Close()
	c, f := newCore(t)
	c.ImageService.endpoint = &translate.Endpoint{URL: srv.URL, Model: "m", Format: translate.Index}
	c.TranslateImage(picture())
	f.until(t, func() bool { return !c.Image.Running && c.Image.Text == "译文" })
	c.SwitchImageMode(ImageOCR)
	f.until(t, func() bool { return !c.Image.Running && c.Image.Err != nil })
	if c.Image.ErrMode != ImageOCR {
		t.Fatalf("OCR error bound to %v: %+v", c.Image.ErrMode, c.Image)
	}
	c.SwitchImageMode(ImageTranslate)
	if c.Image.Mode != ImageTranslate || c.Image.Text != "译文" || c.Image.ErrMode != ImageOCR {
		t.Errorf("back to the translation: %+v", c.Image)
	}
}
