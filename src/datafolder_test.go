package main

import (
	"os"
	"path/filepath"
	"testing"
)

// 98f7f601a 부터 게임이 정하는 데이터 폴더(scripts/data_folder.gd)와 같은 곳을 고르는지
func TestGameDataDirOneFolder(t *testing.T) {
	newPck := os.Getenv("XA_PCK98")  // 98f7f601a 의 XenoAtlas.pck
	oldPck := os.Getenv("XA_PCK220") // 22071d0e1 의 XenoAtlas.pck
	if newPck == "" || oldPck == "" {
		t.Skip("XA_PCK98/XA_PCK220 없음")
	}
	t.Setenv("ATLAS_DATA_DIR", "")
	t.Setenv("ATLAS_ONE_FOLDER", "")
	mk := func(pck string) (game, user string) {
		root := t.TempDir()
		game = filepath.Join(root, "XenoAtlas")
		os.MkdirAll(game, 0o755)
		os.WriteFile(filepath.Join(game, "XenoAtlas.exe"), []byte("x"), 0o644)
		os.Symlink(pck, filepath.Join(game, "XenoAtlas.pck"))
		compat := filepath.Join(root, "compat")
		t.Setenv("STEAM_COMPAT_DATA_PATH", compat)
		user = filepath.Join(compat, "pfx", "drive_c", "users", "steamuser", "AppData", "Roaming", "XenoAtlas")
		os.MkdirAll(user, 0o755)
		return
	}
	fill := func(d string) { os.MkdirAll(filepath.Join(d, "mods"), 0o755) }
	check := func(name, got, want string) {
		if got != want {
			t.Errorf("%s: %q, 기대 %q", name, got, want)
		}
	}
	oneFolderSeen = map[string]bool{}

	g, u := mk(newPck)
	check("새로 시작", gameDataDir(g, true), filepath.Join(g, "data"))

	g, u = mk(newPck)
	fill(filepath.Join(u, "data"))
	check("사용자 폴더에 데이터(옮기기 전)", gameDataDir(g, true), filepath.Join(u, "data"))

	g, u = mk(newPck)
	fill(filepath.Join(u, "data"))
	fill(filepath.Join(g, "data"))
	check("게임 폴더 옆에 데이터", gameDataDir(g, true), filepath.Join(g, "data"))

	g, u = mk(newPck)
	fill(filepath.Join(u, "data"))
	os.MkdirAll(filepath.Join(g, "data"), 0o755)
	os.WriteFile(filepath.Join(g, "data", "MOVED_TO_THE_GAME_FOLDER.txt"), []byte("x"), 0o644)
	check("옮겼음 쪽지만 있음", gameDataDir(g, true), filepath.Join(u, "data"))

	g, u = mk(newPck)
	other := filepath.Join(filepath.Dir(g), "elsewhere")
	fill(other)
	fill(filepath.Join(u, "data"))
	os.WriteFile(filepath.Join(u, "data_folder.txt"), []byte("# x\ndata Z:"+filepath.ToSlash(other)+"\n"), 0o644)
	check("지난번 폴더(프로톤 경로)", gameDataDir(g, true), other)

	g, u = mk(newPck)
	t.Setenv("ATLAS_ONE_FOLDER", "0")
	check("ATLAS_ONE_FOLDER=0", gameDataDir(g, true), filepath.Join(u, "data"))
	t.Setenv("ATLAS_ONE_FOLDER", "")

	g, u = mk(oldPck)
	fill(filepath.Join(g, "data"))
	check("예전 빌드는 사용자 폴더", gameDataDir(g, true), filepath.Join(u, "data"))
}
