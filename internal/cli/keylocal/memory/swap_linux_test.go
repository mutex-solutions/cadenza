package memory

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSwapIsSafeWhenEncryptedInMemoryOrAbsent(t *testing.T) {
	const head = "Filename\t\t\t\tType\t\tSize\t\tUsed\t\tPriority\n"
	for name, c := range map[string]struct {
		swaps string
		files map[string]string // below sys; one that ends in / is a folder
		want  bool
	}{
		"none":                      {head, nil, true},
		"no list":                   {"", nil, false},
		"a bare partition":          {head + "/dev/sda2 partition 1 0 -2\n", map[string]string{"class/block/sda2/slaves/": ""}, false},
		"a device nobody knows":     {head + "/dev/sda2 partition 1 0 -2\n", nil, false},
		"an encrypted partition":    {head + "/dev/dm-1 partition 1 0 -2\n", map[string]string{"class/block/dm-1/dm/uuid": "CRYPT-LUKS2-1-swap\n"}, true},
		"only checked, not secret":  {head + "/dev/dm-1 partition 1 0 -2\n", map[string]string{"class/block/dm-1/dm/uuid": "CRYPT-INTEGRITY-1-swap\n"}, false},
		"a volume on an encrypted":  {head + "/dev/dm-1 partition 1 0 -2\n", map[string]string{"class/block/dm-1/dm/uuid": "LVM-1\n", "class/block/dm-1/slaves/dm-0/dm/uuid": "CRYPT-LUKS1-1-root\n"}, true},
		"a volume half on a bare":   {head + "/dev/dm-1 partition 1 0 -2\n", map[string]string{"class/block/dm-1/slaves/dm-0/dm/uuid": "CRYPT-LUKS1-1-root\n", "class/block/dm-1/slaves/sdb1/size": "1"}, false},
		"compressed in memory":      {head + "/dev/zram0 partition 1 0 100\n", map[string]string{"class/block/zram0/backing_dev": "none\n"}, true},
		"compressed, then to disk":  {head + "/dev/zram0 partition 1 0 100\n", map[string]string{"class/block/zram0/backing_dev": "/dev/sda2\n"}, false},
		"a file on an encrypted":    {head + "/swap.img file 1 0 -2\n", map[string]string{"dev/block/8:1/dm/uuid": "CRYPT-LUKS2-1-root"}, true},
		"a file on a bare disk":     {head + "/swap.img file 1 0 -2\n", map[string]string{"dev/block/8:1/size": "1"}, false},
		"an encrypted and a bare":   {head + "/dev/dm-1 partition 1 0 -2\n/dev/sda2 partition 1 0 -3\n", map[string]string{"class/block/dm-1/dm/uuid": "CRYPT-PLAIN-swap", "class/block/sda2/size": "1"}, false},
		"compressed, without a say": {head + "/dev/zram0 partition 1 0 100\n", map[string]string{"class/block/zram0/size": "1"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write := func(file, text string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
					t.Fatal(err)
				}
				if file[len(file)-1] == '/' {
					return
				}
				if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if c.swaps != "" {
				write(filepath.Join(root, "proc/swaps"), c.swaps)
			}
			for file, text := range c.files {
				write(root+"/sys/"+file, text)
			}
			if got := swapIsSafe(root, func(string) string { return "8:1" }); got != c.want {
				t.Errorf("safe: %v", got)
			}
		})
	}
}
