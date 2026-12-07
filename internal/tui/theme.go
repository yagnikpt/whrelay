package tui

import (
	"image/color"

	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"
)

// Theme holds ANSI-adaptive colors and Lip Gloss styles that inherit the terminal's palette.
type Theme struct {
	IsDark bool

	// ANSI 16 palette colors (resolved by the user's terminal theme)
	Accent      color.Color
	Text        color.Color
	TextMuted   color.Color
	TextSubtle  color.Color
	Border      color.Color
	BorderFocus color.Color

	Success color.Color
	Warning color.Color
	Danger  color.Color
	Info    color.Color

	// JSON syntax colors
	JSONKey    color.Color
	JSONString color.Color
	JSONNumber color.Color
	JSONBool   color.Color
	JSONNull   color.Color
	JSONPunct  color.Color

	// Prebuilt styles
	BrandBadge     lipgloss.Style
	Subtitle       lipgloss.Style
	StatusOnline   lipgloss.Style
	StatusWarn     lipgloss.Style
	StatusError    lipgloss.Style
	Hairline       lipgloss.Style
	HairlineFocus  lipgloss.Style
	PaneTitle      lipgloss.Style
	PaneTitleFocus lipgloss.Style
	Label          lipgloss.Style
	Value          lipgloss.Style
	ValueAccent    lipgloss.Style
	Muted          lipgloss.Style
	Subtle         lipgloss.Style
	RowSelected    lipgloss.Style
	RowNormal      lipgloss.Style
	TabActive      lipgloss.Style
	TabInactive    lipgloss.Style
	ToastSuccess   lipgloss.Style
	ToastError     lipgloss.Style
	ToastInfo      lipgloss.Style
	KeyHint        lipgloss.Style
	KeyDesc        lipgloss.Style
	Modal          lipgloss.Style
	InputStyles    textinput.Styles
}

// NewTheme builds an ANSI-based Theme that adapts natively to any terminal color scheme.
func NewTheme(isDark bool) Theme {
	accent := lipgloss.Cyan
	brand := lipgloss.Magenta
	text := lipgloss.NoColor{}
	textMuted := lipgloss.BrightBlack
	textSubtle := lipgloss.BrightBlack

	success := lipgloss.Green
	warning := lipgloss.Yellow
	danger := lipgloss.Red
	info := lipgloss.Blue

	if isDark {
		info = lipgloss.Cyan
	}

	inputStyles := textinput.DefaultStyles(isDark)
	inputStyles.Focused.Prompt = lipgloss.NewStyle().Foreground(accent).Bold(true)
	inputStyles.Focused.Text = lipgloss.NewStyle()
	inputStyles.Focused.Placeholder = lipgloss.NewStyle().Faint(true)

	return Theme{
		IsDark:      isDark,
		Accent:      accent,
		Text:        text,
		TextMuted:   textMuted,
		TextSubtle:  textSubtle,
		Border:      lipgloss.BrightBlack,
		BorderFocus: accent,
		Success:     success,
		Warning:     warning,
		Danger:      danger,
		Info:        info,
		JSONKey:     lipgloss.Cyan,
		JSONString:  lipgloss.Green,
		JSONNumber:  lipgloss.Yellow,
		JSONBool:    lipgloss.Magenta,
		JSONNull:    lipgloss.Red,
		JSONPunct:   lipgloss.NoColor{},

		BrandBadge: lipgloss.NewStyle().
			Foreground(brand).
			Bold(true),
		Subtitle: lipgloss.NewStyle().
			Faint(true),
		StatusOnline: lipgloss.NewStyle().
			Foreground(success).
			Bold(true),
		StatusWarn: lipgloss.NewStyle().
			Foreground(warning).
			Bold(true),
		StatusError: lipgloss.NewStyle().
			Foreground(danger).
			Bold(true),
		Hairline: lipgloss.NewStyle().
			Faint(true),
		HairlineFocus: lipgloss.NewStyle().
			Foreground(accent),
		PaneTitle: lipgloss.NewStyle().
			Faint(true).
			Bold(true),
		PaneTitleFocus: lipgloss.NewStyle().
			Foreground(accent).
			Bold(true),
		Label: lipgloss.NewStyle().
			Faint(true).
			Bold(true),
		Value: lipgloss.NewStyle(),
		ValueAccent: lipgloss.NewStyle().
			Foreground(accent),
		Muted: lipgloss.NewStyle().
			Faint(true),
		Subtle: lipgloss.NewStyle().
			Faint(true),
		RowSelected: lipgloss.NewStyle().
			Bold(true),
		RowNormal: lipgloss.NewStyle(),
		TabActive: lipgloss.NewStyle().
			Foreground(accent).
			Bold(true).
			Underline(true),
		TabInactive: lipgloss.NewStyle().
			Faint(true),
		ToastSuccess: lipgloss.NewStyle().
			Foreground(success).
			Bold(true),
		ToastError: lipgloss.NewStyle().
			Foreground(danger).
			Bold(true),
		ToastInfo: lipgloss.NewStyle().
			Foreground(accent).
			Bold(true),
		KeyHint: lipgloss.NewStyle().
			Foreground(accent).
			Bold(true),
		KeyDesc: lipgloss.NewStyle().
			Faint(true),
		Modal: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accent).
			Padding(1, 2),
		InputStyles: inputStyles,
	}
}
