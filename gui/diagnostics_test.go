//go:build !cli

package gui

import "testing"

func TestRedact(t *testing.T) {
	got := redact(`C:\Users\baris\AppData x /home/alice/.config https://x.y/a?token=abc`)
	want := `C:\Users\<user>\AppData x /home/<user>/.config https://x.y/a?<redacted>`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}
