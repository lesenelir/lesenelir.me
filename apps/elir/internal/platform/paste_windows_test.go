package platform

import (
	"errors"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

func TestPasteStopsBeforeInjectionWhenClipboardFails(t *testing.T) {
	read, write, press := readClipboard, writeClipboard, injectControl
	t.Cleanup(func() { readClipboard, writeClipboard, injectControl = read, write, press })
	failure := errors.New("clipboard locked")
	for _, failRead := range []bool{true, false} {
		writes, presses := 0, 0
		readClipboard = func(...transfer.Format) (transfer.Data, error) {
			if failRead {
				return transfer.Data{}, failure
			}
			return transfer.TextData("previous clipboard"), nil
		}
		writeClipboard = func(transfer.Data, ...mygo.ClipboardOptions) error { writes++; return failure }
		injectControl = func(uint16) error { presses++; return nil }
		if err := (Paster{}).Paste("result"); !errors.Is(err, failure) {
			t.Fatalf("error %v", err)
		}
		if presses != 0 || failRead && writes != 0 {
			t.Fatalf("writes=%d presses=%d after clipboard failure", writes, presses)
		}
	}
}

func TestTemporaryPasteOptsOutOfWindowsHistory(t *testing.T) {
	read, write, press := readClipboard, writeClipboard, injectControl
	t.Cleanup(func() { readClipboard, writeClipboard, injectControl = read, write, press })
	readClipboard = func(...transfer.Format) (transfer.Data, error) { return transfer.Data{}, nil }
	var written transfer.Data
	writeClipboard = func(data transfer.Data, _ ...mygo.ClipboardOptions) error { written = data; return nil }
	// Stop before scheduling restoration, without injecting real input.
	injectControl = func(uint16) error { return ErrNotTrusted }
	if err := (Paster{}).Paste("private transcript"); !errors.Is(err, ErrNotTrusted) {
		t.Fatal(err)
	}
	items := written.Items()
	if len(items) != 1 {
		t.Fatal("no clipboard item")
	}
	text, err := items[0].Read(transfer.Text)
	if err != nil || string(text) != "private transcript" {
		t.Fatal("missing paste text")
	}
	marker, err := items[0].Read("ExcludeClipboardContentFromMonitorProcessing")
	if err != nil || len(marker) == 0 {
		t.Fatal("temporary text can enter Windows clipboard history")
	}
}

func TestPastePutsClipboardBack(t *testing.T) {
	read, readText, write, clear := readClipboard, readClipboardText, writeClipboard, clearClipboard
	press, after := injectControl, afterPaste
	t.Cleanup(func() {
		readClipboard, readClipboardText, writeClipboard, clearClipboard = read, readText, write, clear
		injectControl, afterPaste = press, after
	})
	injectControl = func(uint16) error { return nil }
	for _, tc := range []struct {
		name     string
		saved    transfer.Data
		readBack string // what the clipboard holds as the restore runs
		restored bool
		cleared  bool
	}{
		{"CRLF read back as LF", transfer.TextData("previous"), "one\ntwo", true, false},
		{"nothing to put back", transfer.Data{}, "one\ntwo", false, true},
		{"copied meanwhile", transfer.TextData("previous"), "copied by the user", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var writes []string
			var restore func()
			cleared := false
			readClipboard = func(...transfer.Format) (transfer.Data, error) { return tc.saved, nil }
			readClipboardText = func() string { return tc.readBack }
			writeClipboard = func(data transfer.Data, _ ...mygo.ClipboardOptions) error {
				text, err := data.Items()[0].Read(transfer.Text)
				writes = append(writes, string(text))
				return err
			}
			clearClipboard = func() { cleared = true }
			afterPaste = func(f func()) { restore = f }

			if err := (Paster{}).Paste("one\r\ntwo"); err != nil {
				t.Fatal(err)
			}
			if restore == nil || len(writes) != 1 || writes[0] != "one\r\ntwo" {
				t.Fatalf("pasted %q, restore scheduled: %v", writes, restore != nil)
			}
			restore()
			if restored := len(writes) == 2 && writes[1] == "previous"; restored != tc.restored || cleared != tc.cleared {
				t.Fatalf("wrote %q, cleared %v", writes, cleared)
			}
			if !tc.restored && len(writes) != 1 {
				t.Fatalf("wrote %q", writes)
			}
		})
	}
}
