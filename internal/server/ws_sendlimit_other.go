//go:build !linux && !darwin

package server

import "net"

func limitUnsent(*net.TCPConn) {}
