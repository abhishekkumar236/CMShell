package terminal

// Theme is every colour the screen uses. Colours are "#rrggbb" or a 256-colour number
// such as "240"; "" means the terminal's own colour.
type Theme struct {
	Bg, Text                          string // the text area ("" Bg keeps the terminal's background)
	LineNumber, ActiveLineNumber      string
	ActiveLineBg                      string
	SelectionBg, MatchBg, BracketBg   string
	StatusFg, StatusBg                string
	FooterFg, FooterBg                string
	TabFg, TabBg, ActiveTabFg         string
	ActiveTabBg                       string
	PanelFg, PanelBg, PanelSelectedBg string // file explorer, command palette
	Error                             string
	Chroma                            string // syntax colour style (Chroma's name)
}

// themes are the two built in. "dark" keeps the colours cmshell started with.
var themes = map[string]Theme{
	"dark": {
		Text:             "#cdd6f4",
		LineNumber:       "240",
		ActiveLineNumber: "#cdd6f4",
		ActiveLineBg:     "#292d3e",
		SelectionBg:      "#45475a",
		MatchBg:          "#5c4a1e",
		BracketBg:        "#585b70",
		StatusFg:         "#c6d0f5",
		StatusBg:         "#303446",
		FooterFg:         "#1e1e2e",
		FooterBg:         "#89b4fa",
		TabFg:            "#a6adc8",
		TabBg:            "#181825",
		ActiveTabFg:      "#ffffff",
		ActiveTabBg:      "#1e1e2e",
		PanelFg:          "#cdd6f4",
		PanelBg:          "#181825",
		PanelSelectedBg:  "#313244",
		Error:            "#f38ba8",
		Chroma:           "catppuccin-mocha",
	},
	"light": {
		Bg:               "#eff1f5",
		Text:             "#4c4f69",
		LineNumber:       "#9ca0b0",
		ActiveLineNumber: "#4c4f69",
		ActiveLineBg:     "#e6e9ef",
		SelectionBg:      "#bcc0cc",
		MatchBg:          "#f9e2af",
		BracketBg:        "#ccd0da",
		StatusFg:         "#4c4f69",
		StatusBg:         "#dce0e8",
		FooterFg:         "#eff1f5",
		FooterBg:         "#1e66f5",
		TabFg:            "#6c6f85",
		TabBg:            "#dce0e8",
		ActiveTabFg:      "#4c4f69",
		ActiveTabBg:      "#eff1f5",
		PanelFg:          "#4c4f69",
		PanelBg:          "#e6e9ef",
		PanelSelectedBg:  "#ccd0da",
		Error:            "#d20f39",
		Chroma:           "catppuccin-latte",
	},
}
