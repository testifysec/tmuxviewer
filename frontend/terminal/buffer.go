//go:build js && wasm

package terminal

import (
	"strings"
)

type Cell struct {
	Char       rune
	Foreground Color
	Background Color
	Attributes CellAttributes
}

type Color struct {
	R, G, B uint8
}

type CellAttributes uint8

const (
	AttrBold CellAttributes = 1 << iota
	AttrUnderline
	AttrReverse
	AttrBlink
)

type Buffer struct {
	Cells         [][]Cell
	Rows          int
	Cols          int
	CursorRow     int
	CursorCol     int
	CursorVisible bool
}

var (
	DefaultForeground = Color{R: 240, G: 240, B: 240}
	DefaultBackground = Color{R: 0, G: 0, B: 0}
)

func NewBuffer(cols, rows int) *Buffer {
	cells := make([][]Cell, rows)
	for i := range cells {
		cells[i] = make([]Cell, cols)
		for j := range cells[i] {
			cells[i][j] = Cell{
				Char:       ' ',
				Foreground: DefaultForeground,
				Background: DefaultBackground,
			}
		}
	}
	
	return &Buffer{
		Cells:         cells,
		Rows:          rows,
		Cols:          cols,
		CursorVisible: true,
	}
}

func (b *Buffer) Clear() {
	for i := 0; i < b.Rows; i++ {
		for j := 0; j < b.Cols; j++ {
			b.Cells[i][j] = Cell{
				Char:       ' ',
				Foreground: DefaultForeground,
				Background: DefaultBackground,
			}
		}
	}
	b.CursorRow = 0
	b.CursorCol = 0
}

func (b *Buffer) GetCell(row, col int) Cell {
	if row < 0 || row >= b.Rows || col < 0 || col >= b.Cols {
		return Cell{
			Char:       ' ',
			Foreground: DefaultForeground,
			Background: DefaultBackground,
		}
	}
	return b.Cells[row][col]
}

func (b *Buffer) SetCell(row, col int, cell Cell) {
	if row >= 0 && row < b.Rows && col >= 0 && col < b.Cols {
		b.Cells[row][col] = cell
	}
}

func (b *Buffer) SetLine(row int, line string) {
	if row < 0 || row >= b.Rows {
		return
	}
	
	parser := NewANSIParser()
	cells := parser.ParseLine(line)
	
	for i, cell := range cells {
		if i >= b.Cols {
			break
		}
		b.Cells[row][i] = cell
	}
	
	for i := len(cells); i < b.Cols; i++ {
		b.Cells[row][i] = Cell{
			Char:       ' ',
			Foreground: DefaultForeground,
			Background: DefaultBackground,
		}
	}
}

func (b *Buffer) CopyFrom(other *Buffer) {
	minRows := b.Rows
	if other.Rows < minRows {
		minRows = other.Rows
	}
	
	minCols := b.Cols
	if other.Cols < minCols {
		minCols = other.Cols
	}
	
	for i := 0; i < minRows; i++ {
		for j := 0; j < minCols; j++ {
			b.Cells[i][j] = other.Cells[i][j]
		}
	}
	
	b.CursorRow = other.CursorRow
	b.CursorCol = other.CursorCol
	b.CursorVisible = other.CursorVisible
}

type ANSIParser struct {
	currentFg    Color
	currentBg    Color
	currentAttrs CellAttributes
}

func NewANSIParser() *ANSIParser {
	return &ANSIParser{
		currentFg: DefaultForeground,
		currentBg: DefaultBackground,
	}
}

func (p *ANSIParser) ParseLine(line string) []Cell {
	var cells []Cell
	var i int
	
	for i < len(line) {
		if line[i] == '\x1b' && i+1 < len(line) && line[i+1] == '[' {
			end := strings.IndexByte(line[i+2:], 'm')
			if end != -1 {
				p.parseEscapeSequence(line[i+2 : i+2+end])
				i = i + 2 + end + 1
				continue
			}
		}
		
		if line[i] == '\t' {
			for j := 0; j < 8-(len(cells)%8); j++ {
				cells = append(cells, Cell{
					Char:       ' ',
					Foreground: p.currentFg,
					Background: p.currentBg,
					Attributes: p.currentAttrs,
				})
			}
		} else if line[i] >= 32 {
			cells = append(cells, Cell{
				Char:       rune(line[i]),
				Foreground: p.currentFg,
				Background: p.currentBg,
				Attributes: p.currentAttrs,
			})
		}
		i++
	}
	
	return cells
}

func (p *ANSIParser) parseEscapeSequence(seq string) {
	codes := strings.Split(seq, ";")
	for _, code := range codes {
		switch code {
		case "0":
			p.currentFg = DefaultForeground
			p.currentBg = DefaultBackground
			p.currentAttrs = 0
		case "1":
			p.currentAttrs |= AttrBold
		case "4":
			p.currentAttrs |= AttrUnderline
		case "7":
			p.currentAttrs |= AttrReverse
		case "30":
			p.currentFg = Color{R: 0, G: 0, B: 0}
		case "31":
			p.currentFg = Color{R: 205, G: 49, B: 49}
		case "32":
			p.currentFg = Color{R: 13, G: 188, B: 121}
		case "33":
			p.currentFg = Color{R: 229, G: 229, B: 16}
		case "34":
			p.currentFg = Color{R: 36, G: 114, B: 200}
		case "35":
			p.currentFg = Color{R: 188, G: 63, B: 188}
		case "36":
			p.currentFg = Color{R: 17, G: 168, B: 205}
		case "37":
			p.currentFg = Color{R: 229, G: 229, B: 229}
		case "39":
			p.currentFg = DefaultForeground
		case "40":
			p.currentBg = Color{R: 0, G: 0, B: 0}
		case "41":
			p.currentBg = Color{R: 205, G: 49, B: 49}
		case "42":
			p.currentBg = Color{R: 13, G: 188, B: 121}
		case "43":
			p.currentBg = Color{R: 229, G: 229, B: 16}
		case "44":
			p.currentBg = Color{R: 36, G: 114, B: 200}
		case "45":
			p.currentBg = Color{R: 188, G: 63, B: 188}
		case "46":
			p.currentBg = Color{R: 17, G: 168, B: 205}
		case "47":
			p.currentBg = Color{R: 229, G: 229, B: 229}
		case "49":
			p.currentBg = DefaultBackground
		}
	}
}