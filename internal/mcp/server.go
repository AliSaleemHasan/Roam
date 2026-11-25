package mcp

import (
	"context"
	"errors"
	"io"
)

type Server struct {
	registry *ToolRegistry
}

func NewServer(registry *ToolRegistry) *Server {
	return &Server{registry: registry}
}

func (s *Server) ServeStdio(ctx context.Context, r io.Reader, w io.Writer) error {
	return errors.New("not implemented")
}

func (s *Server) ServeUnix(ctx context.Context, socketPath string) error {
	return errors.New("not implemented")
}
