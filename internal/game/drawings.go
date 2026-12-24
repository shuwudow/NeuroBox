package game

import (
	"slices"
	"strings"
	"unicode"
)

// drawing is one of the hardcoded test pictures, on a 200 by 200 canvas. The
// browser draws the strokes one after another.
type drawing struct {
	name    string // must be an option of neurohost.Drawing
	also    []string
	strokes []stroke
}

type stroke struct {
	Path  string `json:"path"` // SVG path data
	Color string `json:"color"`
	Width int    `json:"width"`
}

var drawings = []drawing{
	{"turtle", []string{"tortoise", "sea turtle", "vedal"}, []stroke{
		{"M40 122C42 68 78 48 104 50C136 52 158 80 160 120C120 130 80 130 40 122Z", "#2f9e5b", 6},
		{"M160 108C164 84 188 82 191 98C193 114 176 124 160 119", "#2f9e5b", 6},
		{"M58 127C54 142 54 150 60 154C70 155 76 148 78 130", "#2f9e5b", 6},
		{"M122 130C122 146 126 154 134 154C143 152 146 142 142 126", "#2f9e5b", 6},
		{"M41 116C30 118 24 124 19 131C29 131 37 129 44 123", "#2f9e5b", 6},
		{"M100 51C88 70 84 96 90 127M62 72C88 86 118 86 144 74M44 102C80 108 122 108 157 100M126 57C130 80 130 104 124 126", "#1c6b3c", 4},
		{"M178 95L179 96M176 109C180 111 184 110 187 107", "#2a1238", 5},
	}},
	{"cat", []string{"kitty", "kitten", "neko"}, []stroke{
		{"M52 100C50 60 74 52 100 52C128 52 150 62 148 102C146 140 126 156 100 156C74 156 54 138 52 100Z", "#e07b2e", 6},
		{"M56 78L50 30L86 54M114 54L150 30L145 80", "#e07b2e", 6},
		{"M78 92C78 100 80 102 81 102C83 102 84 98 83 92M118 92C118 100 120 102 121 102C123 102 124 98 123 92", "#2a1238", 6},
		{"M94 114L106 114L100 121Z", "#e8327c", 5},
		{"M100 122C98 132 88 134 82 128M100 122C102 132 112 134 118 128", "#2a1238", 4},
		{"M70 114L24 106M70 122L22 124M72 130L28 144M130 114L176 106M130 122L178 124M128 130L172 144", "#2a1238", 3},
	}},
	{"rocket", []string{"rocketship", "spaceship", "space ship", "space rocket", "missile"}, []stroke{
		{"M100 18C74 42 68 80 74 134L126 134C132 80 126 42 100 18Z", "#5566c9", 6},
		{"M72 96C50 108 44 124 46 146L74 130M128 96C150 108 156 124 154 146L126 130", "#e8327c", 6},
		{"M100 64C88 64 84 74 86 82C90 94 110 94 114 82C116 74 112 64 100 64Z", "#1cb5a8", 6},
		{"M82 138C78 156 86 162 88 176C94 168 96 166 100 186C104 166 108 168 112 176C114 162 122 156 118 138", "#f08a24", 6},
		{"M30 40L30 54M23 47L37 47M168 62L168 74M162 68L174 68M36 170L36 180M31 175L41 175", "#c9a100", 4},
	}},
	{"mushroom", []string{"toadstool", "shroom", "fungus", "fungi"}, []stroke{
		{"M28 106C26 58 58 28 100 28C142 28 174 58 172 106C150 118 50 118 28 106Z", "#d8343f", 6},
		{"M78 115C80 136 78 152 70 168C84 178 116 178 130 168C122 152 120 136 122 115", "#a9825a", 6},
		{"M100 46C88 46 84 60 90 68C98 76 114 70 114 58C113 50 108 46 100 46ZM56 72C48 74 46 86 52 92C60 97 70 90 68 81C67 75 62 71 56 72ZM144 72C136 71 131 78 133 86C136 95 148 96 152 88C155 80 151 73 144 72Z", "#e8327c", 5},
		{"M88 118L90 130M100 119L100 133M112 118L110 130", "#a9825a", 4},
		{"M46 176L42 162M54 176L54 160M62 178L66 166M140 178L136 166M148 176L148 160M156 176L160 162", "#2f9e5b", 4},
	}},
}

func findDrawing(name string) drawing {
	return drawings[slices.IndexFunc(drawings, func(d drawing) bool { return d.name == name })]
}

// matches forgives case, articles, plurals and one typo in longer words.
func (d drawing) matches(guess string) bool {
	guess = plain(guess)
	for _, article := range []string{"a ", "an ", "the "} {
		guess = strings.TrimPrefix(guess, article)
	}
	for _, name := range append([]string{d.name}, d.also...) {
		if guess == name || guess == name+"s" || len(name) >= 5 && oneTypo(guess, name) {
			return true
		}
	}
	return false
}

func plain(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) }), " ")
}

// oneTypo reports whether a and b differ by one letter that is wrong, extra,
// missing, or swapped with its neighbour.
func oneTypo(a, b string) bool {
	x, y := []rune(a), []rune(b)
	for len(x) > 0 && len(y) > 0 && x[0] == y[0] {
		x, y = x[1:], y[1:]
	}
	for len(x) > 0 && len(y) > 0 && x[len(x)-1] == y[len(y)-1] {
		x, y = x[:len(x)-1], y[:len(y)-1]
	}
	if len(x) <= 1 && len(y) <= 1 {
		return true
	}
	return len(x) == 2 && len(y) == 2 && x[0] == y[1] && x[1] == y[0]
}
