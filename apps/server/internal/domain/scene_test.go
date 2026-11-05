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

func TestParseSceneRef(t *testing.T) {
	ok := []struct {
		in   string
		code string
		no   int32
	}{
		{"greet", "greet", 0},
		{"greet@v1", "greet", 1},
		{"a.b-c_d@v12", "a.b-c_d", 12},
	}
	for _, c := range ok {
		code, no, err := ParseSceneRef(c.in)
		if err != nil || code != c.code || no != c.no {
			t.Errorf("%q => (%q,%d,%v)", c.in, code, no, err)
		}
	}
	for _, in := range []string{"greet@", "greet@v", "greet@1", "greet@v0", "greet@v-1", "greet@vx", "@v1", "greet@v1@v2", "greet@v99999999999"} {
		if _, _, err := ParseSceneRef(in); err == nil {
			t.Errorf("%q 应报错", in)
		}
	}
	if SceneRef("s", 0) != "s" || SceneRef("s", 3) != "s@v3" {
		t.Error("SceneRef")
	}
}
