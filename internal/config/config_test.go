package config

import "testing"

func TestPlayDeviceAccountsInOrder(t *testing.T) {
	t.Setenv("PLAY_DEVICE_EMAIL", "in@example.com")
	t.Setenv("PLAY_DEVICE_AAS_TOKEN", "aas_et/in")
	t.Setenv("PLAY_DEVICE_EMAIL_2", "half@example.com") // no token: skipped
	t.Setenv("PLAY_DEVICE_EMAIL_3", "us@example.com")
	t.Setenv("PLAY_DEVICE_AAS_TOKEN_3", "aas_et/us")
	got := playDeviceAccounts()
	want := []PlayDeviceAccount{{"in@example.com", "aas_et/in"}, {"us@example.com", "aas_et/us"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
