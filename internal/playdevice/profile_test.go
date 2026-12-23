package playdevice

import (
	"strings"
	"testing"

	"github.com/ark3us/gplayapi-go"
)

func TestAndroid16Profile(t *testing.T) {
	d := pixel8(0)
	if d.Build.GetSdkVersion() != 36 || d.Build.VersionRelease != 16 {
		t.Errorf("default profile: sdk %d, Android %d", d.Build.GetSdkVersion(), d.Build.VersionRelease)
	}
	ua := userAgent(d)
	for _, want := range []string{"sdk=36", "platformVersionRelease=16", "model=Pixel 8", "supportedAbis=arm64-v8a;armeabi-v7a;armeabi)"} {
		if !strings.Contains(ua, want) {
			t.Errorf("user agent %q lacks %q", ua, want)
		}
	}
	if d14 := pixel8(14); d14.Build.GetSdkVersion() != 34 || !strings.Contains(userAgent(d14), "sdk=34") {
		t.Errorf("Android 14 profile: sdk %d", d14.Build.GetSdkVersion())
	}
	// The library's shared profile must stay untouched.
	if gplayapi.Pixel8.Build.GetSdkVersion() != 34 || len(gplayapi.Pixel8.Platforms) != 4 {
		t.Errorf("library profile was modified")
	}
}
