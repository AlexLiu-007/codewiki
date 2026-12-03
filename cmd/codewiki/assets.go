package main

import (
	_ "embed"
	"net/http"
)

//go:embed assets/mermaid.min.js
var mermaidJS []byte

func (s *docServer) handleMermaid(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(mermaidJS)
}
