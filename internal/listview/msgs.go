package listview

// ActionMsg fires when an Action's key is pressed. Indices holds the selected
// rows (sorted) if any, else []int{cursor}.
type ActionMsg struct {
	Name    string
	Indices []int
}
