package main

import (
	"errors"
	"io"
	"strings"

	"rsc.io/qr"
)

func renderPairingQR(w io.Writer, pairURL string) error {
	if w == nil {
		return errors.New("qr: nil writer")
	}
	if pairURL == "" {
		return errors.New("qr: empty pairing url")
	}

	code, err := qr.Encode(pairURL, qr.M)
	if err != nil {
		return err
	}

	const quiet = 4
	side := code.Size + quiet*2
	rows := (side + 1) / 2
	var b strings.Builder
	b.Grow((side*3 + 1) * rows)
	for y := 0; y < side; y += 2 {
		for x := 0; x < side; x++ {
			top := code.Black(x-quiet, y-quiet)
			bottom := y+1 < side && code.Black(x-quiet, y+1-quiet)
			switch {
			case top && bottom:
				b.WriteRune('█')
			case top:
				b.WriteRune('▀')
			case bottom:
				b.WriteRune('▄')
			default:
				b.WriteByte(' ')
			}
		}
		b.WriteByte('\n')
	}
	_, err = io.WriteString(w, b.String())
	return err
}
