package backup

import "context"

// RestoreReaching is Restore that tells reached each step that is done.
func RestoreReaching(ctx context.Context, t Target, file string, force bool, reached func(string)) (Restored, error) {
	return restore(ctx, t, file, force, reached, platformSync())
}

// RestoreSyncing exercises the Mac restore steps with a check before each flush.
func RestoreSyncing(ctx context.Context, t Target, file string, before func(string) error) (Restored, error) {
	return restore(ctx, t, file, true, nil, restoreSync{"darwin", func(path string) error {
		if err := before(path); err != nil {
			return err
		}
		return syncPath(path)
	}})
}
