package text_test

import (
	"testing"

	"github.com/eduvhc/connectors/kit/text"
)

func TestCut(t *testing.T) {
	if got := text.Cut("  olá mundo  ", 3); got != "olá…" {
		t.Fatalf("Cut = %q", got)
	}
	if got := text.Cut("short", 10); got != "short" {
		t.Fatalf("Cut = %q", got)
	}
	if got, cut := text.CutBytes("ééé", 5); !cut || got != "é…" {
		t.Fatalf("CutBytes = %q %v", got, cut)
	}
}

func TestFromHTML(t *testing.T) {
	cases := map[string]string{
		"<p>Hello <b>world</b></p><p>Next<br/>line</p>": "Hello world\nNext\nline",
		"plain &amp; text": "plain & text",
		`<style>p{}</style><blockquote itemtype="http://schema.skype.com/Reply"><p>Bom dia</p></blockquote><p>ficou bem</p>`: "ficou bem",
		`<div>Yes</div><div class="gmail_quote">On Mon wrote: old</div>`:                                                     "Yes",
	}
	for input, want := range cases {
		if got := text.FromHTML(input); got != want {
			t.Fatalf("FromHTML(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestStripQuoted(t *testing.T) {
	input := "Sounds good.\n> earlier line\n\n\n\nThanks\nOn Mon, 1 Dec 2026 Ana <a@x.pt> wrote:\nold text"
	if got := text.StripQuoted(input); got != "Sounds good.\n\nThanks" {
		t.Fatalf("StripQuoted = %q", got)
	}
	if got := text.StripQuoted("Olá\nEm seg., 1/12/2026, Ana escreveu:\nantigo"); got != "Olá" {
		t.Fatalf("StripQuoted pt = %q", got)
	}
	if got := text.StripQuoted("Hi\n--\nEduardo"); got != "Hi" {
		t.Fatalf("StripQuoted signature = %q", got)
	}
}
