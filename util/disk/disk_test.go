package disk

import "testing"

func TestOf(t *testing.T) {
	u, err := Of(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if up, err := Of(u.Mount); err != nil || up.ID != u.ID {
		t.Errorf("mount %q: %+v %v", u.Mount, up, err)
	}
	if u.ID == "" || u.Total <= 0 || u.Free < 0 || u.Free > u.Total {
		t.Fatalf("usage %+v", u)
	}
}
