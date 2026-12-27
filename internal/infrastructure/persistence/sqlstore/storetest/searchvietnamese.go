package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
)

// Vietnamese text is found typed with accents, without them, and with the
// accents as separate characters. A tone can move, but not change.
func testContentVietnamese(t *testing.T, s Store) {
	c := newContent(t, s, owner, "Plan")
	c.version("", `{"body": "Kế hoạch triển khai ở Đà Nẵng, phường Hải Châu, Thủy Hòa"}`)
	c.reply(librarydomain.ReplyComment, "", "Đồng ý, làm ngay")
	other := newContent(t, s, owner, "Other")
	other.version("", `{"body": "ke hoach khac"}`)
	checkSearches(t, s, owner, []search{
		{"kế hoạch", []string{"Plan"}}, {"ke hoach", []string{"Plan", "Other"}}, {"Đà Nẵng", []string{"Plan"}}, {"da nang", []string{"Plan"}},
		{"phuong", []string{"Plan"}}, {"phường hải", []string{"Plan"}}, {"đồng ý", []string{"Plan"}}, {"dong y", []string{"Plan"}},
		{"DONG", []string{"Plan"}}, {"triển", []string{"Plan"}}, {"trien khai", []string{"Plan"}}, {"khác", nil}, {"khac", []string{"Other"}},
		{"kế hoach khac", nil}, {"thuỷ HOÀ", []string{"Plan"}}, {"hoá", nil},
	})
	wantPlaces(t, s, owner, "thuỷ", map[string][]string{"Plan": {librarydomain.FoundText}})
	newContent(t, s, owner, "Khoẻ và Uỷ")
	checkSearches(t, s, owner, []search{{"KHỎE ỦY", []string{"Khoẻ và Uỷ"}}, {"khoé", nil}})
}
