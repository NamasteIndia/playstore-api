package models

import (
	"reflect"
	"strconv"
	"strings"
)

type PlaystoreData struct {
	PackageID string `json:"packageID" shields:"Package ID"`
	Name      string `json:"name" shields:"Name"`
	Version   string `json:"version" shields:"Version"`
	// Set when the version came from Play's device API (see playdevice):
	// the build code a phone would install. Omitted when the device API is
	// off or its lookup failed, and version is then the web page's text.
	VersionCode         int64    `json:"versionCode,omitempty" shields:"Version Code"`
	Downloads           string   `json:"downloads" shields:"Downloads"`
	DownloadsExact      float64  `json:"downloadsExact" shields:"Downloads"`
	LastUpdated         string   `json:"lastUpdated" shields:"Last Updated On"`
	LaunchDate          string   `json:"launchDate" shields:"Launched On"`
	Developer           string   `json:"developer" shields:"Developer"`
	Description         string   `json:"description" shields:"Description"`
	Screenshots         []string `json:"screenshots" shields:"Screenshots"`
	Category            string   `json:"category" shields:"Category"`
	Logo                string   `json:"logo" shields:"Logo"`
	Banner              string   `json:"banner" shields:"Banner"`
	PrivacyPolicy       string   `json:"privacyPolicy" shields:"Privacy Policy"`
	LatestUpdateMessage string   `json:"latestUpdateMessage" shields:"Latest Update Message"`
	Website             string   `json:"website" shields:"Website"`
	SupportEmail        string   `json:"supportEmail" shields:"Support Email"`
	// The rest of Play's "App support" section ("About the developer").
	DeveloperAddress      string `json:"developerAddress" shields:"Developer Address"`
	DeveloperLegalName    string `json:"developerLegalName" shields:"Developer Legal Name"`
	DeveloperLegalEmail   string `json:"developerLegalEmail" shields:"Developer Legal Email"`
	DeveloperLegalAddress string `json:"developerLegalAddress" shields:"Developer Legal Address"`
	DeveloperPhone        string `json:"developerPhone" shields:"Developer Phone"`
	Rating                string `json:"rating" shields:"Rating"`
	NoOfUsersRated        string `json:"noOfUsersRated" shields:"# of users rated"`
}

func NewPlaystoreData(packageID string, data []interface{}) *PlaystoreData {
	latestUpdateMessage := ""
	if val, ok := getAttributeFromData[map[string]interface{}](data, 1, 2, 112)["145"]; ok && val != nil {
		if v, ok := val.([]interface{}); ok {
			latestUpdateMessage = getAttributeFromData[string](v, 1, 1)
		}
	}
	if latestUpdateMessage == "" {
		latestUpdateMessage = getAttributeFromData[string](data, 1, 2, 144, 1, 1)
	}

	lastUpdated := ""
	if val, ok := getAttributeFromData[map[string]interface{}](data, 1, 2, 112)["146"]; ok && val != nil {
		if v, ok := val.([]interface{}); ok {
			lastUpdated = getAttributeFromData[string](v, 0, 0)
		}
	}
	if lastUpdated == "" {
		lastUpdated = getAttributeFromData[string](data, 1, 2, 145, 0, 0)
	}

	version := ""
	if val, ok := getAttributeFromData[map[string]interface{}](data, 1, 2, 112)["141"]; ok && val != nil {
		if v, ok := val.([]interface{}); ok {
			version = getAttributeFromData[string](v, 0, 0, 0)
		}
	}
	if version == "" {
		version = getAttributeFromData[string](data, 1, 2, 140, 0, 0, 0)
	}

	return &PlaystoreData{
		PackageID:           packageID,
		LaunchDate:          getAttributeFromData[string](data, 1, 2, 10, 0),
		Name:                getAttributeFromData[string](data, 1, 2, 0, 0),
		Category:            getAttributeFromData[string](data, 1, 2, 79, 0, 0, 0),
		Developer:           getAttributeFromData[string](data, 1, 2, 37, 0),
		Description:         getAttributeFromData[string](data, 1, 2, 72, 0, 1),
		Downloads:           getAttributeFromData[string](data, 1, 2, 13, 0),
		Logo:                getAttributeFromData[string](data, 1, 2, 95, 0, 3, 2),
		Banner:              getAttributeFromData[string](data, 1, 2, 96, 0, 3, 2),
		PrivacyPolicy:       getAttributeFromData[string](data, 1, 2, 99, 0, 5, 2),
		LatestUpdateMessage: latestUpdateMessage,
		LastUpdated:         lastUpdated,
		Version:             version,
		Website:             getAttributeFromData[string](data, 1, 2, 69, 0, 5, 2),
		SupportEmail:        getAttributeFromData[string](data, 1, 2, 69, 1, 0),
		// Same ds:5 paths as the google-play-scraper projects (JS and Python).
		DeveloperAddress:      oneLine(getAttributeFromData[string](data, 1, 2, 69, 2, 0)),
		DeveloperLegalName:    getAttributeFromData[string](data, 1, 2, 69, 4, 0),
		DeveloperLegalEmail:   getAttributeFromData[string](data, 1, 2, 69, 4, 1, 0),
		DeveloperLegalAddress: oneLine(getAttributeFromData[string](data, 1, 2, 69, 4, 2, 0)),
		DeveloperPhone:        getAttributeFromData[string](data, 1, 2, 69, 4, 3),
		Screenshots:           parseScreenshots(data),
		DownloadsExact:        getAttributeFromData[float64](data, 1, 2, 13, 2),
		Rating:                getAttributeFromData[string](data, 1, 2, 51, 0, 0),
		NoOfUsersRated:        getAttributeFromData[string](data, 1, 2, 51, 2, 0),
	}
}

func (p *PlaystoreData) GetField(key string) (string, string) {
	val := reflect.ValueOf(*p)
	for i := 0; i < val.Type().NumField(); i++ {
		if !strings.EqualFold(key, val.Type().Field(i).Tag.Get("json")) {
			continue
		}
		label := val.Type().Field(i).Tag.Get("shields")
		field := val.Field(i)
		switch field.Kind() {
		case reflect.String:
			return label, field.String()
		case reflect.Int64:
			return label, strconv.FormatInt(field.Int(), 10)
		case reflect.Float64:
			return label, strconv.FormatFloat(field.Float(), 'f', -1, 64)
		case reflect.Slice:
			if field.Type().Elem().Kind() == reflect.String {
				parts := make([]string, 0, field.Len())
				for j := 0; j < field.Len(); j++ {
					parts = append(parts, field.Index(j).String())
				}
				return label, strings.Join(parts, ", ")
			}
			return "", ""
		}
		return "", ""
	}
	return "", ""
}

// oneLine joins a multi-line postal address with ", ".
func oneLine(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == '\r' })
	out := parts[:0]
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, ", ")
}

func getAttributeFromData[T any](data []interface{}, indices ...int) T {
	var currentData []interface{} = data
	var zero T
	for i, index := range indices {
		if currentData == nil || index >= len(currentData) || currentData[index] == nil {
			return zero
		}
		if i+1 == len(indices) {
			// Checked: an upstream shape change (number where a string is
			// expected, or vice versa) yields the zero value instead of
			// panicking inside the request path.
			v, ok := currentData[index].(T)
			if !ok {
				return zero
			}
			return v
		}
		next, ok := currentData[index].([]interface{})
		if !ok {
			return zero
		}
		currentData = next
	}
	return zero
}

// nestedSlice indexes v as a []interface{} element at index, reporting
// failure instead of panicking when upstream data deviates from the expected
// shape.
func nestedSlice(v interface{}, index int) ([]interface{}, bool) {
	s, ok := v.([]interface{})
	if !ok || index >= len(s) {
		return nil, false
	}
	t, ok := s[index].([]interface{})
	return t, ok
}

func parseScreenshots(data []interface{}) []string {
	var screenshots []string

	l1, ok := nestedSlice(data, 1)
	if !ok {
		return screenshots
	}
	l2, ok := nestedSlice(l1, 2)
	if !ok {
		return screenshots
	}
	l78, ok := nestedSlice(l2, 78)
	if !ok {
		return screenshots
	}
	l0, ok := nestedSlice(l78, 0)
	if !ok {
		return screenshots
	}
	for _, item := range l0 {
		i3, ok := nestedSlice(item, 3)
		if !ok || len(i3) <= 2 {
			continue
		}
		if screenshot, ok := i3[2].(string); ok {
			screenshots = append(screenshots, screenshot)
		}
	}

	return screenshots
}

// CompareVersions orders two version names by their runs of digits, so
// "2.4.10" > "2.4.9" and "v2026.12.18" > "2026.12.15". A name that runs out
// of numbers first is the older one when the rest are equal ("1.2" < "1.2.1").
// It returns -1, 0 or 1.
func CompareVersions(a, b string) int {
	na, nb := versionNumbers(a), versionNumbers(b)
	for i := 0; i < len(na) || i < len(nb); i++ {
		var x, y string
		if i < len(na) {
			x = na[i]
		}
		if i < len(nb) {
			y = nb[i]
		}
		if c := compareDigits(x, y); c != 0 {
			return c
		}
	}
	return 0
}

func versionNumbers(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r < '0' || r > '9' })
}

// compareDigits compares two digit strings numerically, of any length; an
// absent part ("") counts below any present one, even "0".
func compareDigits(x, y string) int {
	if x == "" || y == "" {
		switch {
		case x == y:
			return 0
		case x == "":
			return -1
		default:
			return 1
		}
	}
	x, y = strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0")
	if len(x) != len(y) {
		if len(x) < len(y) {
			return -1
		}
		return 1
	}
	return strings.Compare(x, y)
}
