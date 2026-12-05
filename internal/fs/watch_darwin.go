package fs

import "fmt"

// watchMax is the most entries a directory watched on macOS may have.
// kqueue, which fsnotify uses there, opens every entry of a directory it
// watches: a directory of tens of thousands would take as many file
// descriptors, and the reads in one call getattrlistbulk saves. Such a
// directory is read again at an interval instead.
const watchMax = 2000

func watchLimit(entries int) error {
	if entries > watchMax {
		return fmt.Errorf("%d entries, over the %d kqueue watches", entries, watchMax)
	}
	return nil
}
