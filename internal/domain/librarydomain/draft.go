package librarydomain

// DraftFollowsRename treats a title that still matches the canvas as unedited.
func DraftFollowsRename(draftTitle, canvasTitle string) bool {
	return draftTitle == canvasTitle
}
