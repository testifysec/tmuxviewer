//go:build js && wasm

package terminal

import (
	"strings"
	"syscall/js"
)

type DOMRenderer struct {
	container  js.Value
	doc        js.Value
	lines      []js.Value
	buffer     *Buffer
	styleSheet js.Value
}

func NewDOMRenderer(container js.Value) *DOMRenderer {
	doc := js.Global().Get("document")
	
	r := &DOMRenderer{
		container: container,
		doc:       doc,
		buffer:    NewBuffer(80, 24),
		lines:     make([]js.Value, 24),
	}
	
	r.setupStyles()
	r.setupContainer()
	
	return r
}

func (r *DOMRenderer) setupStyles() {
	// Create a style element if not already present
	existingStyle := r.doc.Call("getElementById", "terminal-styles")
	if !existingStyle.IsNull() {
		return
	}
	
	style := r.doc.Call("createElement", "style")
	style.Set("id", "terminal-styles")
	style.Set("textContent", `
		.terminal-container {
			background: #000;
			color: #f0f0f0;
			font-family: 'Monaco', 'Menlo', 'Ubuntu Mono', monospace;
			font-size: 14px;
			line-height: 1.2;
			padding: 10px;
			overflow: auto;
			height: 100%;
			white-space: pre;
			cursor: text;
			user-select: text;
			-webkit-user-select: text;
			-moz-user-select: text;
			-ms-user-select: text;
		}
		
		.terminal-line {
			min-height: 1.2em;
			white-space: pre-wrap;
			word-wrap: break-word;
			word-break: break-all;
		}
		
		.terminal-line:empty::after {
			content: '\00a0';
		}
		
		/* ANSI color classes */
		.fg-black { color: #000000; }
		.fg-red { color: #cd3131; }
		.fg-green { color: #0dbc79; }
		.fg-yellow { color: #e5e510; }
		.fg-blue { color: #2472c8; }
		.fg-magenta { color: #bc3fbc; }
		.fg-cyan { color: #11a8cd; }
		.fg-white { color: #e5e5e5; }
		
		.fg-bright-black { color: #666666; }
		.fg-bright-red { color: #f14c4c; }
		.fg-bright-green { color: #23d18b; }
		.fg-bright-yellow { color: #f5f543; }
		.fg-bright-blue { color: #3b8eea; }
		.fg-bright-magenta { color: #d670d6; }
		.fg-bright-cyan { color: #29b8db; }
		.fg-bright-white { color: #ffffff; }
		
		.bg-black { background-color: #000000; }
		.bg-red { background-color: #cd3131; }
		.bg-green { background-color: #0dbc79; }
		.bg-yellow { background-color: #e5e510; }
		.bg-blue { background-color: #2472c8; }
		.bg-magenta { background-color: #bc3fbc; }
		.bg-cyan { background-color: #11a8cd; }
		.bg-white { background-color: #e5e5e5; }
		
		.bg-bright-black { background-color: #666666; }
		.bg-bright-red { background-color: #f14c4c; }
		.bg-bright-green { background-color: #23d18b; }
		.bg-bright-yellow { background-color: #f5f543; }
		.bg-bright-blue { background-color: #3b8eea; }
		.bg-bright-magenta { background-color: #d670d6; }
		.bg-bright-cyan { background-color: #29b8db; }
		.bg-bright-white { background-color: #ffffff; }
		
		.bold { font-weight: bold; }
		.dim { opacity: 0.7; }
		.italic { font-style: italic; }
		.underline { text-decoration: underline; }
		.blink { animation: blink 1s linear infinite; }
		.reverse { 
			background-color: #f0f0f0;
			color: #000000;
		}
		.hidden { visibility: hidden; }
		.strikethrough { text-decoration: line-through; }
		
		@keyframes blink {
			0% { opacity: 1; }
			50% { opacity: 0; }
			100% { opacity: 1; }
		}
	`)
	
	r.doc.Get("head").Call("appendChild", style)
}

func (r *DOMRenderer) setupContainer() {
	r.container.Set("className", "terminal-container")
	r.container.Set("tabIndex", "0")
	
	// Create initial lines
	for i := 0; i < len(r.lines); i++ {
		line := r.doc.Call("createElement", "div")
		line.Set("className", "terminal-line")
		r.container.Call("appendChild", line)
		r.lines[i] = line
	}
}

func (r *DOMRenderer) Clear() {
	for _, line := range r.lines {
		if !line.IsNull() && !line.IsUndefined() {
			line.Set("innerHTML", "")
		}
	}
}

func (r *DOMRenderer) UpdateContent(lines []string, cursorRow, cursorCol int) {
	r.UpdateContentWithScrollLock(lines, cursorRow, cursorCol, false)
}

func (r *DOMRenderer) UpdateContentWithScrollLock(lines []string, cursorRow, cursorCol int, scrollLocked bool) {
	// Store scroll position
	scrollTop := r.container.Get("scrollTop").Float()
	scrollHeight := r.container.Get("scrollHeight").Float()
	clientHeight := r.container.Get("clientHeight").Float()
	wasAtBottom := scrollTop+clientHeight >= scrollHeight-100
	
	// Process lines to remove trailing spaces and handle empty lines
	processedLines := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimRight(line, " ")
		if trimmed != "" || len(processedLines) == 0 || processedLines[len(processedLines)-1] != "" {
			processedLines = append(processedLines, trimmed)
		}
	}
	
	// Join lines with newlines
	fullContent := strings.Join(processedLines, "\n")
	
	// Parse and set the content
	r.container.Set("innerHTML", r.parseANSIBlock(fullContent))
	
	// Restore scroll position
	if scrollLocked || wasAtBottom {
		r.container.Set("scrollTop", r.container.Get("scrollHeight"))
	} else {
		r.container.Set("scrollTop", scrollTop)
	}
}

func (r *DOMRenderer) ScrollToBottom() {
	r.container.Set("scrollTop", r.container.Get("scrollHeight"))
}

func (r *DOMRenderer) parseANSI(text string) string {
	if !strings.Contains(text, "\x1b") {
		return escapeHTML(text)
	}
	
	var result strings.Builder
	var currentSpan strings.Builder
	var currentClasses []string
	inSpan := false
	
	i := 0
	for i < len(text) {
		if i+1 < len(text) && text[i] == '\x1b' {
			// Handle different escape sequence types
			if text[i+1] == '[' {
				// CSI sequence - most common
				endIndex := i + 2
				// Find the end of the escape sequence (letter or ~)
				for endIndex < len(text) {
					ch := text[endIndex]
					if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || ch == '~' {
						break
					}
					endIndex++
				}
				
				if endIndex < len(text) {
					// Check if it's an SGR sequence (ends with 'm')
					if text[endIndex] == 'm' {
						// Close current span if open
						if inSpan {
							currentSpan.WriteString("</span>")
							result.WriteString(currentSpan.String())
							currentSpan.Reset()
							inSpan = false
						}
						
						// Parse escape codes
						codes := strings.Split(text[i+2:endIndex], ";")
						currentClasses = r.parseEscapeCodes(codes)
						
						// Start new span if we have classes
						if len(currentClasses) > 0 {
							currentSpan.WriteString(`<span class="`)
							currentSpan.WriteString(strings.Join(currentClasses, " "))
							currentSpan.WriteString(`">`)
							inSpan = true
						}
					}
					// Skip other CSI sequences (cursor movement, etc)
					i = endIndex + 1
					continue
				}
			} else if text[i+1] == ']' {
				// OSC sequence - skip until ST or BEL
				endIndex := i + 2
				for endIndex < len(text)-1 {
					if (text[endIndex] == '\x1b' && text[endIndex+1] == '\\') || text[endIndex] == '\x07' {
						break
					}
					endIndex++
				}
				if text[endIndex] == '\x1b' {
					i = endIndex + 2
				} else {
					i = endIndex + 1
				}
				continue
			} else if text[i+1] == '(' || text[i+1] == ')' {
				// Character set sequences - skip
				i += 3
				continue
			}
		}
		
		// Regular character
		if inSpan {
			currentSpan.WriteString(escapeHTMLChar(text[i]))
		} else {
			result.WriteString(escapeHTMLChar(text[i]))
		}
		i++
	}
	
	// Close any open span
	if inSpan {
		currentSpan.WriteString("</span>")
		result.WriteString(currentSpan.String())
	}
	
	return result.String()
}

func (r *DOMRenderer) parseEscapeCodes(codes []string) []string {
	var classes []string
	
	for i := 0; i < len(codes); i++ {
		code := codes[i]
		switch code {
		case "0":
			// Reset
			classes = []string{}
		case "1":
			classes = append(classes, "bold")
		case "2":
			classes = append(classes, "dim")
		case "3":
			classes = append(classes, "italic")
		case "4":
			classes = append(classes, "underline")
		case "5":
			classes = append(classes, "blink")
		case "7":
			classes = append(classes, "reverse")
		case "8":
			classes = append(classes, "hidden")
		case "9":
			classes = append(classes, "strikethrough")
		case "21":
			// Double underline or bold off
			classes = removeFromSlice(classes, "bold")
		case "22":
			// Normal intensity
			classes = removeFromSlice(classes, "bold")
			classes = removeFromSlice(classes, "dim")
		case "23":
			// Not italic
			classes = removeFromSlice(classes, "italic")
		case "24":
			// Not underlined
			classes = removeFromSlice(classes, "underline")
		case "25":
			// Not blinking
			classes = removeFromSlice(classes, "blink")
		case "27":
			// Not reversed
			classes = removeFromSlice(classes, "reverse")
		case "28":
			// Not hidden
			classes = removeFromSlice(classes, "hidden")
		case "29":
			// Not strikethrough
			classes = removeFromSlice(classes, "strikethrough")
		// Foreground colors
		case "30":
			classes = append(classes, "fg-black")
		case "31":
			classes = append(classes, "fg-red")
		case "32":
			classes = append(classes, "fg-green")
		case "33":
			classes = append(classes, "fg-yellow")
		case "34":
			classes = append(classes, "fg-blue")
		case "35":
			classes = append(classes, "fg-magenta")
		case "36":
			classes = append(classes, "fg-cyan")
		case "37":
			classes = append(classes, "fg-white")
		case "39":
			// Default foreground color
			classes = removeFgClasses(classes)
		// Background colors
		case "40":
			classes = append(classes, "bg-black")
		case "41":
			classes = append(classes, "bg-red")
		case "42":
			classes = append(classes, "bg-green")
		case "43":
			classes = append(classes, "bg-yellow")
		case "44":
			classes = append(classes, "bg-blue")
		case "45":
			classes = append(classes, "bg-magenta")
		case "46":
			classes = append(classes, "bg-cyan")
		case "47":
			classes = append(classes, "bg-white")
		case "49":
			// Default background color
			classes = removeBgClasses(classes)
		// Bright foreground colors
		case "90":
			classes = append(classes, "fg-bright-black")
		case "91":
			classes = append(classes, "fg-bright-red")
		case "92":
			classes = append(classes, "fg-bright-green")
		case "93":
			classes = append(classes, "fg-bright-yellow")
		case "94":
			classes = append(classes, "fg-bright-blue")
		case "95":
			classes = append(classes, "fg-bright-magenta")
		case "96":
			classes = append(classes, "fg-bright-cyan")
		case "97":
			classes = append(classes, "fg-bright-white")
		// Bright background colors
		case "100":
			classes = append(classes, "bg-bright-black")
		case "101":
			classes = append(classes, "bg-bright-red")
		case "102":
			classes = append(classes, "bg-bright-green")
		case "103":
			classes = append(classes, "bg-bright-yellow")
		case "104":
			classes = append(classes, "bg-bright-blue")
		case "105":
			classes = append(classes, "bg-bright-magenta")
		case "106":
			classes = append(classes, "bg-bright-cyan")
		case "107":
			classes = append(classes, "bg-bright-white")
		// 256 color support
		case "38":
			if i+2 < len(codes) && codes[i+1] == "5" {
				// 256 color foreground
				colorIndex := codes[i+2]
				classes = append(classes, "fg-"+colorIndex)
				i += 2
			} else if i+4 < len(codes) && codes[i+1] == "2" {
				// RGB color foreground
				r := codes[i+2]
				g := codes[i+3]
				b := codes[i+4]
				classes = append(classes, "fg-rgb-"+r+"-"+g+"-"+b)
				i += 4
			}
		case "48":
			if i+2 < len(codes) && codes[i+1] == "5" {
				// 256 color background
				colorIndex := codes[i+2]
				classes = append(classes, "bg-"+colorIndex)
				i += 2
			} else if i+4 < len(codes) && codes[i+1] == "2" {
				// RGB color background
				r := codes[i+2]
				g := codes[i+3]
				b := codes[i+4]
				classes = append(classes, "bg-rgb-"+r+"-"+g+"-"+b)
				i += 4
			}
		}
	}
	
	return classes
}

func removeFromSlice(slice []string, item string) []string {
	var result []string
	for _, s := range slice {
		if s != item {
			result = append(result, s)
		}
	}
	return result
}

func removeFgClasses(classes []string) []string {
	var result []string
	for _, class := range classes {
		if !strings.HasPrefix(class, "fg-") {
			result = append(result, class)
		}
	}
	return result
}

func removeBgClasses(classes []string) []string {
	var result []string
	for _, class := range classes {
		if !strings.HasPrefix(class, "bg-") {
			result = append(result, class)
		}
	}
	return result
}

func escapeHTML(text string) string {
	text = strings.ReplaceAll(text, "&", "&amp;")
	text = strings.ReplaceAll(text, "<", "&lt;")
	text = strings.ReplaceAll(text, ">", "&gt;")
	text = strings.ReplaceAll(text, "\"", "&quot;")
	text = strings.ReplaceAll(text, "'", "&#39;")
	return text
}

func escapeHTMLChar(ch byte) string {
	switch ch {
	case '&':
		return "&amp;"
	case '<':
		return "&lt;"
	case '>':
		return "&gt;"
	case '"':
		return "&quot;"
	case '\'':
		return "&#39;"
	default:
		return string(ch)
	}
}

func (r *DOMRenderer) parseANSIBlock(text string) string {
	// Convert newlines to <br> tags while preserving ANSI escape sequences
	lines := strings.Split(text, "\n")
	parsedLines := make([]string, len(lines))
	
	for i, line := range lines {
		parsedLines[i] = r.parseANSI(line)
	}
	
	return strings.Join(parsedLines, "<br>")
}

func (r *DOMRenderer) Resize(width, height int) {
	// DOM renderer automatically reflows, nothing special needed
}

func (r *DOMRenderer) HighlightText(searchTerm string) {
	if searchTerm == "" {
		r.ClearHighlight()
		return
	}
	
	// Simple string replacement approach
	html := r.container.Get("innerHTML").String()
	
	// Escape HTML in search term
	escapedTerm := strings.ReplaceAll(searchTerm, "&", "&amp;")
	escapedTerm = strings.ReplaceAll(escapedTerm, "<", "&lt;")
	escapedTerm = strings.ReplaceAll(escapedTerm, ">", "&gt;")
	
	// Replace with highlighted version (case insensitive)
	highlightedHTML := r.caseInsensitiveReplace(html, escapedTerm, `<mark style="background-color: yellow; color: black;">`+escapedTerm+`</mark>`)
	
	r.container.Set("innerHTML", highlightedHTML)
}

func (r *DOMRenderer) caseInsensitiveReplace(text, old, new string) string {
	if old == "" {
		return text
	}
	
	oldLower := strings.ToLower(old)
	textLower := strings.ToLower(text)
	
	result := ""
	lastIndex := 0
	
	for {
		index := strings.Index(textLower[lastIndex:], oldLower)
		if index == -1 {
			result += text[lastIndex:]
			break
		}
		
		actualIndex := lastIndex + index
		result += text[lastIndex:actualIndex]
		result += new
		lastIndex = actualIndex + len(old)
	}
	
	return result
}

func (r *DOMRenderer) ClearHighlight() {
	// Remove all mark tags
	marks := r.container.Call("querySelectorAll", "mark")
	for i := 0; i < marks.Length(); i++ {
		mark := marks.Index(i)
		parent := mark.Get("parentNode")
		text := r.doc.Call("createTextNode", mark.Get("textContent"))
		parent.Call("replaceChild", text, mark)
	}
}