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
	var b strings.Builder
	b.Grow((side*2 + 1) * side)
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			if code.Black(x-quiet, y-quiet) {
				b.WriteString("██")
			} else {
				b.WriteString("  ")
			}
		}
		b.WriteByte('\n')
	}
	_, err = io.WriteString(w, b.String())
	return err
}
