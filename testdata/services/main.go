// Command services calls each service whose backend code links only when an app asks for it: linked_test.go checks that each backend links it then, and that testdata/minimal links none of it.
package main

import (
	"context"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

type allowAll struct{}

func (allowAll) Allows(core.AccessRequest) bool { return true }
func (allowAll) WebHosts() []string             { return nil }

func main() {
	go core.DecodeImage(context.Background(), []byte{0x89, 'P', 'N', 'G'}, core.DecodeImageOptions{})
	go core.ExtractVideoFrame(context.Background(), "clip.mp4", core.VideoFrameOptions{})
	nsgo.Run(func(cx *core.Scope) core.Node {
		cx.AuthSession(func(redirect string) string { return "https://example.test/?r=" + redirect }, core.AuthSessionOptions{}, nil)
		cx.SetClipboardImage([]byte{0x89, 'P', 'N', 'G'})
		cx.RequestPermission(core.PermissionCamera, func(core.PermissionStatus) {})
		cx.TakePhoto(core.PhotoOptions{}, nil)
		cx.ScanCode(core.ScanOptions{}, nil)
		cx.ImageSize(core.ImageSource{URI: "asset:icon.png"}, func(core.Size, error) {})
		cx.LoadSound(core.AudioSource{URI: "asset:tap.wav"}, func(*core.Sound, error) {})
		cx.StartSpeech(core.SpeechOptions{})
		cx.WatchMotion(core.MotionOptions{}, func(core.MotionSample) {}, nil)
		cx.SetApplicationMenu([]core.MenuItem{{Label: "Open", Icon: core.MenuIcon{Data: []byte{0x89, 'P', 'N', 'G'}}}})
		cx.NewTray(core.TrayOptions{Title: "Tray"})
		cx.ProvideAccess(allowAll{})
		cx.Restart()
		return core.Image{Source: core.ImageSource{URI: "asset:icon.png"}}
	})
}
