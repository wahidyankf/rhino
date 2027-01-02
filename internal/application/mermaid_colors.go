// The mermaid colour and contrast rules.

package application

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// classRoles holds the colour roles one class definition sets.
type classRoles struct {
	fill      *string
	stroke    *string
	textColor *string
}

// parseClassRoles reads `classDef name k:v,k:v`: the name is the first
// token, the rest are the roles.
func parseClassRoles(rest string) classRoles {
	roles := classRoles{fill: nil, stroke: nil, textColor: nil}
	_, assignments, _ := cutOnSpace(rest)
	for assignment := range strings.SplitSeq(assignments, ",") {
		role, value, ok := strings.Cut(assignment, ":")
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(value)
		switch strings.TrimSpace(role) {
		case roleFill:
			roles.fill = &trimmed
		case roleStroke:
			roles.stroke = &trimmed
		case roleColor:
			roles.textColor = &trimmed
		}
	}
	return roles
}

// classJudge gathers the accessibility findings for one class definition.
type classJudge struct {
	line     int
	rules    mermaidRules
	findings []Finding
}

// refuse records one accessibility finding at the definition's line.
func (judge *classJudge) refuse(message string) *Finding {
	finding := NewFinding(mermaidAccessibilityKind, "", message)
	at := judge.line
	finding.Line = &at
	judge.findings = append(judge.findings, finding)
	return &judge.findings[len(judge.findings)-1]
}

// hexRoles refuses a role whose value is not a six-digit hex colour, which
// cannot be compared with the declared palette.
func (judge *classJudge) hexRoles(roles classRoles) {
	for _, role := range []struct {
		name  string
		value *string
	}{{roleFill, roles.fill}, {roleStroke, roles.stroke}, {roleColor, roles.textColor}} {
		if role.value != nil && !isSixDigitHex(*role.value) {
			judge.refuse(fmt.Sprintf("`%s:%s` is not a six-digit hex color, so it cannot be compared with the declared palette",
				role.name, *role.value))
		}
	}
}

// declaredEdge refuses a hex stroke the palette does not declare.
func (judge *classJudge) declaredEdge(stroke string) {
	if isSixDigitHex(stroke) && !declares(judge.rules.edgeColors, stroke) {
		judge.refuse(fmt.Sprintf("stroke `%s` is not a declared edge color", stroke))
	}
}

// filled judges a filled class: a declared fill, a visible stroke, and a
// declared text colour with enough contrast.
func (judge *classJudge) filled(roles classRoles) {
	fill := *roles.fill
	if isSixDigitHex(fill) && !declares(judge.rules.fillColors, fill) {
		judge.refuse(fmt.Sprintf("fill `%s` is not a declared fill color", fill))
	}
	if roles.stroke == nil {
		judge.refuse("a filled class has no stroke, so its boundary disappears against the background")
	} else {
		judge.declaredEdge(*roles.stroke)
		if strings.EqualFold(*roles.stroke, fill) {
			judge.refuse(fmt.Sprintf("fill and stroke are both `%s`, so the shape has no visible boundary", fill))
		}
	}
	if roles.textColor == nil {
		judge.refuse("a filled class declares no text color, so its label inherits an unknown one")
		return
	}
	text := *roles.textColor
	if isSixDigitHex(text) && !declares(judge.rules.textColors, text) {
		judge.refuse(fmt.Sprintf("text color `%s` is not a declared text color", text))
	}
	judge.contrast(fill, text)
}

// contrast refuses text below the normal-text contrast threshold on its
// fill. It measures only a pairing the repository actually permits.
// Contrast against a colour it already rejected is a second finding about a
// value that has to change anyway, and it buries the one a reader can act on.
func (judge *classJudge) contrast(fill, text string) {
	if !declares(judge.rules.fillColors, fill) || !declares(judge.rules.textColors, text) {
		return
	}
	background, ok := luminance(fill)
	if !ok {
		return
	}
	foreground, ok := luminance(text)
	if !ok {
		return
	}
	ratio := contrast(background, foreground)
	if ratio >= normalTextContrast {
		return
	}
	finding := judge.refuse(fmt.Sprintf("text `%s` on fill `%s` is below the normal-text contrast threshold", text, fill))
	finding.Details = append(finding.Details,
		TextDetail("ratio", fmt.Sprintf("%.2f", ratio)),
		TextDetail("threshold", fmt.Sprintf("%.1f", normalTextContrast)))
}

// cutOnSpace splits at the first whitespace character, the way a class name
// separates from its roles.
func cutOnSpace(text string) (string, string, bool) {
	for index, character := range text {
		if unicode.IsSpace(character) {
			return text[:index], text[index+len(string(character)):], true
		}
	}
	return text, "", false
}

// nonTextContrast is the WCAG 2 threshold for a graphical object against
// what is adjacent to it.
const nonTextContrast = 3.0

// canvasFindings demands that a filled class stay visible on every declared
// canvas: the fill or the outline reaches the non-text threshold, so a pale
// fill with a black outline passes on white and a dark fill with a pale
// outline passes on black.
func canvasFindings(line int, fill, stroke *string, rules mermaidRules) []Finding {
	if fill == nil || !isSixDigitHex(*fill) {
		return nil
	}
	var shapes []float64
	for _, color := range []*string{fill, stroke} {
		if color == nil {
			continue
		}
		if level, ok := luminance(*color); ok {
			shapes = append(shapes, level)
		}
	}
	var findings []Finding
	for _, canvas := range rules.canvasColors {
		background, ok := luminance(canvas)
		if !ok {
			continue
		}
		best := bestContrast(shapes, background)
		if best >= nonTextContrast {
			continue
		}
		finding := mermaidFinding(mermaidAccessibilityKind,
			fmt.Sprintf("neither fill `%s` nor its outline reaches the non-text contrast threshold against the canvas `%s`",
				*fill, canvas), line)
		finding.Details = append(finding.Details,
			TextDetail("ratio", fmt.Sprintf("%.2f", best)),
			TextDetail("threshold", fmt.Sprintf("%.1f", nonTextContrast)),
			TextDetail("canvas", canvas))
		findings = append(findings, finding)
	}
	return findings
}

// bestContrast is the highest contrast any shape colour reaches against the
// background, or zero for no shape.
func bestContrast(shapes []float64, background float64) float64 {
	best := 0.0
	for _, shape := range shapes {
		best = max(best, contrast(shape, background))
	}
	return best
}

// normalTextContrast is the WCAG 2 threshold for normal-size text. Not
// configurable: it is a property of human vision, not of a repository.
const normalTextContrast = 4.5

func declares(declared []string, value string) bool {
	for _, candidate := range declared {
		if strings.EqualFold(candidate, value) {
			return true
		}
	}
	return false
}

func isSixDigitHex(value string) bool {
	digits, ok := strings.CutPrefix(value, "#")
	if !ok {
		return false
	}
	if len(digits) != hexColorDigits {
		return false
	}
	for i := range len(digits) {
		character := digits[i]
		if (character < '0' || character > '9') && (character < 'a' || character > 'f') && (character < 'A' || character > 'F') {
			return false
		}
	}
	return true
}

// containsColor reports whether a line sets a colour anywhere. Deliberately
// broad: outside a classDef there is no acceptable colour, so the question
// is only whether one is present, never which.
func containsColor(line string, strict bool) bool {
	if strings.Contains(line, "rgb(") || strings.Contains(line, "rgba(") || strings.Contains(line, "hsl(") {
		return true
	}
	return containsHexColor(line, strict) || containsNamedColor(line)
}

// containsHexColor reports whether a line holds a # with three to eight hex
// digits; under strict it must also be assigned to a colour role.
func containsHexColor(line string, strict bool) bool {
	for index, character := range line {
		if character != '#' {
			continue
		}
		digits := strings.IndexFunc(line[index+1:], func(following rune) bool { return !isASCIIHexDigit(following) })
		if digits < 0 {
			digits = len(line) - index - 1
		}
		if digits < 3 || digits > 8 {
			continue
		}
		if !strict || isAssignedColor(line[:index]) {
			return true
		}
	}
	return false
}

// containsNamedColor reports a colour named as a word rather than a value,
// in a role that sets one.
func containsNamedColor(line string) bool {
	for assignment := range strings.SplitSeq(line, ",") {
		role, value, ok := strings.Cut(assignment, ":")
		if !ok || strings.TrimSpace(value) == "" {
			continue
		}
		fields := strings.Split(strings.TrimSpace(role), " ")
		if last := fields[len(fields)-1]; last == roleFill || last == roleStroke || last == roleColor {
			return true
		}
	}
	return false
}

func isASCIIHexDigit(character rune) bool {
	return character >= '0' && character <= '9' || character >= 'a' && character <= 'f' || character >= 'A' && character <= 'F'
}

// isAssignedColor reports whether the text before a `#` makes it the value
// of a colour property. `fill:#fff` and `"primaryColor": "#fff"` qualify;
// `fixes PR #123` does not, because nothing there assigns a colour.
func isAssignedColor(before string) bool {
	assigned := strings.TrimRight(before, " \"'")
	property, ok := cutSuffix(assigned, ":")
	if !ok {
		return false
	}
	trimmed := strings.TrimRight(property, " \"'")
	index := len(trimmed)
	for index > 0 && isASCIIAlphanumeric(trimmed[index-1]) {
		index--
	}
	return isColorProperty(strings.ToLower(trimmed[index:]))
}

// isColorProperty reports whether a property name sets a colour.
func isColorProperty(word string) bool {
	switch word {
	case roleFill, roleStroke, "background", "bkg":
		return true
	}
	return strings.HasSuffix(word, roleColor) || strings.HasSuffix(word, "bkg") || strings.HasSuffix(word, "border")
}

func cutSuffix(text, suffix string) (string, bool) {
	if !strings.HasSuffix(text, suffix) {
		return text, false
	}
	return text[:len(text)-len(suffix)], true
}

func isASCIIAlphanumeric(character byte) bool {
	return character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9'
}

// colorsABox reports a sequence-diagram box naming a colour, which that
// syntax cannot express as a hex value and so can never come from the palette.
func colorsABox(line string) bool {
	rest, ok := strings.CutPrefix(line, "box ")
	if !ok {
		return false
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return false
	}
	switch strings.ToLower(fields[0]) {
	case "aqua", "black", "blue", "brown", "cyan", "fuchsia", "gray", "grey",
		"green", "lime", "magenta", "maroon", "navy", "olive", "orange",
		"pink", "purple", "red", "silver", "teal", "white", "yellow",
		"lightblue", "lightgreen":
		return true
	}
	return false
}

func luminance(color string) (float64, bool) {
	digits, found := strings.CutPrefix(color, "#")
	if !found || len(digits) != hexColorDigits {
		return 0, false
	}
	channel := func(from int) (float64, bool) {
		value, err := strconv.ParseUint(digits[from:from+channelDigits], 16, 8)
		if err != nil {
			return 0, false
		}
		scaled := float64(value) / channelMax
		if scaled <= linearThreshold {
			return scaled / linearSlope, true
		}
		return math.Pow((scaled+gammaOffset)/(1+gammaOffset), gammaExponent), true
	}
	red, found := channel(0)
	if !found {
		return 0, false
	}
	green, found := channel(greenAt)
	if !found {
		return 0, false
	}
	blue, found := channel(blueAt)
	if !found {
		return 0, false
	}
	return 0.2126*red + 0.7152*green + 0.0722*blue, true
}

func contrast(first, second float64) float64 {
	lighter, darker := first, second
	if darker > lighter {
		lighter, darker = darker, lighter
	}
	return (lighter + contrastFlare) / (darker + contrastFlare)
}

// The WCAG 2 relative-luminance and contrast constants, and the shape of a
// six-digit hexadecimal color.
const (
	hexColorDigits  = 6
	channelDigits   = 2
	greenAt         = channelDigits
	blueAt          = 2 * channelDigits
	channelMax      = 255.0
	linearThreshold = 0.03928
	linearSlope     = 12.92
	gammaOffset     = 0.055
	gammaExponent   = 2.4
	contrastFlare   = 0.05
)
