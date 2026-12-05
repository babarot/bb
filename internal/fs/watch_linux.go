package fs

// watchLimit lets every directory be watched: inotify watches a directory
// with one descriptor, whatever it holds.
func watchLimit(int) error { return nil }
