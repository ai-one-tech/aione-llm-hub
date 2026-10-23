package domain

import "testing"

func TestSceneDisplayDesc(t *testing.T) {
	cases := []struct{ name, desc, want string }{
		{"问候场景", "向用户打招呼", "问候场景 - 向用户打招呼"},
		{"问候场景", "", "问候场景"},
		{"问候场景", "  ", "问候场景"},
		{"", "仅描述", "仅描述"},
		{"", "", ""},
	}
	for _, c := range cases {
		if got := SceneDisplayDesc(c.name, c.desc); got != c.want {
			t.Errorf("SceneDisplayDesc(%q,%q) = %q, want %q", c.name, c.desc, got, c.want)
		}
	}
}
