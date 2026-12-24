package settings

import (
	"cmp"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"tomoru/internal/core"
	"tomoru/internal/lang"
	"tomoru/internal/models"
	"tomoru/internal/prefs"
	"tomoru/internal/ui/assets"
	"tomoru/internal/ui/kit"
	"tomoru/internal/ui/shared"
	"tomoru/locales"
)

func (s *Settings) engines(c *ui.Context) {
	k := s.core
	p := kit.Colors(c)
	ui.Text(c, locales.TabEngines()).FontSize(kit.TextDisplay).FontWeight(kit.WeightHeavy).TextColor(p.Ink)
	ui.Column(c).Gap(kit.GroupGap).Children(func() {
		s.kind(c, core.ASR)
		s.speakersCard(c)
	})
	ui.Column(c).Gap(kit.GroupGap).Children(func() {
		s.kind(c, core.MT)
		kit.RowsCard(c).Children(func() {
			kit.SettingRow(c, 0, locales.DraftLabel(), locales.DraftDesc(), func() {
				draft := k.Preferences().Draft
				if kit.Switch(c, &draft, locales.DraftLabel()).Changed() {
					k.UpdatePrefs(func(p *prefs.Prefs) { p.Draft = draft })
				}
			})
			s.selections(c)
		})
	})
	s.pictures(c)
	s.endpointDialog(c)
	if dir := k.ModelsDir(); dir != "" {
		kit.Group(c, locales.StorageTitle(), nil, kit.RowsCard, func() {
			s.modelsFolder(c, dir)
			s.unused(c)
		})
	}
}

type enginesEdit struct {
	setup map[core.Kind]string
	api   endpointEdit
	svc   map[string]*serviceEdit
}

func (s *Settings) serviceEdit(id string) *serviceEdit {
	if s.svc == nil {
		s.svc = map[string]*serviceEdit{}
	}
	if s.svc[id] == nil {
		s.svc[id] = &serviceEdit{}
	}
	return s.svc[id]
}

const progressRedraw = 250 * time.Millisecond

var formWidth = kit.Space(130)

func (s *Settings) setUp(kind core.Kind, family string) {
	if s.setup == nil {
		s.setup = map[core.Kind]string{}
	}
	s.setup[kind] = family
	s.closeService(kind)
}

func (s *Settings) closeSetup(kind core.Kind) {
	delete(s.setup, kind)
	s.closeService(kind)
}

func (s *Settings) closeService(kind core.Kind) {
	if kind == core.MT {
		s.closeAPI()
	}
	for id, d := range s.svc {
		if _, ok := s.core.Engine(kind, id); ok && d.open {
			s.core.ForgetTest(d.test)
			*d = serviceEdit{}
		}
	}
}

func (s *Settings) pictures(c *ui.Context) {
	k := s.core
	id, err := k.ImageEngineID()
	chosen, ok := k.Engine(core.MT, id)
	if !ok || err != nil {
		chosen = core.Engine{} // none yet: a local model to download, or the cloud to pick
	}
	kit.Group(c, locales.ImageTitle(), nil, kit.RowsCard, func() {
		kit.SettingRow(c, 0, locales.Engine(), locales.ImageLocalFirstNote(), func() {
			kit.Control(c, func() {
				kit.Picker(c, shared.EngineName(chosen), func(m *ui.Menu) {
					all := k.ImageEngines()
					for _, cloud := range []bool{false, true} {
						head := locales.TagLocal()
						if cloud {
							head = locales.TagCloud()
						}
						for _, e := range all {
							if e.Cloud != cloud {
								continue
							}
							if head != "" {
								if cloud {
									m.Separator()
								}
								m.Item(head).Disabled(true)
								head = ""
							}
							name := shared.EngineName(e)
							if size, ok := core.CloudSizeByID(e.ID); ok {
								name = "Index-Translate " + size.Label
							}
							if m.Item(name).Checked(e.ID == id).Chosen() {
								k.SetImageEngine(e.ID)
							}
						}
					}
				}).Grow(1).Shrink(1).MinWidth(0).Label(locales.Engine())
			})
		})
		kit.SettingRow(c, 1, locales.ImageAutoSwitch(), locales.ImageAutoSwitchDesc(), func() {
			on := k.Preferences().ImageSwitchesModel()
			if kit.Switch(c, &on, locales.ImageAutoSwitch()).Changed() {
				k.UpdatePrefs(func(p *prefs.Prefs) { p.ImageAutoSwitch = &on })
			}
		})
		kit.SettingRow(c, 2, locales.ImageShortcutRow(), "", func() {
			kit.Control(c, func() {
				shared.ShortcutField(c, k, s.nav, core.PictureShortcut, locales.ImageShortcut(), &s.imageKeys)
			})
		})
	})
}

func (s *Settings) selections(c *ui.Context) {
	k := s.core
	on := k.Preferences().SelectionTranslate
	if on {
		k.CheckSelectionAccess()
		c.After(core.RefreshEvery)
	}
	kit.SettingRow(c, 1, locales.SelectionTitle(), locales.SelectionDesc(), func() {
		if kit.Switch(c, &on, locales.SelectionTitle()).Changed() {
			k.SetSelectionTranslate(on)
			if on && core.AsksAccess() {
				s.nav.GuideAccessibility()
			}
		}
	})
	if on && core.AsksAccess() && (k.SelectionAccess == core.PermissionDenied || k.SelectionAccess == core.PermissionUnknown) {
		kit.SettingRow(c, 2, locales.SelectionAccess(), locales.SelectionAccessOff(), func() {
			if kit.Button(c, kit.Plain, kit.Small, nil, locales.OpenSystemSettings()).Clicked() {
				s.nav.GuideAccessibility()
			}
		})
	}
	if on && !core.AsksAccess() && k.SelectionAccess == core.PermissionDenied {
		kit.SettingRow(c, 2, locales.SelectionAccess(), locales.SelectionDesktopNo(), nil)
	}
	if on && !core.AsksAccess() && k.SelectionAccess == core.PermissionUnknown {
		kit.SettingRow(c, 2, locales.SelectionAccess(), locales.SelectionExtension(), func() {
			if kit.Button(c, kit.Plain, kit.Small, nil, locales.ExtensionInstall()).Clicked() {
				k.RequestSelectionAccess()
			}
		})
	}
	if on && k.SelectionAccess == core.PermissionRelogin {
		kit.SettingRow(c, 2, locales.SelectionAccess(), locales.ExtensionRelogin(), nil)
	}
}

func (s *Settings) modelsFolder(c *ui.Context, dir string) {
	k := s.core
	mv := k.ModelsMoving()
	kit.SettingRowUnder(c, 0, locales.ModelsFolder(), dir, func() {
		if mv.Active {
			return
		}
		ui.Row(c).Gap(kit.Space(2)).Shrink(0).Children(func() {
			if kit.Button(c, kit.Plain, kit.Small, nil, shared.OnEach(locales.ShowInFinder(), locales.ShowInExplorer(), locales.ShowInFolder())).Clicked() {
				mygo.Shell.ShowItemInFolder(dir)
			}
			if kit.Button(c, kit.Plain, kit.Small, nil, locales.ModelsFolderChange()).Clicked() {
				shared.ChangeModelsFolder(k, dir)
			}
		})
	}, shared.ModelsMoveNote(c, mv))
}

func (s *Settings) kind(c *ui.Context, kind core.Kind) {
	k := s.core
	title := locales.EnginesAsr()
	if kind == core.MT {
		title = locales.EnginesMt()
	}
	fams := k.Families(kind)
	if len(fams) == 0 {
		return
	}
	cur := max(0, slices.IndexFunc(fams, s.inUse))
	f := fams[cur]
	kit.Group(c.Key(kind), title, nil, kit.RowsCard, func() {
		if online, _ := k.Network(); kind == core.MT && !online {
			kit.Warning(c, locales.OfflineNote()).Margin(kit.Space(3), 0, kit.Space(1))
		}
		kit.SettingRow(c, 0, locales.Engine(), shared.FamilyNote(f), func() {
			kit.Control(c, func() {
				kit.Picker(c, shared.FamilyName(f), s.familyMenu(kind, fams)).Grow(1).Shrink(1).MinWidth(0).Label(title)
			})
		})
		i := s.detail(c, kind, f, 1)
		s.elsewhere(c, fams, cur, i)
	})
	s.setupDialog(c, kind, fams)
}

func (s *Settings) familyMenu(kind core.Kind, fams [][]core.Engine) func(m *ui.Menu) {
	k := s.core
	return func(m *ui.Menu) {
		for i, f := range fams {
			if i == 0 || f[0].Cloud != fams[i-1][0].Cloud {
				if i > 0 {
					m.Separator()
				}
				head := locales.TagLocal()
				if f[0].Cloud {
					head = locales.TagCloud()
				}
				m.Item(head).Disabled(true)
			}
			tag, meta := s.state(f)
			item := m.Item(shared.FamilyName(f)).Checked(s.inUse(f))
			if tag != "" {
				item = item.Trailing(tag)
			}
			if len(meta) > 0 {
				item = item.Subtitle(strings.Join(meta, locales.ListSeparator()))
			}
			if item.Chosen() {
				e, ok := k.Pick(f)
				if ok && (kind != core.ASR || k.SpokenWith(f[0]) == k.Preferences().Src) {
					k.Use(kind, e.ID)
				} else {
					s.setUp(kind, f[0].Family())
				}
			}
		}
		if kind != core.MT {
			return
		}
		m.Separator()
		if m.Item(locales.AddApi() + "…").Chosen() {
			s.editAPI(&s.learnAPI, prefs.Endpoint{})
		}
	}
}

func (s *Settings) homeLink(c *ui.Context, f []core.Engine) {
	if label, url := home(f[0].Family()); url != "" {
		if kit.Button(c, kit.Quiet, kit.Small, assets.External, label).Clicked() {
			c.OpenURL(url)
		}
	}
}

func (s *Settings) setupDialog(c *ui.Context, kind core.Kind, fams [][]core.Engine) {
	k := s.core
	family, ok := s.setup[kind]
	if !ok {
		return
	}
	i := slices.IndexFunc(fams, func(f []core.Engine) bool { return f[0].Family() == family })
	if i < 0 || s.inUse(fams[i]) {
		s.closeSetup(kind)
		return
	}
	f := fams[i]
	open := true
	kit.Dialog(c.Key([2]any{"setup", kind}), &open, shared.FamilyName(f), shared.FamilyNote(f), func() {
		if src := k.Preferences().Src; kind == core.ASR {
			switch then := k.SpokenWith(f[0]); {
			case then == src:
			case src == lang.Auto:
				kit.Warning(c, locales.CantDetectSwitch(shared.LangName(then)))
			default:
				kit.Warning(c, locales.DoesntHearSwitch(shared.LangName(src), shared.LangName(then)))
			}
		}
		ui.Column(c).Children(func() { s.detail(c, kind, f, 0) })
		kit.DialogActions(c, func() {
			ui.Box(c).Grow(1)
			if kit.Button(c, kit.Plain, kit.Medium, nil, locales.Done()).Clicked() {
				open = false
			}
			if e, ok := k.Pick(f); ok && kit.Button(c, kit.Primary, kit.Medium, nil, locales.Use()).Clicked() {
				k.Use(kind, e.ID)
			}
		})
	})
	if !open {
		s.closeSetup(kind)
	}
}

func (s *Settings) elsewhere(c *ui.Context, fams [][]core.Engine, cur, i int) {
	k := s.core
	if k.ModelsMoving().Active {
		return
	}
	for j, f := range fams {
		if j == cur {
			continue
		}
		for _, e := range f {
			if e.Model == nil {
				continue
			}
			st := k.ModelStatus(e.ID)
			if st.State != models.Downloading {
				continue
			}
			c.After(progressRedraw)
			kit.SettingRowUnder(c.Key(e.ID), i, shared.EngineName(e), "", func() {
				s.download(c, e, st, true)
			}, func() {
				kit.OptionProgress(c, float64(st.Done)/float64(max(st.Total, 1)), locales.Downloading(shared.Size(st.Done), shared.Size(st.Total)))
			})
			i++
		}
	}
}

func (s *Settings) unused(c *ui.Context) {
	k := s.core
	if k.ModelsMoving().Active {
		return
	}
	i := 1
	for _, kind := range []core.Kind{core.ASR, core.MT} {
		for _, f := range k.Families(kind) {
			if s.inUse(f) {
				continue
			}
			for _, e := range f {
				if e.Model == nil || k.ModelStatus(e.ID).State != models.Ready {
					continue
				}
				kit.SettingRow(c.Key(e.ID), i, shared.EngineName(e), shared.Size(e.Model.Size), func() { s.deleteModel(c, e) })
				i++
			}
		}
	}
}

func (s *Settings) inUse(f []core.Engine) bool {
	return slices.ContainsFunc(f, func(e core.Engine) bool { return e.ID == s.core.InUse(e.Kind) })
}

func (s *Settings) state(f []core.Engine) (tag string, meta []string) {
	k := s.core
	_, usable := k.Pick(f)
	on := s.inUse(f)
	switch {
	case f[0].ID == "apple":
		tag = locales.TagBuiltIn()
	case slices.ContainsFunc(f, k.Recommended):
		tag = locales.TagRecommended()
	}
	sizes := len(f) > 1 && (f[0].Model != nil || f[0].Family() == "cloud")
	var loading *core.Engine
	var st models.Status
	var have []string
	for _, e := range f {
		if e.Model != nil && k.ModelStatus(e.ID).State == models.Ready {
			have = append(have, e.Model.Label)
		}
	}
	for _, e := range f {
		if e.Model != nil && !k.ModelsMoving().Active {
			if st = k.ModelStatus(e.ID); st.State == models.Downloading {
				loading = &e
				break
			}
		}
	}
	switch {
	case on && sizes:
		for _, e := range f {
			if e.ID == k.InUse(e.Kind) {
				meta = []string{sizeLabel(e)}
			}
		}
		if loading != nil {
			meta = append(meta, locales.SizeDownloading(loading.Model.Label))
		}
	case !on && f[0].Kind == core.ASR && k.SpokenWith(f[0]) != k.Preferences().Src:
		meta = []string{locales.DoesntHear(shared.LangName(k.Preferences().Src))}
		if k.Preferences().Src == lang.Auto {
			meta = []string{locales.CantDetect()}
		}
	case loading != nil:
		meta = []string{locales.Downloading(shared.Size(st.Done), shared.Size(st.Total))}
		if sizes {
			meta = []string{locales.SizeDownloading(loading.Model.Label), meta[0]}
		}
	case f[0].Cloud && !usable:
		meta = []string{locales.NeedsKey()}
		if core.SelfHosted(f[0].ID) {
			meta = []string{locales.NeedsKeyOrServer()}
		}
	case f[0].Model != nil && len(have) == 0:
		meta = []string{locales.NotDownloaded(shared.Size(f[0].Model.Size))}
		if sizes {
			meta = []string{locales.SizesNotDownloaded(len(f))}
		}
	case sizes && f[0].Model != nil:
		meta = []string{locales.SizesDownloaded(len(f), strings.Join(have, locales.ListSeparator()))}
	case f[0].Model != nil:
		meta = []string{locales.Downloaded()}
	default:
		meta = summary(k, f[0])
		if len(meta) == 0 {
			meta = []string{shared.FamilyNote(f)}
		}
	}
	return tag, meta
}

func sizeLabel(e core.Engine) string {
	if e.Model != nil {
		return e.Model.Label
	}
	size, _ := core.CloudSizeByID(e.ID)
	return size.Label
}

func summary(k *core.Core, e core.Engine) []string {
	switch {
	case e.Endpoint != nil:
		return []string{e.Endpoint.Model, host(e.Endpoint.URL)}
	case e.Cloud && (k.API(e.ID).Key || k.API(e.ID).URL != "" && !core.NeedsKey(e.ID, k.API(e.ID).URL)):
		a := k.API(e.ID)
		info := core.ServiceOf(e.ID)
		u, model := cmp.Or(a.URL, info.URL), cmp.Or(a.Model, info.Default())
		if !a.Key {
			return []string{model, host(u)}
		}
		return []string{model, host(u), locales.KeySaved()}
	}
	return nil
}

func (s *Settings) detail(c *ui.Context, kind core.Kind, f []core.Engine, i int) int {
	k := s.core
	switch e := f[0]; e.Source() {
	case core.SourceLocal:
		label := locales.ModelSizes()
		if len(f) == 1 {
			label = locales.EndpointModel()
		}
		kit.SettingRowUnder(c, i, label, "", func() { s.homeLink(c, f) }, func() { s.sizes(c, kind, f) })
		i++
	case core.SourceIndexCloud:
		kit.SettingRowUnder(c, i, locales.ModelSizes(), "", func() { s.homeLink(c, f) }, func() { s.cloudSizes(c, kind, f) })
		i++
	case core.SourceService, core.SourceUserAPI:
		i = s.service(c, e, i)
	}
	if kind == core.ASR {
		if hears := k.Hears(f[0].ID); len(hears) > 0 {
			names := make([]string, len(hears))
			for i, l := range hears {
				names[i] = shared.LangName(l)
			}
			all := strings.Join(names, locales.ListSeparator())
			kit.SettingRowUnder(c, i, locales.SupportedLanguages(), "", nil, func() { kit.Caption(c, all).MaxLines(2).Tooltip(all) })
			i++
		}
	}
	return i
}

func (s *Settings) sizes(c *ui.Context, kind core.Kind, f []core.Engine) {
	k := s.core
	_, metered := k.Network()
	moving := k.ModelsMoving().Active
	rows := make([]kit.Option, len(f))
	for i, e := range f {
		m := *e.Model
		st := k.ModelStatus(e.ID)
		note := shared.ModelNote(m, st, k.Runs(m))
		o := kit.Option{Key: e.ID, On: e.ID == k.InUse(kind), Off: !k.Usable(e), Title: m.Label, Amount: note[0], Meta: note[1:]}
		if note := shared.SizeNote(m); note != "" {
			o.Meta = append([]string{note}, o.Meta...)
		}
		if k.Recommended(e) {
			o.Tag, o.Accent = locales.TagRecommended(), true
		}
		short := k.Shortfall(m)
		if short != (core.Shortfall{}) {
			o.Warn = true
			o.Meta = []string{locales.TooLarge(int(short.NeedGB), int(short.HasGB))}
			if short.GPU {
				o.Meta = []string{locales.TooLargeGpu(int(short.NeedGB), int(short.HasGB))}
			}
		}
		o.Action = func() { s.download(c, e, st, short == core.Shortfall{}) }
		var below []func()
		if st.State == models.Downloading && !moving {
			c.After(progressRedraw)
			o.Meter = func() ui.Element {
				return kit.OptionProgress(c, float64(st.Done)/float64(max(st.Total, 1)), locales.Downloading(shared.Size(st.Done), shared.Size(st.Total)))
			}
		}
		if why := shared.DownloadError(st.Err); why != "" && st.State == models.Missing {
			below = append(below, func() { kit.Warning(c, why) })
		}
		if st.State == models.Missing && metered && short == (core.Shortfall{}) {
			below = append(below, func() { kit.Caption(c, locales.MeteredNote(shared.Size(m.Size-st.Done))) })
		}
		if len(below) > 0 {
			o.Below = func() {
				for _, fn := range below {
					fn()
				}
			}
		}
		rows[i] = o
	}
	if i := kit.OptionTiles(c, rows); i >= 0 && !rows[i].On {
		k.Use(kind, f[i].ID)
	}
}

func (s *Settings) cloudSizes(c *ui.Context, kind core.Kind, f []core.Engine) {
	k := s.core
	rows := make([]kit.Option, len(f))
	for i, e := range f {
		rows[i] = kit.Option{Key: e.ID, On: e.ID == k.InUse(kind), Title: sizeLabel(e)}
		if k.Recommended(e) {
			rows[i].Tag, rows[i].Accent = locales.TagRecommended(), true
		}
	}
	if i := kit.OptionTiles(c, rows); i >= 0 && !rows[i].On {
		k.Use(kind, f[i].ID)
	}
}

func home(family string) (label, url string) {
	switch family {
	case "SenseVoice":
		return "GitHub", "https://github.com/QwenAudio/SenseVoice"
	case "Qwen3-ASR":
		return "GitHub", "https://github.com/QwenLM/Qwen3-ASR"
	case "Index-Translate", "cloud":
		return "GitHub", core.CloudRepo
	case "Qwen3-VL":
		return "GitHub", "https://github.com/QwenLM/Qwen3-VL"
	case "Hy-MT":
		return "GitHub", "https://github.com/Tencent-Hunyuan/Hy-MT3"
	case core.QwenCloud:
		return locales.LinkModelStudio(), "https://help.aliyun.com/zh/model-studio/real-time-speech-recognition-user-guide"
	case core.OpenAI:
		return "OpenAI", "https://developers.openai.com/api/docs/guides/speech-to-text"
	case core.HyMTCloud:
		return locales.LinkTokenHub(), "https://console.cloud.tencent.com/tokenhub/models/detail?modelId=hy-mt2-plus&regionId=1"
	}
	return "", ""
}

func (s *Settings) download(c *ui.Context, e core.Engine, st models.Status, runs bool) {
	k := s.core
	if k.ModelsMoving().Active {
		return
	}
	switch st.State {
	case models.Missing:
		if !runs {
			return
		}
		label := locales.DownloadModel()
		switch {
		case st.Done > 0:
			label = locales.DownloadResume()
		case st.Err != nil:
			label = locales.Retry()
		}
		if kit.Button(c, kit.Plain, kit.Small, assets.Download, label).Clicked() {
			k.Download(e.ID)
		}
	case models.Downloading:
		if kit.CancelButton(c, locales.Cancel()).Clicked() {
			k.CancelDownload(e.ID)
		}
	case models.Verifying:
		kit.Caption(c, locales.Verifying())
	case models.Ready:
		kit.Caption(c, locales.Downloaded())
		s.deleteModel(c, e)
	}
}

func (s *Settings) deleteModel(c *ui.Context, e core.Engine) {
	k := s.core
	del := kit.DeleteButton(c, kit.Small, locales.Delete())
	question, detail := locales.AskDeleteModel(shared.EngineName(e)), locales.AskDeleteModelDetail(shared.Size(e.Model.Size))
	if e.Model.Legacy {
		detail = locales.AskDeleteLegacyModel()
	}
	remove := func(c *ui.Context) {
		k.DeleteModel(e.ID)
		c.Toast(locales.ModelDeleted(shared.EngineName(e)))
	}
	if del.Clicked() {
		if k.InUse(e.Kind) == e.ID {
			s.ask(question, s.takingOver(e.Kind, *e.Model), remove)
		} else {
			s.confirmingDeleteModel = e.ID
		}
	}
	open := s.confirmingDeleteModel == e.ID
	if kit.Popconfirm(c, del, &open, question, detail, locales.Delete()) {
		remove(c)
	}
	if !open && s.confirmingDeleteModel == e.ID {
		s.confirmingDeleteModel = ""
	}
}

func (s *Settings) takingOver(k core.Kind, m models.Model) string {
	size := shared.Size(m.Size)
	next, ok := s.core.Engine(k, core.Successor(k))
	switch {
	case !ok || next.ID == "":
		return locales.AskDeleteModelLast(size)
	case m.Legacy:
		return locales.AskDeleteLegacyModelInUse(shared.EngineName(next))
	}
	return locales.AskDeleteModelInUse(shared.EngineName(next), size)
}

func (s *Settings) service(c *ui.Context, e core.Engine, i int) int {
	k := s.core
	usable := k.Usable(e)
	var editing bool
	var edit func()
	d := s.serviceEdit(e.ID)
	switch e.Source() {
	case core.SourceUserAPI:
		editing = s.api.open && s.api.e.ID == e.Endpoint.ID
		ep := *e.Endpoint
		edit = func() { s.editAPI(&s.api, ep) }
	case core.SourceService:
		if !usable && !d.open {
			d.Open(k, e.ID)
		}
		editing = d.open
		edit = func() { d.Open(k, e.ID) }
	}
	form := func(fn func()) {
		ui.Column(c).MaxWidth(formWidth).Gap(kit.Space(3)).Children(fn)
	}
	link := func() { s.homeLink(c, []core.Engine{e}) }
	switch {
	case !usable:
		kit.SettingRowUnder(c, i, locales.Service(), "", link, func() {
			form(func() { s.serviceForm(c, d, false) })
		})
	case !editing:
		kit.SettingRowUnder(c, i, locales.Service(), "", func() {
			link()
			if kit.Button(c, kit.Quiet, kit.Small, assets.Pencil, locales.Edit()).Clicked() {
				edit()
			}
			if ep := e.Endpoint; ep != nil && kit.DeleteButton(c, kit.Small, locales.Delete()).Clicked() {
				s.deleteAPI(c, *ep)
			}
		}, func() {
			kit.Notes(c, summary(k, e), kit.TextBody, kit.Colors(c).Ink)
		})
	case e.Source() == core.SourceUserAPI:
		kit.SettingRowUnder(c, i, locales.Service(), "", nil, func() {
			form(func() { s.apiForm(c, &s.api, func() { s.closeAPI() }) })
		})
	default:
		kit.SettingRowUnder(c, i, locales.Service(), "", link, func() {
			form(func() { s.serviceForm(c, d, true) })
		})
	}
	return i + 1
}

func host(u string) string {
	if p, err := url.Parse(u); err == nil && p.Host != "" {
		return p.Host
	}
	return u
}
