package commands

import "github.com/yororaji/driftline/src/internal/driftline"

func sortedChanges(changes []driftline.Change) []driftline.Change {
	return driftline.SortedChanges(changes)
}
