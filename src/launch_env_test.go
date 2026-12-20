package main

import (
	"strings"
	"testing"
)

func TestKoEnvSwitches(t *testing.T) {
	sh := linuxLauncher("XenoAtlas-Korean", true, "4cb1cd0059468803", true)
	bat := winLauncher("XenoAtlas-Korean", true, "4cb1cd0059468803")
	for _, k := range append([]string{"ATLAS_UPDATE_ENGINE"}, koSameAs98...) {
		if !strings.Contains(sh, "export "+k+"=\"${"+k+":-0}\"") {
			t.Errorf(".sh 에 %s 없음", k)
		}
		if !strings.Contains(bat, "if not defined "+k+" set \""+k+"=0\"") {
			t.Errorf(".bat 에 %s 없음", k)
		}
	}
	t.Setenv("ATLAS_LANG_PLACE_TITLES", "1")
	for _, e := range koEnvOff() {
		if strings.HasPrefix(e, "ATLAS_LANG_PLACE_TITLES=") {
			t.Errorf("사용자가 정한 값을 덮어씀")
		}
	}
}
