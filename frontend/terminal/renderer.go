//go:build js && wasm

package terminal

import (
	"fmt"
	"syscall/js"
)

type Renderer struct {
	canvas     js.Value
	ctx        js.Value
	width      int
	height     int
	cellWidth  float64
	cellHeight float64
	fontFamily string
	fontSize   int
	Buffer     *Buffer
}

func NewRenderer(canvas js.Value, width, height int) *Renderer {
	ctx := canvas.Call("getContext", "2d")
	
	r := &Renderer{
		canvas:     canvas,
		ctx:        ctx,
		width:      width,
		height:     height,
		fontFamily: "Monaco, Menlo, monospace",
		fontSize:   14,
		Buffer:     NewBuffer(80, 24),
	}
	
	r.setupCanvas()
	r.measureFont()
	
	return r
}

func (r *Renderer) setupCanvas() {
	dpr := js.Global().Get("window").Get("devicePixelRatio").Float()
	if dpr == 0 {
		dpr = 1
	}
	
	r.canvas.Set("width", int(float64(r.width)*dpr))
	r.canvas.Set("height", int(float64(r.height)*dpr))
	r.canvas.Get("style").Set("width", fmt.Sprintf("%dpx", r.width))
	r.canvas.Get("style").Set("height", fmt.Sprintf("%dpx", r.height))
	
	r.ctx.Call("scale", dpr, dpr)
	r.ctx.Set("imageSmoothingEnabled", false)
}

func (r *Renderer) measureFont() {
	r.ctx.Set("font", fmt.Sprintf("%dpx %s", r.fontSize, r.fontFamily))
	r.ctx.Set("textBaseline", "top")
	
	metrics := r.ctx.Call("measureText", "W")
	r.cellWidth = metrics.Get("width").Float()
	r.cellHeight = float64(r.fontSize) * 1.2
}

func (r *Renderer) Clear() {
	r.ctx.Set("fillStyle", "#000000")
	r.ctx.Call("fillRect", 0, 0, r.width, r.height)
}

func (r *Renderer) RenderBuffer() {
	r.Clear()
	
	cols := r.Buffer.Cols
	rows := r.Buffer.Rows
	
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			cell := r.Buffer.GetCell(row, col)
			if cell.Char != ' ' && cell.Char != 0 {
				r.renderCell(row, col, cell)
			}
		}
	}
	
	r.renderCursor()
}

func (r *Renderer) renderCell(row, col int, cell Cell) {
	x := float64(col) * r.cellWidth
	y := float64(row) * r.cellHeight
	
	if cell.Background.R != 0 || cell.Background.G != 0 || cell.Background.B != 0 {
		r.ctx.Set("fillStyle", fmt.Sprintf("rgb(%d,%d,%d)", 
			cell.Background.R, cell.Background.G, cell.Background.B))
		r.ctx.Call("fillRect", x, y, r.cellWidth, r.cellHeight)
	}
	
	if cell.Attributes&AttrReverse != 0 {
		r.ctx.Set("fillStyle", fmt.Sprintf("rgb(%d,%d,%d)", 
			cell.Background.R, cell.Background.G, cell.Background.B))
		r.ctx.Call("fillRect", x, y, r.cellWidth, r.cellHeight)
		r.ctx.Set("fillStyle", fmt.Sprintf("rgb(%d,%d,%d)", 
			cell.Foreground.R, cell.Foreground.G, cell.Foreground.B))
	} else {
		r.ctx.Set("fillStyle", fmt.Sprintf("rgb(%d,%d,%d)", 
			cell.Foreground.R, cell.Foreground.G, cell.Foreground.B))
	}
	
	font := fmt.Sprintf("%dpx %s", r.fontSize, r.fontFamily)
	if cell.Attributes&AttrBold != 0 {
		font = fmt.Sprintf("bold %s", font)
	}
	r.ctx.Set("font", font)
	
	r.ctx.Call("fillText", string(cell.Char), x, y)
	
	if cell.Attributes&AttrUnderline != 0 {
		r.ctx.Call("beginPath")
		r.ctx.Call("moveTo", x, y+r.cellHeight-2)
		r.ctx.Call("lineTo", x+r.cellWidth, y+r.cellHeight-2)
		r.ctx.Set("strokeStyle", r.ctx.Get("fillStyle"))
		r.ctx.Call("stroke")
	}
}

func (r *Renderer) renderCursor() {
	if !r.Buffer.CursorVisible {
		return
	}
	
	x := float64(r.Buffer.CursorCol) * r.cellWidth
	y := float64(r.Buffer.CursorRow) * r.cellHeight
	
	r.ctx.Set("fillStyle", "rgba(255, 255, 255, 0.7)")
	r.ctx.Call("fillRect", x, y, r.cellWidth, r.cellHeight)
}

func (r *Renderer) UpdateContent(lines []string, cursorRow, cursorCol int) {
	r.Buffer.Clear()
	
	for i, line := range lines {
		if i >= r.Buffer.Rows {
			break
		}
		r.Buffer.SetLine(i, line)
	}
	
	r.Buffer.CursorRow = cursorRow
	r.Buffer.CursorCol = cursorCol
	r.Buffer.CursorVisible = true
	
	r.RenderBuffer()
}

func (r *Renderer) Resize(width, height int) {
	r.width = width
	r.height = height
	r.setupCanvas()
	
	cols := int(float64(width) / r.cellWidth)
	rows := int(float64(height) / r.cellHeight)
	
	newBuffer := NewBuffer(cols, rows)
	newBuffer.CopyFrom(r.Buffer)
	r.Buffer = newBuffer
	
	r.RenderBuffer()
}