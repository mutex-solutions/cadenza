package cli

import "testing"

func TestKeyAdviceForAFileOfTheSystemWorks(t *testing.T) {
	tryAdvice(t, map[string]string{"bin/node": `echo "node $*"; exit 6`, "server": "exit 9"}, []advised{
		{refused: []string{"node", "/proc/version"}, says: "/proc/version is, or leads to, a file of the system's in /proc, /sys or /dev, which may say something else at each look. Your human was not asked. Give a file of your own instead.", instead: []string{"node", "./server"}, prints: "node ./server"},
	})
}
