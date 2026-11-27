package curseforge

import "testing"

func TestParseReference(t *testing.T) {
	cases := []struct {
		in   string
		want Reference
	}{
		{
			in:   "https://www.curseforge.com/minecraft/modpacks/society-sunlit-valley",
			want: Reference{Game: "minecraft", Category: "modpacks", Slug: "society-sunlit-valley"},
		},
		{
			in:   "https://www.curseforge.com/minecraft/modpacks/society-sunlit-valley/files/9792131",
			want: Reference{Game: "minecraft", Category: "modpacks", Slug: "society-sunlit-valley"},
		},
		{
			in:   "society-sunlit-valley",
			want: Reference{Game: "minecraft", Category: "modpacks", Slug: "society-sunlit-valley"},
		},
		{
			in:   "1093382",
			want: Reference{ModID: 1093382, HasID: true},
		},
	}
	for _, c := range cases {
		got, err := ParseReference(c.in)
		if err != nil {
			t.Fatalf("ParseReference(%q) error: %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("ParseReference(%q) = %+v, want %+v", c.in, got, c.want)
		}
	}
}

func TestServerPack(t *testing.T) {
	files := []File{
		{FileName: "readme.txt"},
		{FileName: "SERVER-PACK-Foo-1.0.zip"},
	}
	got, ok := ServerPack(files)
	if !ok || got.FileName != "SERVER-PACK-Foo-1.0.zip" {
		t.Fatalf("ServerPack = %+v, %v", got, ok)
	}
	if _, ok := ServerPack([]File{{FileName: "readme.txt"}}); ok {
		t.Fatal("ServerPack should not match a non-server file")
	}
}

func TestWithServerPack(t *testing.T) {
	files := []File{{HasServerPack: true}, {HasServerPack: false}, {HasServerPack: true}}
	if got := len(WithServerPack(files)); got != 2 {
		t.Fatalf("WithServerPack len = %d, want 2", got)
	}
}
