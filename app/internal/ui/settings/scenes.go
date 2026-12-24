package settings

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/egoist/mygo/ui"

	"tomoru/internal/core"
	"tomoru/internal/scene"
	"tomoru/internal/ui/assets"
	"tomoru/internal/ui/kit"
	"tomoru/internal/ui/shared"
	"tomoru/locales"
)

type sceneEdit struct {
	scene      string
	adding     bool
	src, tgt   string
	heard      string
	heardDraft heardDraft
}

type heardDraft struct {
	cell, text string
}

func (d *heardDraft) value(cell, saved string) *string {
	if d.cell == cell {
		return &d.text
	}
	return &saved
}

func (d *heardDraft) focus(cell string, focused bool, text string) {
	switch {
	case focused && d.cell != cell:
		*d = heardDraft{cell, text}
	case !focused && d.cell == cell:
		*d = heardDraft{}
	}
}

func (s *Settings) scenes(c *ui.Context) {
	k, e := s.core, &s.sceneEdit
	if _, ok := k.SceneByID(e.scene); !ok {
		e.scene = k.Preferences().Scene
	}
	p := kit.Colors(c)
	ui.Row(c).Gap(kit.Space(3)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, locales.TabScenes()).FontSize(kit.TextDisplay).FontWeight(kit.WeightHeavy).TextColor(p.Ink).Grow(1).MaxLines(1)
		if kit.Button(c, kit.Plain, kit.Medium, assets.Plus, locales.NewScene()).Clicked() {
			s.afterFrame(func() { e.scene, e.adding = k.AddScene(""), false })
		}
	})
	list := k.SceneList()
	ui.Row(c).Gap(kit.Space(2)).AlignItems(ui.Center).Wrap().Role(ui.RoleTabList).Label(locales.TabScenes()).Children(func() {
		for _, sc := range list {
			var mark func()
			if sc.ID == k.Preferences().Scene {
				mark = func() { kit.InUse(c).Label(locales.SceneInUse()) }
			}
			src, tgt := k.SceneLangs(sc.ID)
			chip := kit.MarkedChip(c.Key(sc.ID), shared.SceneName(sc), sc.ID == e.scene, mark).Role(ui.RoleTab).
				Tooltip(shared.LangName(src) + " → " + shared.LangName(tgt) + "\n" + locales.TermCount(len(sc.Terms)))
			if chip.Clicked() && sc.ID != e.scene {
				e.scene, e.adding, e.heardDraft = sc.ID, false, heardDraft{}
			}
		}
	})
	sc, _ := k.SceneByID(e.scene)
	kit.Card(c).Gap(kit.Space(4)).Children(func() {
		s.sceneDetail(c, sc)
	})
	s.learnDialog(c)
	s.endpointDialog(c)
}

func (s *Settings) sceneDetail(c *ui.Context, sc *scene.Scene) {
	k, e := s.core, &s.sceneEdit
	p := kit.Colors(c)
	id, inUse := sc.ID, sc.ID == k.Preferences().Scene
	before := scene.Clone([]scene.Scene{*sc})[0]
	defer func() {
		if sc.Name == before.Name && sc.About == before.About && reflect.DeepEqual(sc.Terms, before.Terms) {
			return
		}
		k.UpdateScene(id, func(current *scene.Scene) {
			if sc.Name != before.Name {
				current.Name = sc.Name
			}
			if sc.About != before.About {
				current.About = sc.About
			}
			if !reflect.DeepEqual(sc.Terms, before.Terms) {
				current.Terms = scene.Clone([]scene.Scene{*sc})[0].Terms
			}
		})
	}()
	ui.Row(c).Gap(kit.Space(3)).AlignItems(ui.Center).Children(func() {
		if id == "" || sc.IsEmail() {
			ui.Text(c, shared.SceneName(*sc)).FontSize(kit.TextTitle).FontWeight(kit.WeightHeavy).TextColor(p.Ink).Grow(1).MaxLines(1)
		} else {
			kit.CellInput(c.Key("name-"+id), &sc.Name).Placeholder(locales.NewScene()).Label(locales.SceneName()).
				FontSize(kit.TextTitle).FontWeight(kit.WeightHeavy).Height(kit.Space(11)).Grow(1).Margin(0, 0, 0, -kit.Space(2))
		}
		if inUse {
			kit.InUseLabel(c, locales.SceneInUse())
		} else if kit.Button(c, kit.Primary, kit.Small, nil, locales.UseScene()).Clicked() {
			k.SetScene(id)
		}
		if id != "" && !sc.IsEmail() {
			if kit.DeleteButton(c, kit.Small, locales.DeleteScene()).Clicked() {
				name := shared.SceneName(*sc)
				s.afterFrame(func() {
					c.ToastAction(locales.DeletedItem(name), locales.Undo(), k.DeleteScene(id))
					e.scene, e.adding = k.Preferences().Scene, false
				})
			}
		}
	})
	if sc.IsEmail() {
		kit.Caption(c, locales.EmailSceneAbout())
		s.emailForm(c)
	}
	fields(c, func(stack bool) {
		src, tgt := k.SceneLangs(id)
		setSrc := func(l string) { k.SetSceneSrc(id, l) }
		setTgt := func(l string) { k.SetSceneTgt(id, l) }
		fieldLabel(c, locales.SceneLangs())
		ui.Row(c).Gap(kit.Space(2)).AlignItems(ui.Center).MinWidth(0).Wrap().Children(func() {
			kit.Picker(c, shared.LangName(src), kit.Choices(src, shared.LangChoices(k.SceneSourceLangs(id)), shared.LangName, setSrc)).Label(locales.SpokenLanguage()).Shrink(1)
			kit.Icon(c, assets.Arrow, kit.TextBody).TextColor(p.InkWarm)
			kit.Picker(c, shared.LangName(tgt), kit.Choices(tgt, shared.LangChoices(k.TargetLangs()), shared.LangName, setTgt)).Label(locales.TranslateInto()).Shrink(1)
		})
		s.sceneEngine(c, id, core.ASR, locales.EnginesAsr(), stack)
		s.sceneEngine(c, id, core.MT, locales.EnginesMt(), stack)
	})
	if id != "" {
		ui.Column(c).Gap(kit.Space(2)).Children(func() {
			section(c, locales.SceneAbout(), nil, nil)
			kit.TextBox(c.Key("about-"+id), &sc.About).Placeholder(locales.SceneAboutPlaceholder()).Label(locales.SceneAbout()).Height(68)
			kit.Caption(c, locales.SceneAboutHint())
		})
	}
	s.glossary(c, sc)
}

func (s *Settings) sceneEngine(c *ui.Context, id string, kind core.Kind, label string, stack bool) {
	k := s.core
	name := func(engine string) string {
		e, ok := k.Engine(kind, engine)
		if !ok {
			e.ID = engine
		}
		return shared.EngineName(e)
	}
	chosen, active := k.SceneEngine(id, kind), k.SceneActive(id, kind)
	follows := chosen == "" || chosen != active
	auto := locales.SceneEngineDefault(name(k.InUse(kind)))
	value := auto
	if !follows {
		value = name(chosen)
	}
	fieldLabel(c, label)
	ui.Row(c).MinWidth(0).Children(func() {
		kit.Picker(c, value, func(m *ui.Menu) {
			if m.Item(auto).Checked(follows).Chosen() && chosen != "" {
				k.SetSceneEngine(id, kind, "")
			}
			m.Separator()
			for _, e := range k.UsableEngines(kind) {
				if m.Item(shared.EngineName(e)).Checked(!follows && e.ID == chosen).Chosen() && e.ID != chosen {
					k.SetSceneEngine(id, kind, e.ID)
				}
			}
		}).Label(label).Shrink(1)
	})
	if chosen != "" && follows {
		col := 2
		if stack {
			col = 1
		}
		kit.Caption(c, locales.SceneEngineUnavailable(name(chosen))).ColumnStart(col).Margin(-kit.Space(1), 0, 0)
	}
}

const fieldsStackBelow = 440

func fields(c *ui.Context, fn func(stack bool)) ui.Element {
	grid := ui.Grid(c)
	room, was := grid.LayoutBounds().W, ui.Local(grid, "room", func() float32 { return -1 })
	if room != *was {
		*was = room
		c.After(0)
	}
	stack := room > 0 && room < fieldsStackBelow
	if stack {
		grid = grid.Columns(1).GapY(kit.Space(2))
	} else {
		grid = grid.ColumnTracks(ui.FitContent(), ui.Fr(1)).GapX(kit.Space(6)).GapY(kit.Space(3))
	}
	return grid.AlignItems(ui.Center).Children(func() { fn(stack) })
}

func fieldLabel(c *ui.Context, label string) ui.Element {
	return ui.Text(c, label).FontSize(kit.TextBody).TextColor(kit.Colors(c).InkMuted).MaxLines(2)
}

func section(c *ui.Context, label string, after, end func()) {
	ui.Row(c).Height(kit.Space(9)).Gap(kit.Space(2)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(kit.TextBody).FontWeight(kit.WeightBold).TextColor(kit.Colors(c).Ink).MaxLines(1).Shrink(0)
		if after != nil {
			after()
		}
		ui.Spacer(c)
		if end != nil {
			end()
		}
	})
}

func (s *Settings) glossary(c *ui.Context, sc *scene.Scene) {
	k, e := s.core, &s.sceneEdit
	p := kit.Colors(c)
	id := sc.ID
	records := s.sceneRecords(id)
	section(c, locales.Glossary(), func() {
		if len(sc.Terms) > 0 {
			kit.CountBadge(c, len(sc.Terms))
		}
	}, func() {
		if len(records) > 0 && kit.Button(c, kit.Plain, kit.Small, assets.Sparkles, locales.LearnFromRecords()).Clicked() {
			s.learnFrom(records, id)
		}
		if kit.IconButton(c, kit.Plain, kit.Small, assets.Plus, locales.NewTerm()).Clicked() {
			e.adding = true
		}
	})
	if len(sc.Terms) == 0 && !e.adding {
		art, text := kit.ArtTerms, locales.NoTermsYet()
		if len(records) > 0 {
			art, text = kit.ArtTermsLearn, locales.NoTermsLearn()
		}
		if len(k.SceneList()) <= 2 {
			kit.EmptyCard(c).Children(func() { kit.Caption(c, text) })
		} else {
			kit.Empty(c, art, text, nil)
		}
		return
	}
	general := id == ""
	cells := func(src, tgt, heard func(), action func()) {
		tracks := []ui.Track{ui.Fr(1), ui.Fr(1)}
		if !general {
			tracks = append(tracks, ui.Fr(1.3))
		}
		tracks = append(tracks, ui.Fixed(kit.Space(8)))
		ui.Box(c).Grid().ColumnTracks(tracks...).Gap(kit.Space(2)).AlignItems(ui.Center).Children(func() {
			src()
			tgt()
			if !general {
				heard()
			}
			action()
		})
	}
	ui.Column(c).Children(func() {
		ui.Box(c).Background(p.Paper).Radius(kit.RadiusInner).Padding(kit.Space(2), kit.Space(1)).Children(func() {
			head := func(s string) func() {
				return func() {
					ui.Text(c, s).FontSize(kit.TextCaption).FontWeight(kit.WeightBold).TextColor(p.InkMuted).Padding(0, kit.Space(2)).MaxLines(1)
				}
			}
			cells(head(locales.TermSrc()), head(locales.TermTgt()), head(locales.TermHeard()), func() { ui.Box(c) })
		})
		row := func(key string, fn func()) {
			ui.Box(c.Key(key)).Padding(kit.Space(1)).BorderWidth(1, 0, 0).BorderColor(p.LineSoft).Children(fn)
		}
		if e.adding {
			row("new", func() {
				var submitted bool
				add := func(in ui.Element) { submitted = in.Submitted() || submitted }
				cells(func() {
					add(kit.CellInput(c.Key("new-src"), &e.src).Placeholder(locales.TermSrc()).Label(locales.TermSrc()).FontWeight(kit.WeightBold).AutoFocus())
				}, func() {
					add(kit.CellInput(c.Key("new-tgt"), &e.tgt).Placeholder(locales.TermTgt()).Label(locales.TermTgt()))
				}, func() {
					add(kit.CellInput(c.Key("new-heard"), &e.heard).Placeholder(locales.TermHeardHint()).Label(locales.TermHeard()).FontSize(kit.TextControl))
				}, func() {
					ok := strings.TrimSpace(e.src) != "" && strings.TrimSpace(e.tgt) != ""
					if (kit.Off(c, kit.IconButton(c, kit.Plain, kit.Small, assets.Check, locales.AddTerm()), !ok).Clicked() || submitted) && ok {
						t := scene.Term{Src: e.src, Tgt: e.tgt, Heard: splitHeard(e.heard)}
						s.afterFrame(func() {
							k.AddTerm(id, t)
							e.src, e.tgt, e.heard, e.adding = "", "", "", false
						})
					}
				})
			})
		}
		for i := range sc.Terms {
			term := &sc.Terms[i]
			key := fmt.Sprintf("%s-%d-", id, i)
			row(key, func() {
				cells(func() {
					ui.Row(c).Gap(kit.Space(1)).AlignItems(ui.Center).MinWidth(0).Children(func() {
						kit.CellInput(c.Key(key+"src"), &term.Src).Label(locales.TermSrc()).FontWeight(kit.WeightBold).Grow(1)
						if term.Learned {
							kit.Icon(c, assets.Sparkles, kit.TextCaption).TextColor(p.Lantern).Tooltip(locales.TermLearned()).Label(locales.TermLearned())
						}
					})
				}, func() {
					kit.CellInput(c.Key(key+"tgt"), &term.Tgt).Label(locales.TermTgt())
				}, func() {
					s.heardCell(c, key, term)
				}, func() {
					if kit.DeleteButton(c.Key(key+"del"), kit.Small, locales.Delete()).Clicked() {
						name := term.Src
						s.afterFrame(func() {
							c.ToastAction(locales.DeletedItem(name), locales.Undo(), k.DeleteTerm(id, i))
							e.heardDraft = heardDraft{}
						})
					}
				})
			})
		}
	})
}

func (s *Settings) heardCell(c *ui.Context, key string, term *scene.Term) {
	d := &s.sceneEdit.heardDraft
	v := d.value(key, strings.Join(term.Heard, locales.TermHeardSep()))
	in := kit.CellInput(c.Key(key+"heard"), v).Label(locales.TermHeard()).FontSize(kit.TextControl).TextColor(kit.Colors(c).InkMuted)
	if in.Changed() {
		term.Heard = splitHeard(*v)
	}
	d.focus(key, in.Focused(), *v)
}

func splitHeard(s string) []string {
	var heard []string
	for _, h := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(",，、", r) }) {
		if h = strings.TrimSpace(h); h != "" {
			heard = append(heard, h)
		}
	}
	return heard
}

func (s *Settings) sceneRecords(id string) []string {
	k := s.core
	if !k.HistoryOn() {
		return nil
	}
	if k.HistoryStale() {
		k.LoadHistory()
	}
	var paths []string
	for _, r := range k.History.Records {
		if r.Head.Scene == id {
			paths = append(paths, r.Path)
		}
	}
	return paths
}
