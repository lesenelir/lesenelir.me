package platform

import (
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

type Paster struct{}

// Replaced in tests.
var (
	readClipboard     = mygo.Clipboard.Read
	readClipboardText = mygo.Clipboard.ReadText
	writeClipboard    = mygo.Clipboard.Write
	clearClipboard    = mygo.Clipboard.Clear
	injectControl     = pressControl
	afterPaste        = func(restore func()) { time.AfterFunc(500*time.Millisecond, restore) }
)

func (Paster) Paste(text string) error {
	saved, err := readClipboard()
	if err != nil {
		return err
	}
	keep := len(saved.Items()) > 0
	// This temporary transport must not become a Windows history/cloud entry.
	data := transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.Text, []byte(text)),
		transfer.Bytes("ExcludeClipboardContentFromMonitorProcessing", []byte{0}),
	))
	if err := writeClipboard(data); err != nil {
		return err
	}
	if err := injectControl('V'); err != nil {
		return err
	}
	afterPaste(func() {
		// ReadText gives LF line endings, whatever was written.
		if readClipboardText() != strings.ReplaceAll(text, "\r\n", "\n") {
			return
		}
		if keep {
			_ = writeClipboard(saved)
		} else {
			clearClipboard()
		}
	})
	return nil
}

func CopySelection() error { return pressControl('C') }

type MicStatus int

const (
	MicNotDetermined MicStatus = iota
	MicRestricted
	MicDenied
	MicAuthorized
)

// Windows desktop apps have no per-app Accessibility/Screen Recording grant.
func AccessibilityTrusted(bool) bool { return true }
func ScreenCaptureAllowed() bool     { return true }
func RequestScreenCapture() bool     { return true }
func OpenAccessibilitySettings()     { _ = mygo.Shell.OpenExternal("ms-settings:easeofaccess-keyboard") }
func OpenScreenRecordingSettings()   { _ = mygo.Shell.OpenExternal("ms-settings:privacy-screenshots") }
func OpenMicrophoneSettings()        { _ = mygo.Shell.OpenExternal("ms-settings:privacy-microphone") }
func OpenKeyboardSettings()          { OpenAccessibilitySettings() }

// Permission is established by opening the capture device, not a fabricated
// macOS authorization result. The recorder publishes a denied result on failure.
func Microphone() MicStatus { return MicStatus(microphoneStatus.Load()) }
