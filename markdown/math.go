package markdown

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// inlineMath reads "$x$", "$$x$$" or "\(x\)" at the current position. A lone
// "$" is usually a price or a variable, so its rules are strict.
func (p *inlineParser) inlineMath() bool {
	rest := p.text[p.pos:]
	open, end := "$", "$"
	switch {
	case strings.HasPrefix(rest, "$$"):
		open, end = "$$", "$$"
	case strings.HasPrefix(rest, `\(`):
		open, end = `\(`, `\)`
	}
	if p.missing[end] && end != "$" {
		return false
	}
	body := rest[len(open):]
	n := strings.Index(body, end)
	if n < 0 {
		if p.missing == nil {
			p.missing = map[string]bool{}
		}
		p.missing[end] = true
		return false
	}
	if end == "$" {
		for n > 0 && body[n-1] == '\\' {
			next := strings.IndexByte(body[n+1:], '$')
			if next < 0 {
				return false
			}
			n += 1 + next
		}
		before, _ := utf8.DecodeLastRuneInString(p.text[:p.pos])
		after, _ := utf8.DecodeRuneInString(body[n+1:])
		if n == 0 || p.pos > 0 && word(before) || n+1 < len(body) && (word(after) || after == '$') ||
			isSpace(body[0]) || isSpace(body[n-1]) || strings.Contains(body[:n], "\n") ||
			isDigit(body[0]) && strings.Contains(body[:n], " ") && !strings.ContainsAny(body[:n], `\^_=+<>{}*/`) {
			return false
		}
	}
	text := body[:n]
	if strings.TrimSpace(text) == "" || strings.Contains(text, "`") {
		return false
	}
	p.add(&Node{Kind: Math, Text: strings.TrimSpace(text)})
	p.pos += len(open) + n + len(end)
	return true
}

func word(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// mathStart recognizes a line that opens a block of math: a delimiter alone,
// or a whole formula, which it returns as the body.
func mathStart(line string) (end, body string, ok bool) {
	line = strings.TrimRight(line, " \t")
	for open, end := range map[string]string{"$$": "$$", `\[`: `\]`} {
		rest, found := strings.CutPrefix(line, open)
		if !found {
			continue
		}
		if rest == "" {
			return end, "", true
		}
		body, closed := strings.CutSuffix(rest, end)
		if closed && strings.TrimSpace(body) != "" && !strings.Contains(body, end) {
			return end, body, true
		}
	}
	return "", "", false
}

// latexText turns the common part of LaTeX math into Unicode text. What it
// does not know stays as it is.
func latexText(source string) string {
	l := latex{s: source}
	var lines []string
	for line := range strings.SplitSeq(l.until(0), "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

type latex struct {
	s     string
	pos   int
	depth int
}

// until converts up to the end character, which it consumes.
func (l *latex) until(end byte) string {
	var out strings.Builder
	for l.pos < len(l.s) {
		if end != 0 && l.s[l.pos] == end {
			l.pos++
			break
		}
		out.WriteString(l.atom())
	}
	return out.String()
}

// argument converts a group in braces, or the next character or command.
func (l *latex) argument() string {
	l.space()
	if l.pos == len(l.s) || l.s[l.pos] == '}' {
		return ""
	}
	return strings.TrimSpace(l.atom())
}

func (l *latex) space() {
	for l.pos < len(l.s) && (isSpace(l.s[l.pos]) || l.s[l.pos] == '\n') {
		l.pos++
	}
}

// raw reads a group in braces without converting it.
func (l *latex) raw() string {
	l.space()
	if l.pos == len(l.s) || l.s[l.pos] != '{' {
		return l.argument()
	}
	start, depth := l.pos+1, 0
	for ; l.pos < len(l.s); l.pos++ {
		switch l.s[l.pos] {
		case '\\':
			l.pos++
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				l.pos++
				return l.s[start : l.pos-1]
			}
		}
	}
	l.pos = len(l.s)
	return l.s[min(start, len(l.s)):]
}

func (l *latex) atom() string {
	if l.depth >= 50 {
		// Deeper nesting is not a formula anymore.
		rest := l.s[l.pos:]
		l.pos = len(l.s)
		return rest
	}
	l.depth++
	defer func() { l.depth-- }()

	r, size := utf8.DecodeRuneInString(l.s[l.pos:])
	l.pos += size
	switch r {
	case '{':
		return l.until('}')
	case '^':
		return script(l.argument(), superscripts, "^")
	case '_':
		return script(l.argument(), subscripts, "_")
	case '\'':
		return "′"
	case '&', '~', '\n':
		return " "
	case '\\':
		return l.command()
	}
	return l.s[l.pos-size : l.pos]
}

func (l *latex) command() string {
	start := l.pos
	for l.pos < len(l.s) && isAlpha(l.s[l.pos]) {
		l.pos++
	}
	name := l.s[start:l.pos]
	if name == "" {
		if l.pos == len(l.s) {
			return `\`
		}
		_, size := utf8.DecodeRuneInString(l.s[l.pos:])
		char := l.s[l.pos : l.pos+size]
		l.pos += size
		switch char {
		case `\`:
			return "\n"
		case "!":
			return ""
		case ",", ";", ":", " ", "\n":
			return " "
		case "|":
			return "‖"
		}
		return char
	}
	if symbol, ok := symbols[name]; ok {
		return symbol
	}
	if symbol, ok := relations[name]; ok {
		return " " + symbol + " "
	}
	if mark, ok := accents[name]; ok {
		text := l.argument()
		if utf8.RuneCountInString(text) == 1 {
			return text + mark
		}
		return text
	}
	switch name {
	case "frac", "dfrac", "tfrac", "cfrac":
		top, bottom := l.argument(), l.argument()
		return group(top, false) + "/" + group(bottom, true)
	case "binom":
		n, k := l.argument(), l.argument()
		return "(" + n + " choose " + k + ")"
	case "sqrt":
		root := "√"
		if l.pos < len(l.s) && l.s[l.pos] == '[' {
			l.pos++
			switch index := strings.TrimSpace(l.until(']')); index {
			case "2":
			case "3":
				root = "∛"
			case "4":
				root = "∜"
			default:
				root = script(index, superscripts, "^") + "√"
			}
		}
		return root + group(l.argument(), true)
	case "text", "textbf", "textit", "textrm", "texttt", "mbox":
		return l.raw()
	case "mathrm", "mathbf", "mathit", "mathsf", "mathtt", "mathcal", "mathscr", "mathfrak",
		"boldsymbol", "bm", "operatorname", "boxed", "underbrace", "overbrace":
		return l.argument()
	case "mathbb":
		text := l.argument()
		if symbol, ok := blackboard[text]; ok {
			return symbol
		}
		return text
	case "left", "right", "big", "Big", "bigl", "bigr", "Bigl", "Bigr", "bigg", "Bigg":
		if strings.HasPrefix(l.s[l.pos:], ".") {
			l.pos++
		}
		return ""
	case "displaystyle", "textstyle", "limits", "nolimits", "nonumber":
		return ""
	case "begin", "end":
		environment := l.raw()
		if name == "begin" && environment == "array" {
			l.raw() // the columns
		}
		return "\n"
	}
	if strings.Contains(functions, " "+name+" ") {
		if l.pos < len(l.s) && (l.s[l.pos] == '\\' || isAlpha(l.s[l.pos])) {
			return name + " "
		}
		return name
	}
	if l.pos < len(l.s) && l.s[l.pos] == '{' {
		return `\` + name + "{" + l.argument() + "}"
	}
	return `\` + name
}

// group adds parentheses around a part of a fraction or a root, if it would
// otherwise read differently on one line.
func group(text string, last bool) string {
	depth := 0
	previous := rune(0)
	for _, r := range text {
		switch {
		case r == '(' || r == '[':
			if last && depth == 0 && previous != 0 {
				return "(" + text + ")"
			}
			depth++
		case r == ')' || r == ']':
			depth--
		case depth == 0 && (strings.ContainsRune("+-−=/,±·×", r) || unicode.IsSpace(r)),
			depth == 0 && last && unicode.IsDigit(previous) && unicode.IsLetter(r) && !unicode.Is(unicode.Lm, r):
			return "(" + text + ")"
		}
		previous = r
	}
	return text
}

// script raises or lowers text, if Unicode has all of its characters.
func script(text string, table map[rune]rune, mark string) string {
	var out strings.Builder
	for _, r := range text {
		if r == ' ' {
			continue
		}
		char, ok := table[r]
		if !ok {
			if utf8.RuneCountInString(text) == 1 {
				return mark + text
			}
			return mark + "(" + text + ")"
		}
		out.WriteRune(char)
	}
	return out.String()
}

func runeTable(from, to string) map[rune]rune {
	table := map[rune]rune{}
	chars := []rune(to)
	for i, r := range []rune(from) {
		table[r] = chars[i]
	}
	return table
}

var (
	superscripts = runeTable("0123456789+-=()abcdefghijklmnoprstuvwxyzT*′°∘⊤", "⁰¹²³⁴⁵⁶⁷⁸⁹⁺⁻⁼⁽⁾ᵃᵇᶜᵈᵉᶠᵍʰⁱʲᵏˡᵐⁿᵒᵖʳˢᵗᵘᵛʷˣʸᶻᵀ*′°°ᵀ")
	subscripts   = runeTable("0123456789+-=()aehijklmnoprstuvx", "₀₁₂₃₄₅₆₇₈₉₊₋₌₍₎ₐₑₕᵢⱼₖₗₘₙₒₚᵣₛₜᵤᵥₓ")
)

const functions = " sin cos tan cot sec csc arcsin arccos arctan sinh cosh tanh log ln lg exp lim limsup liminf max min sup inf det dim ker deg gcd arg Pr mod bmod "

var accents = map[string]string{
	"hat": "\u0302", "widehat": "\u0302", "bar": "\u0304", "overline": "\u0304", "vec": "\u20d7",
	"dot": "\u0307", "ddot": "\u0308", "tilde": "\u0303", "widetilde": "\u0303",
}

var blackboard = map[string]string{
	"N": "ℕ", "Z": "ℤ", "Q": "ℚ", "R": "ℝ", "C": "ℂ", "P": "ℙ", "H": "ℍ", "E": "𝔼", "F": "𝔽", "1": "𝟙",
}

// relations stand between two sides, so they get space around them.
var relations = map[string]string{
	"le": "≤", "leq": "≤", "ge": "≥", "geq": "≥", "ne": "≠", "neq": "≠", "ll": "≪", "gg": "≫",
	"approx": "≈", "equiv": "≡", "cong": "≅", "sim": "∼", "simeq": "≃", "propto": "∝",
	"in": "∈", "notin": "∉", "ni": "∋", "subset": "⊂", "subseteq": "⊆", "supset": "⊃", "supseteq": "⊇",
	"cup": "∪", "cap": "∩", "setminus": "∖", "land": "∧", "wedge": "∧", "lor": "∨", "vee": "∨",
	"to": "→", "rightarrow": "→", "longrightarrow": "⟶", "leftarrow": "←", "gets": "←",
	"leftrightarrow": "↔", "Rightarrow": "⇒", "Leftarrow": "⇐", "Leftrightarrow": "⇔",
	"implies": "⟹", "iff": "⟺", "mapsto": "↦", "times": "×", "cdot": "·", "div": "÷",
	"pm": "±", "mp": "∓", "oplus": "⊕", "otimes": "⊗", "circ": "∘", "mid": "|", "vdash": "⊢",
	"models": "⊨", "perp": "⊥", "parallel": "∥",
}

var symbols = map[string]string{
	"alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ", "epsilon": "ϵ", "varepsilon": "ε",
	"zeta": "ζ", "eta": "η", "theta": "θ", "vartheta": "ϑ", "iota": "ι", "kappa": "κ", "lambda": "λ",
	"mu": "μ", "nu": "ν", "xi": "ξ", "pi": "π", "varpi": "ϖ", "rho": "ρ", "varrho": "ϱ", "sigma": "σ",
	"varsigma": "ς", "tau": "τ", "upsilon": "υ", "phi": "ϕ", "varphi": "φ", "chi": "χ", "psi": "ψ", "omega": "ω",
	"Gamma": "Γ", "Delta": "Δ", "Theta": "Θ", "Lambda": "Λ", "Xi": "Ξ", "Pi": "Π", "Sigma": "Σ",
	"Upsilon": "Υ", "Phi": "Φ", "Psi": "Ψ", "Omega": "Ω",
	"sum": "∑", "prod": "∏", "int": "∫", "iint": "∬", "iiint": "∭", "oint": "∮",
	"bigcup": "⋃", "bigcap": "⋂", "infty": "∞", "partial": "∂", "nabla": "∇", "forall": "∀",
	"exists": "∃", "nexists": "∄", "emptyset": "∅", "varnothing": "∅", "neg": "¬", "lnot": "¬",
	"therefore": "∴", "because": "∵", "top": "⊤", "bot": "⊥", "angle": "∠", "triangle": "△",
	"degree": "°", "prime": "′", "ell": "ℓ", "hbar": "ℏ", "Re": "ℜ", "Im": "ℑ", "aleph": "ℵ",
	"ldots": "…", "dots": "…", "cdots": "⋯", "vdots": "⋮", "ddots": "⋱", "ast": "∗", "star": "⋆", "bullet": "•",
	"uparrow": "↑", "downarrow": "↓", "langle": "⟨", "rangle": "⟩", "lfloor": "⌊", "rfloor": "⌋",
	"lceil": "⌈", "rceil": "⌉", "vert": "|", "lvert": "|", "rvert": "|", "Vert": "‖", "lVert": "‖", "rVert": "‖",
	"lbrace": "{", "rbrace": "}", "blacksquare": "■", "square": "□", "checkmark": "✓",
	"quad": "  ", "qquad": "  ",
}
