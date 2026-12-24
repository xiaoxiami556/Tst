package settings

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"tomoru/internal/core"
	"tomoru/internal/prefs"
	"tomoru/internal/ui/assets"
	"tomoru/internal/ui/kit"
	"tomoru/internal/ui/shared"
	"tomoru/locales"
)

func (s *Settings) about(c *ui.Context) {
	p := kit.Colors(c)
	site := core.SitePage(shownLanguage())
	kit.Sky(c, kit.RadiusCard).Padding(kit.Space(6), kit.Space(6)).Children(func() {
		ui.Row(c).Gap(kit.Space(5)).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Image(c, assets.AppIcon).Size(104, 104).Margin(-8)
			ui.Column(c).Gap(kit.Space(1)).Grow(1).Basis(0).MinWidth(kit.Space(50)).Children(func() {
				ui.Link(c, "Tst", site).FontSize(kit.TextDisplay).FontWeight(kit.WeightHeavy).TextColor(p.Ink).AlignSelf(ui.Start)
				ui.Text(c, locales.Tagline()).FontSize(kit.TextBody).TextColor(p.InkMuted)
			})
			ui.Row(c).Gap(kit.Space(2)).Children(func() {
				if kit.GlassButton(c, kit.Small, assets.Globe, locales.AboutWebsite()).Clicked() {
					c.OpenURL(site)
				}
				if kit.GlassButton(c, kit.Small, assets.GitHub, "GitHub").Clicked() {
					c.OpenURL(core.Repo)
				}
			})
		})
	})
	kit.RowsCard(c).Children(func() {
		kit.SettingRow(c, 0, locales.AboutVersion(mygo.App.Version()), "", func() {
			if kit.Button(c, kit.Plain, kit.Small, nil, locales.CheckForUpdates()).Clicked() {
				updater.CheckForUpdates()
			}
		})
		kit.SettingRow(c, 1, locales.AboutGuide(), "", func() {
			if kit.Button(c, kit.Plain, kit.Small, nil, locales.AboutRerun()).Clicked() {
				s.core.UpdatePrefs(func(p *prefs.Prefs) { p.Onboarded, p.GuidePage = false, "" })
				s.nav.ShowGuide()
			}
		})
		if path := s.core.LogPath(); path != "" {
			kit.SettingRow(c, 2, locales.AboutLogs(), "", func() {
				if kit.Button(c, kit.Plain, kit.Small, nil, shared.OnEach(locales.ShowInFinder(), locales.ShowInExplorer(), locales.ShowInFolder())).Clicked() {
					mygo.Shell.ShowItemInFolder(path)
				}
			})
		}
		kit.SettingRow(c, 3, locales.Feedback(), locales.FeedbackHint(), func() {
			if kit.Button(c, kit.Plain, kit.Small, nil, locales.FeedbackOpen()).Clicked() {
				s.feedback.open = true
			}
		})
	})
	s.feedbackDialog(c)
	licenses := func() {
		if dir := s.core.LicensesDir(); dir != "" {
			if kit.Button(c, kit.Plain, kit.Small, nil, locales.AboutLicenses()).Clicked() {
				mygo.Shell.OpenPath(dir)
			}
		}
	}
	kit.GroupHead(c, func() {
		kit.Linked(c, locales.AboutLicense(), "GPL-3.0", core.Repo+"/blob/main/LICENSE", kit.TextGroup, p.Ink).
			FontWeight(kit.WeightHeavy).Grow(1)
	}, licenses, kit.Card, func() {
		list := credits()
		kit.TileGrid(c, len(list), creditWidth, 4, func(i int) { creditTile(c.Key(i), list[i]) })
	})
}

const creditWidth = 150

func creditTile(c *ui.Context, w credit) {
	p := kit.Colors(c)
	ui.Column(c).MinWidth(0).Padding(kit.Space(3)).Gap(kit.Space(1)).Radius(kit.RadiusField).Background(p.Paper).Children(func() {
		ui.Text(c, w.role).FontSize(kit.TextCaption).TextColor(p.InkMuted).MaxLines(1)
		ui.Row(c).Gap(kit.Space(1)).AlignItems(ui.Center).MinWidth(0).Children(func() {
			ui.Link(c, w.name, w.url).FontSize(kit.TextBody).FontWeight(kit.WeightBold).TextColor(p.Ink).MaxLines(1).MinWidth(0)
			kit.Icon(c, assets.Opens, kit.TextCaption).TextColor(p.InkMuted).Cursor(ui.CursorPointer).OnClick(func() { c.OpenURL(w.url) })
		})
		ui.Row(c).Gap(kit.Space(3)).AlignItems(ui.Baseline).MinWidth(0).Children(func() {
			ui.Link(c, w.owner, "https://github.com/"+w.owner).FontSize(kit.TextCaption).TextColor(p.InkMuted).MaxLines(1).MinWidth(0).Grow(1)
			ui.Text(c, w.license).FontSize(kit.TextCaption).TextColor(p.InkMuted).NoWrap()
		})
	})
}

func shownLanguage() string {
	_, lang, _ := locales.Catalog.Message(i18n.Locale(), "tagline")
	return lang
}

type credit struct{ role, name, url, owner, license string }

func credits() []credit {
	return []credit{
		{locales.CreditTranslation(), "Index-Translate", core.CloudRepo, "bilibili", "Apache-2.0"},
		{locales.CreditLocalModels(), "llama.cpp", "https://github.com/ggml-org/llama.cpp", "ggml-org", "MIT"},
		{locales.CreditRecognition(), "sherpa-onnx", "https://github.com/k2-fsa/sherpa-onnx", "k2-fsa", "Apache-2.0"},
		{locales.CreditVoice(), "Silero VAD", "https://github.com/snakers4/silero-vad", "snakers4", "MIT"},
		{locales.CreditUI(), "MyGo", "https://github.com/egoist/mygo", "egoist", "MIT"},
		{locales.CreditIcons(), "Kubai Icons", "https://github.com/kubai087/kubai-icons", "kubai087", "MIT"},
		{locales.CreditIcons(), "Lucide", "https://github.com/lucide-icons/lucide", "lucide-icons", "ISC"},
	}
}
