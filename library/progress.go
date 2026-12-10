package library

import "github.com/luevano/libmangal/progress"

// Progress is where a long library operation is, for the OnProgress callbacks (library
// code never prints): libmangal's progress.Status, Message the phase (e.g. "scanning
// library"), Item the current item (e.g. a manga title).
type Progress = progress.Status

// report calls onProgress, if set.
func report(onProgress func(Progress), p Progress) {
	if onProgress != nil {
		onProgress(p)
	}
}
