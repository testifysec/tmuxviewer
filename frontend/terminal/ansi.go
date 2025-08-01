//go:build js && wasm

package terminal

import (
	"regexp"
	"strconv"
	"strings"
)

// ANSI color codes
const (
	AnsiReset = 0
	AnsiBold = 1
	AnsiDim = 2
	AnsiItalic = 3
	AnsiUnderline = 4
	AnsiBlink = 5
	AnsiReverse = 7
	AnsiHidden = 8
	AnsiStrikethrough = 9
	
	// Foreground colors 30-37, 90-97
	AnsiFgBlack = 30
	AnsiFgRed = 31
	AnsiFgGreen = 32
	AnsiFgYellow = 33
	AnsiFgBlue = 34
	AnsiFgMagenta = 35
	AnsiFgCyan = 36
	AnsiFgWhite = 37
	AnsiFgDefault = 39
	
	// Bright foreground colors
	AnsiFgBrightBlack = 90
	AnsiFgBrightRed = 91
	AnsiFgBrightGreen = 92
	AnsiFgBrightYellow = 93
	AnsiFgBrightBlue = 94
	AnsiFgBrightMagenta = 95
	AnsiFgBrightCyan = 96
	AnsiFgBrightWhite = 97
	
	// Background colors 40-47, 100-107
	AnsiBgBlack = 40
	AnsiBgRed = 41
	AnsiBgGreen = 42
	AnsiBgYellow = 43
	AnsiBgBlue = 44
	AnsiBgMagenta = 45
	AnsiBgCyan = 46
	AnsiBgWhite = 47
	AnsiBgDefault = 49
	
	// Bright background colors
	AnsiBgBrightBlack = 100
	AnsiBgBrightRed = 101
	AnsiBgBrightGreen = 102
	AnsiBgBrightYellow = 103
	AnsiBgBrightBlue = 104
	AnsiBgBrightMagenta = 105
	AnsiBgBrightCyan = 106
	AnsiBgBrightWhite = 107
)

// AnsiParser handles parsing of ANSI escape sequences
type AnsiParser struct {
	// Current text attributes
	Bold          bool
	Dim           bool
	Italic        bool
	Underline     bool
	Blink         bool
	Reverse       bool
	Hidden        bool
	Strikethrough bool
	
	// Current colors
	FgColor Color
	BgColor Color
	
	// Default colors
	DefaultFg Color
	DefaultBg Color
}

// NewAnsiParser creates a new ANSI parser with default colors
func NewAnsiParser() *AnsiParser {
	return &AnsiParser{
		FgColor: Color{R: 240, G: 240, B: 240}, // Light gray default
		BgColor: Color{R: 0, G: 0, B: 0},       // Black background
		DefaultFg: Color{R: 240, G: 240, B: 240},
		DefaultBg: Color{R: 0, G: 0, B: 0},
	}
}

// ParseLine parses a line with ANSI escape sequences and returns styled segments
func (p *AnsiParser) ParseLine(line string) []StyledSegment {
	segments := []StyledSegment{}
	
	// Regular expression to match ANSI escape sequences
	ansiRegex := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	
	lastIndex := 0
	matches := ansiRegex.FindAllStringIndex(line, -1)
	
	for _, match := range matches {
		// Add text before the escape sequence
		if match[0] > lastIndex {
			text := line[lastIndex:match[0]]
			if text != "" {
				segments = append(segments, StyledSegment{
					Text:       text,
					Foreground: p.FgColor,
					Background: p.BgColor,
					Bold:       p.Bold,
					Underline:  p.Underline,
					Reverse:    p.Reverse,
				})
			}
		}
		
		// Parse the escape sequence
		escapeSeq := line[match[0]:match[1]]
		p.parseEscapeSequence(escapeSeq)
		lastIndex = match[1]
	}
	
	// Add remaining text
	if lastIndex < len(line) {
		text := line[lastIndex:]
		if text != "" {
			segments = append(segments, StyledSegment{
				Text:       text,
				Foreground: p.FgColor,
				Background: p.BgColor,
				Bold:       p.Bold,
				Underline:  p.Underline,
				Reverse:    p.Reverse,
			})
		}
	}
	
	return segments
}

// parseEscapeSequence parses a single ANSI escape sequence
func (p *AnsiParser) parseEscapeSequence(seq string) {
	// Extract the parameter string (between \x1b[ and m)
	if len(seq) < 3 {
		return
	}
	paramStr := seq[2 : len(seq)-1]
	
	// Split parameters by semicolon
	params := strings.Split(paramStr, ";")
	
	for i := 0; i < len(params); i++ {
		param, err := strconv.Atoi(params[i])
		if err != nil {
			continue
		}
		
		switch param {
		case AnsiReset:
			p.reset()
		case AnsiBold:
			p.Bold = true
		case AnsiDim:
			p.Dim = true
		case AnsiItalic:
			p.Italic = true
		case AnsiUnderline:
			p.Underline = true
		case AnsiBlink:
			p.Blink = true
		case AnsiReverse:
			p.Reverse = true
		case AnsiHidden:
			p.Hidden = true
		case AnsiStrikethrough:
			p.Strikethrough = true
			
		// Normal foreground colors
		case AnsiFgBlack:
			p.FgColor = Color{R: 0, G: 0, B: 0}
		case AnsiFgRed:
			p.FgColor = Color{R: 205, G: 49, B: 49}
		case AnsiFgGreen:
			p.FgColor = Color{R: 13, G: 188, B: 121}
		case AnsiFgYellow:
			p.FgColor = Color{R: 229, G: 229, B: 16}
		case AnsiFgBlue:
			p.FgColor = Color{R: 36, G: 114, B: 200}
		case AnsiFgMagenta:
			p.FgColor = Color{R: 188, G: 63, B: 188}
		case AnsiFgCyan:
			p.FgColor = Color{R: 17, G: 168, B: 205}
		case AnsiFgWhite:
			p.FgColor = Color{R: 229, G: 229, B: 229}
		case AnsiFgDefault:
			p.FgColor = p.DefaultFg
			
		// Bright foreground colors
		case AnsiFgBrightBlack:
			p.FgColor = Color{R: 102, G: 102, B: 102}
		case AnsiFgBrightRed:
			p.FgColor = Color{R: 241, G: 76, B: 76}
		case AnsiFgBrightGreen:
			p.FgColor = Color{R: 35, G: 209, B: 139}
		case AnsiFgBrightYellow:
			p.FgColor = Color{R: 245, G: 245, B: 67}
		case AnsiFgBrightBlue:
			p.FgColor = Color{R: 59, G: 142, B: 234}
		case AnsiFgBrightMagenta:
			p.FgColor = Color{R: 214, G: 112, B: 214}
		case AnsiFgBrightCyan:
			p.FgColor = Color{R: 41, G: 184, B: 219}
		case AnsiFgBrightWhite:
			p.FgColor = Color{R: 255, G: 255, B: 255}
			
		// Normal background colors
		case AnsiBgBlack:
			p.BgColor = Color{R: 0, G: 0, B: 0}
		case AnsiBgRed:
			p.BgColor = Color{R: 205, G: 49, B: 49}
		case AnsiBgGreen:
			p.BgColor = Color{R: 13, G: 188, B: 121}
		case AnsiBgYellow:
			p.BgColor = Color{R: 229, G: 229, B: 16}
		case AnsiBgBlue:
			p.BgColor = Color{R: 36, G: 114, B: 200}
		case AnsiBgMagenta:
			p.BgColor = Color{R: 188, G: 63, B: 188}
		case AnsiBgCyan:
			p.BgColor = Color{R: 17, G: 168, B: 205}
		case AnsiBgWhite:
			p.BgColor = Color{R: 229, G: 229, B: 229}
		case AnsiBgDefault:
			p.BgColor = p.DefaultBg
			
		// Bright background colors
		case AnsiBgBrightBlack:
			p.BgColor = Color{R: 102, G: 102, B: 102}
		case AnsiBgBrightRed:
			p.BgColor = Color{R: 241, G: 76, B: 76}
		case AnsiBgBrightGreen:
			p.BgColor = Color{R: 35, G: 209, B: 139}
		case AnsiBgBrightYellow:
			p.BgColor = Color{R: 245, G: 245, B: 67}
		case AnsiBgBrightBlue:
			p.BgColor = Color{R: 59, G: 142, B: 234}
		case AnsiBgBrightMagenta:
			p.BgColor = Color{R: 214, G: 112, B: 214}
		case AnsiBgBrightCyan:
			p.BgColor = Color{R: 41, G: 184, B: 219}
		case AnsiBgBrightWhite:
			p.BgColor = Color{R: 255, G: 255, B: 255}
			
		// 256 color support
		case 38: // Foreground 256 color
			if i+2 < len(params) && params[i+1] == "5" {
				if colorIndex, err := strconv.Atoi(params[i+2]); err == nil {
					p.FgColor = get256Color(colorIndex)
					i += 2
				}
			}
		case 48: // Background 256 color
			if i+2 < len(params) && params[i+1] == "5" {
				if colorIndex, err := strconv.Atoi(params[i+2]); err == nil {
					p.BgColor = get256Color(colorIndex)
					i += 2
				}
			}
		}
	}
}

// reset resets all attributes to default
func (p *AnsiParser) reset() {
	p.Bold = false
	p.Dim = false
	p.Italic = false
	p.Underline = false
	p.Blink = false
	p.Reverse = false
	p.Hidden = false
	p.Strikethrough = false
	p.FgColor = p.DefaultFg
	p.BgColor = p.DefaultBg
}

// StyledSegment represents a text segment with styling
type StyledSegment struct {
	Text       string
	Foreground Color
	Background Color
	Bold       bool
	Underline  bool
	Reverse    bool
}

// get256Color returns the color for a 256-color palette index
func get256Color(index int) Color {
	// Standard colors (0-15)
	if index < 16 {
		standardColors := []Color{
			{0, 0, 0},       // Black
			{205, 49, 49},   // Red
			{13, 188, 121},  // Green
			{229, 229, 16},  // Yellow
			{36, 114, 200},  // Blue
			{188, 63, 188},  // Magenta
			{17, 168, 205},  // Cyan
			{229, 229, 229}, // White
			{102, 102, 102}, // Bright Black
			{241, 76, 76},   // Bright Red
			{35, 209, 139},  // Bright Green
			{245, 245, 67},  // Bright Yellow
			{59, 142, 234},  // Bright Blue
			{214, 112, 214}, // Bright Magenta
			{41, 184, 219},  // Bright Cyan
			{255, 255, 255}, // Bright White
		}
		if index < len(standardColors) {
			return standardColors[index]
		}
	}
	
	// 216 color cube (16-231)
	if index >= 16 && index <= 231 {
		index -= 16
		r := (index / 36) * 51
		g := ((index % 36) / 6) * 51
		b := (index % 6) * 51
		return Color{uint8(r), uint8(g), uint8(b)}
	}
	
	// Grayscale (232-255)
	if index >= 232 && index <= 255 {
		gray := 8 + (index-232)*10
		return Color{uint8(gray), uint8(gray), uint8(gray)}
	}
	
	// Default to white
	return Color{255, 255, 255}
}