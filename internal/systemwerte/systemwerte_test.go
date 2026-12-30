package systemwerte

import (
	"strings"
	"testing"
)

func TestGruppen(t *testing.T) {
	g := gruppen([]prozess{
		{10, 1, "Wingvox.exe"}, {11, 10, "msedgewebview2.exe"}, {12, 11, "msedgewebview2.exe"},
		{20, 10, "ollama.exe"}, {21, 20, "ollama_llama_server.exe"}, {22, 20, "helfer.exe"},
		{30, 1, "SpaceFreelancer-Win64-Shipping.exe"}, {31, 30, "CrashReport.exe"},
		{40, 1, "msedgewebview2.exe"}, {50, 51, "a.exe"}, {51, 50, "b.exe"},
	}, 10, func(n string) bool { return strings.HasPrefix(n, "SpaceFreelancer") })
	for pid, soll := range map[uint32]string{10: wingvox, 11: wingvox, 12: wingvox, 20: ki, 21: ki, 22: ki, 30: spiel, 31: spiel, 40: "", 50: "", 51: ""} {
		if g[pid] != soll {
			t.Errorf("%d: %q statt %q", pid, g[pid], soll)
		}
	}
}

func TestInstanz(t *testing.T) {
	if pid, art := instanz("pid_1234_luid_0x00000000_0x0000D1B3_phys_0_eng_3_engtype_Compute_0"); pid != 1234 || art != "Compute_0" {
		t.Error(pid, art)
	}
	if pid, art := instanz("pid_88_luid_0x0_0x1_phys_0"); pid != 88 || art != "" {
		t.Error(pid, art)
	}
	if pid, _ := instanz("_Total"); pid != 0 {
		t.Error(pid)
	}
}

func TestNvidia(t *testing.T) {
	z := nvidia("65, 210.53, 98, [N/A], 2700\n40, 1, 1, 1, 1", []string{"grad", "watt", "auslastung", "takt", "speicher"})
	if len(z) != 4 || z["grad"] != 65.0 || z["watt"] != 210.53 || z["speicher"] != 2700.0 {
		t.Fatal(z)
	}
}
