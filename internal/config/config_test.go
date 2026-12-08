package config

import "testing"

func TestAllowSaveLoad(t *testing.T) {
	dir := t.TempDir()
	cfg, err := Load(dir)
	if err != nil || cfg.Allowed("a") {
		t.Fatalf("empty config allows: %+v, %v", cfg, err)
	}
	if !cfg.Add(Chat{ID: "a", Name: "Ali"}) || cfg.Add(Chat{ID: "a", Name: "Ali B"}) {
		t.Fatal("add reported the wrong result")
	}
	if err := Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil || len(got.Chats) != 1 || got.Chats[0].Name != "Ali B" || !got.Allowed("a") || got.Allowed("b") {
		t.Fatalf("load = %+v, %v", got, err)
	}
	got.All = true
	if !got.Allowed("b") {
		t.Fatal("all does not allow every chat")
	}
}
