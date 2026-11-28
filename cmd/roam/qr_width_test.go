package main

import (
	"strings"
	"testing"

	"rsc.io/qr"
)

func TestRenderPairingQRHalfBlocksFitEightyColumns(t *testing.T) {
	const prefix = "https://roam.example.ts.net/pair/"
	payload := prefix + strings.Repeat("A", 81-len(prefix))
	if len(payload) != 81 {
		t.Fatalf("payload bytes = %d, want 81", len(payload))
	}

	var buf strings.Builder
	if err := renderPairingQR(&buf, payload); err != nil {
		t.Fatalf("renderPairingQR: %v", err)
	}
	art := buf.String()
	if !strings.HasSuffix(art, "\n") {
		t.Fatal("renderPairingQR did not end with a newline")
	}
	lines := strings.Split(strings.TrimSuffix(art, "\n"), "\n")
	for i, line := range lines {
		columns := len([]rune(line))
		if columns > 80 {
			t.Fatalf("qr line %d is %d columns, want at most 80", i, columns)
		}
	}

	code, err := qr.Encode(payload, qr.M)
	if err != nil {
		t.Fatalf("qr.Encode: %v", err)
	}
	const quiet = 4
	side := code.Size + quiet*2
	wantRows := (side + 1) / 2
	if len(lines) != wantRows {
		t.Fatalf("qr rows = %d, want %d for a %d-module symbol with quiet zone %d", len(lines), wantRows, code.Size, quiet)
	}
	for y, line := range lines {
		runes := []rune(line)
		if len(runes) != side {
			t.Fatalf("qr line %d is %d columns, want %d (one column per module, quiet zone %d)", y, len(runes), side, quiet)
		}
		topY := y * 2
		botY := topY + 1
		for x, glyph := range runes {
			top := code.Black(x-quiet, topY-quiet)
			bottom := botY < side && code.Black(x-quiet, botY-quiet)
			var want rune
			switch {
			case top && bottom:
				want = '█' // U+2588
			case top:
				want = '▀' // U+2580
			case bottom:
				want = '▄' // U+2584
			default:
				want = ' '
			}
			if glyph != want {
				t.Fatalf("qr cell row %d col %d = %q, want %q", y, x, string(glyph), string(want))
			}
		}
	}
}
