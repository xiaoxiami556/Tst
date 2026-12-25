package shared

import "tomoru/internal/prefs"

type Nav interface {
	OpenPanel()
	ClosePanel()
	ShowSettings()
	ShowSettingsPage(page Page)
	ShowGuide()
	FinishGuide()
	TranslateImage()
	RecognizeImage()
	GuideAccessibility()
	StartAdjust()
	SetLocked(locked bool)
	SetHideFromCapture(hide bool)
	SetShortcut(acc string) error
	SetImageShortcut(acc string) error
	SetEmailShortcut(acc string) error
	SetOCRShortcut(acc string) error
	SetCasualShortcut(acc string) error
	Focus()
	SetAppearance(appearance prefs.Appearance)
}

type Page string

const (
	PageHome      Page = "home"
	PageSubtitles Page = "subtitles"
	PageEngines   Page = "engines"
	PageScenes    Page = "scenes"
	PageHistory   Page = "history"
	PageStats     Page = "stats"
	PageEmail     Page = "email"
	PageCasual    Page = "casual"
	PageGeneral   Page = "general"
	PageAbout     Page = "about"
)
