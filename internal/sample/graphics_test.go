package sample

import (
	"math"
	"testing"
)

func TestGraphics(t *testing.T) {
	const card = "_luid_0x00000000_0x0000C85A_phys_0_eng_"
	all := []process{{id: 7, name: "game"}, {id: 8, name: "browser"}, {id: 9, name: "idle"}}
	got := graphics(map[string]float64{
		"pid_7" + card + "0_engtype_3D": 70, "pid_8" + card + "0_engtype_3D": 25, // together 95 % of the engine that draws
		"pid_8" + card + "2_engtype_VideoDecode": 40, "pid_7" + card + "1_engtype_Copy": 5,
		"nonsense": 99,
	}, all)
	if math.Abs(got-0.95) > 1e-9 || math.Abs(all[0].gpu-0.70) > 1e-9 || math.Abs(all[1].gpu-0.25) > 1e-9 || all[2].gpu != 0 {
		t.Errorf("%v %+v", got, all)
	}
	if got := graphics(nil, all); got != 0 || all[0].gpu != 0 {
		t.Errorf("no engines: %v %+v", got, all)
	}
}
