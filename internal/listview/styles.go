package listview

import "charm.land/lipgloss/v2"

// MarkerConfig is the glyph and style for one marker position.
type MarkerConfig struct {
	Glyph string
	Style lipgloss.Style
}

func (mc MarkerConfig) render(label string) string {
	return mc.Style.Render(mc.Glyph) + label
}

// ListStyles is the look both lists share: the prefix of the rows without a
// marker, the scroll indicators and the footer, how far the cursor keeps from
// the edge.
type ListStyles struct {
	// Indent is the prefix of every row without a marker.
	Indent string
	// IndicatorStyle is applied to the scroll indicator lines, FooterStyle to
	// the footer.
	IndicatorStyle lipgloss.Style
	FooterStyle    lipgloss.Style
	// Indicators are the scroll indicator texts (nil functions: the defaults).
	Indicators Indicators
	// ScrollOff is the number of rows kept above and below the cursor
	// (0: DefaultScrollOff, NoScrollOff: none).
	ScrollOff int
}

// ScrollStyles is the look of a ScrollList: ListStyles and the cursor.
type ScrollStyles struct {
	ListStyles
	// Cursor is the marker of the cursor row when the list is focused;
	// CursorInactive instead while the list is inactive (focused, but the
	// keyboard is elsewhere), Cursor again when its Glyph is empty.
	Cursor         MarkerConfig
	CursorInactive MarkerConfig
}

// MarkerStyles is the look of a MarkerList: ScrollStyles and the markers of the
// rows the list marks besides the cursor. A MarkerList is a ScrollList with
// markers, so the cursor is the same.
type MarkerStyles struct {
	ScrollStyles
	// CursorOnCurrent is applied when the cursor and the current marker overlap.
	CursorOnCurrent MarkerConfig
	// CursorOnSelect is applied when the cursor is on a selected item.
	CursorOnSelect MarkerConfig
	// Current marks the current item (the open mail, the playing track).
	Current MarkerConfig
	// CurrentInactive marks it after SetCurrent(CurrentInactive) (e.g. the
	// last played track while the player is stopped).
	CurrentInactive MarkerConfig
	// CurrentOnSelect marks the current item, active or inactive, when it is
	// selected and not the cursor. Falls back to Current/CurrentInactive if
	// Glyph is empty.
	CurrentOnSelect MarkerConfig
	// Selected is applied to selected items that are not the cursor.
	Selected MarkerConfig
}

// DefaultListStyles returns a two-space indent and faint indicators and
// footer.
func DefaultListStyles() ListStyles {
	faint := lipgloss.NewStyle().Faint(true)
	return ListStyles{Indent: "  ", IndicatorStyle: faint, FooterStyle: faint, Indicators: DefaultIndicators()}
}

// DefaultScrollStyles returns DefaultListStyles and a "▶ " cursor, bold, faint
// while the list is inactive.
func DefaultScrollStyles() ScrollStyles {
	bold, faint := lipgloss.NewStyle().Bold(true), lipgloss.NewStyle().Faint(true)
	return ScrollStyles{
		ListStyles:     DefaultListStyles(),
		Cursor:         MarkerConfig{Glyph: "▶ ", Style: bold},
		CursorInactive: MarkerConfig{Glyph: "▶ ", Style: faint},
	}
}

// DefaultMarkerStyles returns DefaultScrollStyles, "● " for selected rows and
// "• " for the current row.
func DefaultMarkerStyles() MarkerStyles {
	bold, faint := lipgloss.NewStyle().Bold(true), lipgloss.NewStyle().Faint(true)
	return MarkerStyles{
		ScrollStyles:    DefaultScrollStyles(),
		CursorOnCurrent: MarkerConfig{Glyph: "▶ ", Style: bold},
		CursorOnSelect:  MarkerConfig{Glyph: "▶ ", Style: bold},
		Current:         MarkerConfig{Glyph: "• ", Style: bold},
		CurrentInactive: MarkerConfig{Glyph: "• ", Style: faint},
		Selected:        MarkerConfig{Glyph: "● ", Style: bold},
	}
}
