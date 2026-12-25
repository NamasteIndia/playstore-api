package playdevice

import (
	"strconv"
	"strings"

	"github.com/ark3us/gplayapi-go"
	"github.com/ark3us/gplayapi-go/gpproto"
	"google.golang.org/protobuf/proto"
)

// Android builds a Pixel 8 can report. Play picks the build it serves by the
// device's SDK level among other things: an app whose newest release needs a
// newer Android than the device has is served its previous release instead.
var androidBuilds = map[int]struct {
	sdk     int32
	buildID string
}{
	14: {34, "AP1A.240405.002.B1"},
	16: {36, "BP3A.251005.004"},
}

const defaultAndroid = 16

// pixel8 is a Pixel 8 (arm64) on the given Android version, with a US SIM and
// time zone so Play sees no mismatch with the store country. The library's
// profile carries an Italian SIM, and it also lists x86_64, which no Pixel has.
func pixel8(android int) *gplayapi.DeviceInfo {
	b, ok := androidBuilds[android]
	if !ok {
		android, b = defaultAndroid, androidBuilds[defaultAndroid]
	}
	dev := *gplayapi.Pixel8
	build := proto.Clone(gplayapi.Pixel8.Build.AndroidBuildProto).(*gpproto.AndroidBuildProto)
	build.SdkVersion = proto.Int32(b.sdk)
	build.Id = proto.String(b.buildID)
	dev.Build = &gplayapi.DeviceBuildInfo{AndroidBuildProto: build, VersionRelease: android}
	dev.Platforms = []string{"arm64-v8a", "armeabi-v7a", "armeabi"}
	dev.SimOperator, dev.CellOperator, dev.TimeZone = "310260", "310260", "America/New_York"
	return &dev
}

// arm32 is the same phone reporting only a 32-bit processor, so Play answers
// with the armeabi-v7a build of an app.
func arm32(android int) *gplayapi.DeviceInfo {
	dev := pixel8(android)
	dev.Platforms = []string{"armeabi-v7a", "armeabi"}
	return dev
}

// userAgent is the Play Store app's user agent for this device. The library's
// own hard-codes sdk=34, which would contradict an Android 16 profile.
func userAgent(d *gplayapi.DeviceInfo) string {
	b := d.Build
	params := []string{
		"api=3",
		"versionCode=84661630",
		"sdk=" + strconv.Itoa(int(b.GetSdkVersion())),
		"device=" + b.GetDevice(),
		"hardware=" + b.GetDevice(),
		"product=" + b.GetProduct(),
		"platformVersionRelease=" + strconv.Itoa(b.VersionRelease),
		"model=" + b.GetModel(),
		"buildId=" + b.GetId(),
		"isWideScreen=0",
		"supportedAbis=" + strings.Join(d.Platforms, ";"),
	}
	return "Android-Finsky/46.6.16-31 [0] [PR] 820456123 (" + strings.Join(params, ",") + ")"
}
