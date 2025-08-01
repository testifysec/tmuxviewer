//go:build js && wasm

package main

import (
	"tmuxviewer/frontend/terminal"
)

type Renderer struct {
	terminals map[string]*terminal.Renderer
}

func NewRenderer() *Renderer {
	return &Renderer{
		terminals: make(map[string]*terminal.Renderer),
	}
}