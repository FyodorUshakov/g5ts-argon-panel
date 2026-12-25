package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestThemeStoreRegistryAndLazyAssets(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "theme.json")
	themesDir := filepath.Join(dir, "themes")

	ts := NewThemeStore(statePath, themesDir)
	v := ts.PublicView()

	if v.ActiveID != "minimal" || !v.ApplyAccent || v.Active.Primary != "#5e72e4" {
		t.Fatalf("expected default minimal #5e72e4 with apply_accent=true, got active=%+v apply_accent=%v", v.Active, v.ApplyAccent)
	}
	if v.Active.HasImage || v.Active.ImageURL != "" {
		t.Fatalf("expected minimal default to have no image, got %+v", v.Active)
	}
	if err := os.WriteFile(filepath.Join(themesDir, "yu.webp"), []byte("RIFFxxxxWEBP"), 0644); err != nil {
		t.Fatal(err)
	}
	vYu, err := ts.Update("yu", "", nil)
	if err != nil {
		t.Fatalf("Update yu failed: %v", err)
	}
	if !vYu.Active.HasImage || !strings.HasPrefix(vYu.Active.ImageURL, "/themes/yu.webp?v=") {
		t.Fatalf("expected external yu.webp auto-detected, got %+v", vYu.Active)
	}
	v = vYu
	if len(v.Themes) != 11 {
		t.Fatalf("expected 11 themes (yu + junwei + minghe + si + minimal + 6 reserved Sui), got %d", len(v.Themes))
	}

	wantHex := map[string]string{
		"yu":      "#b8292f",
		"junwei":  "#3f5e5c",
		"minghe":  "#a36e12",
		"si":      "#367d4a",
		"minimal": "#5e72e4",
		"shuo":    "#7c5338",
		"wang":    "#4f5560",
		"ling":    "#3b7aa3",
		"shu":     "#7a8438",
		"nian":    "#d13b2c",
		"xi":      "#2f6f68",
	}
	for _, th := range v.Themes {
		if wantHex[th.ID] != th.Primary {
			t.Fatalf("theme %s primary=%s want %s", th.ID, th.Primary, wantHex[th.ID])
		}
		if th.ID != "yu" && th.HasImage {
			t.Fatalf("expected theme %s to have no image initially", th.ID)
		}
		if th.ID == "junwei" || th.ID == "minghe" || th.ID == "si" {
			if th.FitMode != "cover" || th.IsReserved {
				t.Fatalf("expected %s default cover and not reserved, got %+v", th.ID, th)
			}
		}
		if th.ID == "shuo" && th.FitMode != "cover" {
			t.Fatalf("expected shuo default cover, got %+v", th)
		}
		if th.Group == "sui_reserved" && !th.IsReserved {
			t.Fatalf("expected reserved Sui theme %s to have IsReserved=true without image", th.ID)
		}
	}

	// Drop junwei.webp and switch to junwei with apply_accent=false
	if err := os.WriteFile(filepath.Join(themesDir, "junwei.webp"), []byte("RIFFxxxxWEBP"), 0644); err != nil {
		t.Fatal(err)
	}
	vJun, err := ts.Update("junwei", "", boolPtr(false))
	if err != nil {
		t.Fatalf("Update junwei failed: %v", err)
	}
	if vJun.ActiveID != "junwei" || vJun.ApplyAccent || vJun.Active.FitMode != "cover" || !vJun.Active.HasImage || !strings.HasPrefix(vJun.Active.ImageURL, "/themes/junwei.webp?v=") {
		t.Fatalf("unexpected junwei view: active=%+v apply_accent=%v", vJun.Active, vJun.ApplyAccent)
	}

	// Reload from disk -> active_id=junwei and apply_accent=false persist
	tsReload := NewThemeStore(statePath, themesDir)
	vReload := tsReload.PublicView()
	if vReload.ActiveID != "junwei" || vReload.ApplyAccent {
		t.Fatalf("expected persisted junwei with apply_accent=false, got active=%s apply_accent=%v", vReload.ActiveID, vReload.ApplyAccent)
	}

	// Switch to reserved "ling" with "cover" mode and apply_accent=true
	v2, err := tsReload.Update("ling", "cover", boolPtr(true))
	if err != nil {
		t.Fatalf("Update ling failed: %v", err)
	}
	if v2.ActiveID != "ling" || !v2.ApplyAccent || v2.Active.FitMode != "cover" || v2.Active.HasImage || !v2.Active.IsReserved {
		t.Fatalf("unexpected ling state before image drop: %+v", v2.Active)
	}

	// Drop ling.webp into themesDir -> auto-detected & auto-promoted out of reserved without restart
	if err := os.WriteFile(filepath.Join(themesDir, "ling.webp"), []byte("RIFFxxxxWEBP"), 0644); err != nil {
		t.Fatal(err)
	}
	v3 := tsReload.PublicView()
	if !v3.Active.HasImage || !strings.HasPrefix(v3.Active.ImageURL, "/themes/ling.webp?v=") || v3.Active.IsReserved {
		t.Fatalf("expected ling.webp auto-detected and promoted, got %+v", v3.Active)
	}

	// Reload from disk -> active_id and per-character fit_mode persist
	ts2 := NewThemeStore(statePath, themesDir)
	v4 := ts2.PublicView()
	if v4.ActiveID != "ling" || v4.Active.FitMode != "cover" || !v4.ApplyAccent {
		t.Fatalf("expected persisted ling/cover/apply_accent=true after reload, got %+v apply=%v", v4.Active, v4.ApplyAccent)
	}

	// Path traversal MUST be rejected
	if _, ok := ts2.ResolveAssetPath("../theme.json"); ok {
		t.Fatal("path traversal must be blocked")
	}
	if _, ok := ts2.ResolveAssetPath("ling.webp"); !ok {
		t.Fatal("valid ling.webp should resolve")
	}
	if _, ok := ts2.ResolveAssetPath("junwei.webp"); !ok {
		t.Fatal("valid junwei.webp should resolve")
	}
}
