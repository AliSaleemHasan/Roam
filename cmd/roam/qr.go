package main

import (
	"errors"
	"io"
)

var errQRNotImplemented = errors.New("qr: not implemented")

func renderPairingQR(w io.Writer, pairURL string) error {
	if w == nil || pairURL == "" {
		return errQRNotImplemented
	}
	return errQRNotImplemented
}
