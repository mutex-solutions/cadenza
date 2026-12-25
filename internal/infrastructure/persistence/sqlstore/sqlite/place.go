package sqlite

import (
	"context"
	"fmt"
	"os"
	"syscall"
)

// Place names the open database file: its path, its number on the disk and
// when it was made there. A copy differs in at least one of them, unless it
// was written over the open file itself. "memory" is a database without one.
func (s *Store) Place(ctx context.Context) (string, error) {
	path, err := s.filePath(ctx)
	if err != nil {
		return "", err
	}
	if path == "" {
		return "memory", nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("look at the database file: %w", err)
	}
	var inode uint64
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		inode = st.Ino
	}
	return fmt.Sprintf("%s#%d@%d", path, inode, madeAt(path, info)), nil
}
