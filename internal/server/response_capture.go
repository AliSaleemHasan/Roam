package server

import (
	"bytes"
	"net/http"
)

type responseCaptureWriter struct {
	dst         http.ResponseWriter
	maxBytes    int
	header      http.Header
	body        bytes.Buffer
	status      int
	wroteHeader bool
	overflowed  bool
}

func newResponseCaptureWriter() *responseCaptureWriter {
	return &responseCaptureWriter{
		header: make(http.Header),
	}
}

func newBoundedResponseCaptureWriter(dst http.ResponseWriter, maxBytes int) *responseCaptureWriter {
	return &responseCaptureWriter{
		dst:      dst,
		maxBytes: maxBytes,
		header:   make(http.Header),
	}
}

func (w *responseCaptureWriter) Header() http.Header {
	if w.overflowed && w.dst != nil {
		return w.dst.Header()
	}
	return w.header
}

func (w *responseCaptureWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.status = code
	w.wroteHeader = true
}

func (w *responseCaptureWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.overflowed {
		if w.dst != nil {
			return w.dst.Write(p)
		}
		return len(p), nil
	}
	if w.maxBytes > 0 && w.body.Len()+len(p) > w.maxBytes {
		w.overflowed = true
		if w.dst != nil {
			copyHeaders(w.dst.Header(), w.header)
			w.dst.WriteHeader(w.statusCode())
			if w.body.Len() > 0 {
				if _, err := w.dst.Write(w.body.Bytes()); err != nil {
					w.body.Reset()
					return 0, err
				}
				w.body.Reset()
			}
			return w.dst.Write(p)
		}
		w.body.Reset()
		return len(p), nil
	}
	return w.body.Write(p)
}

func (w *responseCaptureWriter) statusCode() int {
	if !w.wroteHeader {
		return http.StatusOK
	}
	return w.status
}

func (w *responseCaptureWriter) writeTo(dst http.ResponseWriter) {
	if w.overflowed {
		return
	}
	copyHeaders(dst.Header(), w.header)
	dst.WriteHeader(w.statusCode())
	if w.body.Len() > 0 {
		_, _ = dst.Write(w.body.Bytes())
	}
}

func copyHeaders(dst, src http.Header) {
	for k, vals := range src {
		dst.Del(k)
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
}
