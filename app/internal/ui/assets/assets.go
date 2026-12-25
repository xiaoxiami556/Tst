package assets

import (
	"bytes"
	"embed"
	"image/png"

	"github.com/egoist/mygo/ui"
	"github.com/kubai087/kubai-icons/packages/mygo/kubai"
	"github.com/kubai087/kubai-icons/packages/mygo/line"
)

//go:embed samples/*.png
var samples embed.FS

func SamplePicture(lang string) []byte {
	b, _ := samples.ReadFile("samples/dialogue-" + lang + ".png")
	return b
}

var (
	//go:embed icon.png
	AppIconPNG []byte
	AppIcon, _ = ui.DecodeBitmap(AppIconPNG)
	//go:embed sticker.png
	stickerPNG []byte
	Sticker, _ = ui.DecodeBitmap(stickerPNG)
	//go:embed sticker-asleep.png
	stickerAsleepPNG []byte
	StickerAsleep, _ = ui.DecodeBitmap(stickerAsleepPNG)
	StickerAspect    = aspect(stickerPNG)

	//go:embed tray-idle.png
	TrayIdle []byte
	//go:embed tray-on.png
	TrayOn []byte

	Lock, Settings    = lined(line.Lock()), lined(line.Settings())
	Pause, Play, Swap = lined(line.Pause()), lined(line.Play()), lined(line.ArrowLeftRight())

	Sound, Waves, Pointer = lined(line.Volume2()), layer(lined(line.AudioLines()), kubai.AudioLines()), lined(line.Cursor())
	Cloud, Captions, Stop = layer(lined(line.Cloud()), kubai.Cloud()), layer(lined(line.ClosedCaption()), kubai.Subtitles()), lined(line.Square())
	Keyboard              = lined(line.Keyboard())

	Plus, Arrow, Trash, Reset = lined(line.Plus()), lined(line.ArrowRight()), lined(line.Trash()), lined(line.RotateCcw())
	Sparkles, Check, Download = lined(line.Sparkles()), lined(line.Check()), lined(line.Download())
	Sliders, Pencil, More     = layer(lined(line.Sliders()), kubai.Sliders()), lined(line.Pencil()), lined(line.MoreHorizontal())
	Folder                    = lined(line.FolderOpen())

	Home, Languages, Book = layer(lined(line.Home()), kubai.Home()), layer(lined(line.Languages()), kubai.Languages()), layer(lined(line.Book()), kubai.Book())
	History, Info, Chart  = layer(lined(line.History()), kubai.History()), layer(lined(line.Info()), kubai.Info()), layer(lined(line.ChartBar()), kubai.ChartBar())
	Mail                  = layer(lined(line.MailOpen()), kubai.MailOpen())
	Chat                  = layer(lined(line.MessageCircle()), kubai.MessageCircle())

	Chevron, Move, Minus = lined(line.ChevronDown()), lined(line.Move()), lined(line.Minus())
	Zap                  = lined(line.Zap())
	Scan, Unlock, Quit   = lined(line.ScanText()), lined(line.LockOpen()), lined(line.Power())
	Close                = lined(line.X())
	Meeting, ArrowDown   = lined(line.AlignLeft()), lined(line.ArrowDown())
	Pin, TextSize        = lined(line.Pin()), lined(line.CaseSensitive())
	Locate               = lined(line.LocateFixed())

	Picture, Copy, NoPicture = lined(line.Image()), lined(line.Copy()), lined(line.ImageOff())
	ZoomIn                   = lined(line.ZoomIn())
	External, Opens          = lined(line.ArrowUpRight()), lined(line.ExternalLink())

	//go:embed icons/github.svg
	gitHubSVG     []byte
	Globe, GitHub = lined(line.Globe()), ui.MustParseSVG(gitHubSVG)

	Tray, _      = ui.DecodeBitmap(TrayIdle)
	TrayAwake, _ = ui.DecodeBitmap(TrayOn)
)

var moving = map[*ui.SVG]*line.Icon{}

func lined(ic *line.Icon) *ui.SVG {
	s := ic.SVG(line.Options{}, false)
	moving[s] = ic
	return s
}

func Moving(s *ui.SVG) *line.Icon {
	return moving[s]
}

var layered = map[*ui.SVG]*kubai.Icon{}

func layer(s *ui.SVG, ic *kubai.Icon) *ui.SVG {
	layered[s] = ic
	return s
}

func Layered(s *ui.SVG) *kubai.Icon {
	return layered[s]
}

func aspect(b []byte) float32 {
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Height == 0 {
		return 1
	}
	return float32(cfg.Width) / float32(cfg.Height)
}
