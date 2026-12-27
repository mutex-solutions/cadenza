package account

import (
	"math"
	"strconv"
)

// Storage in a refusal uses the limit's unit unless that would hide a small difference.
func storageUsage(used, limit int64) string {
	unit, suffix := storageUnit(limit)
	maximum := storageAmount(limit, unit)
	limitText := maximum + " " + suffix
	amount := storageAmount(used, unit)
	switch {
	case used != limit && amount == maximum:
		if used > limit {
			return fileSize(used-limit) + " over " + limitText
		}
		return fileSize(limit-used) + " left of " + limitText
	case used > 0 && amount == "0":
		amount = fileSize(used)
	}
	return amount + " of " + limitText + " used"
}

func fileSize(n int64) string {
	unit, suffix := storageUnit(n)
	return storageAmount(n, unit) + " " + suffix
}

func storageUnit(n int64) (int64, string) {
	if n == 1 {
		return 1, "byte"
	}
	unit, suffix := int64(1), "bytes"
	for _, larger := range []string{"KB", "MB", "GB", "TB", "PB"} {
		if n < unit*1024 {
			break
		}
		unit, suffix = unit*1024, larger
	}
	return unit, suffix
}

func storageAmount(n, unit int64) string {
	amount := float64(n) / float64(unit)
	if amount >= 100 {
		return strconv.FormatInt(int64(math.Round(amount)), 10)
	}
	return strconv.FormatFloat(math.Round(amount*10)/10, 'f', -1, 64)
}
