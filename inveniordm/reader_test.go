package inveniordm_test

import (
	"encoding/json/v2"
	"fmt"
	"testing"
	"time"

	"github.com/front-matter/commonmeta/inveniordm"
	"golang.org/x/time/rate"
)

func TestGet(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		host string
		id   string
		want string
	}{
		{host: "zenodo.org", id: "8173303", want: "ARCHIVE - 11 July 2023 (Day 2) CERN – NASA Open Science Summit Sketch Notes"},
		{host: "rogue-scholar.org", id: "42jxf-4yd62", want: "OpenRef and bioGUID"},
	}
	for _, tc := range testCases {
		client := inveniordm.NewClient(nil, tc.host)
		got, err := inveniordm.Get(tc.id, client)
		if err != nil {
			t.Errorf("Get(%s, %s): error %v", tc.host, tc.id, err)
			continue
		}
		if tc.want != got.Metadata.Title {
			t.Errorf("Get(%s, %s): want %v, got %v", tc.host, tc.id, tc.want, got.Metadata.Title)
		}
		data, err := inveniordm.Fetch(tc.id, false, client)
		if err != nil || tc.want != data.Title {
			t.Errorf("Fetch(%s, %s): want %v, got %v, error %v", tc.host, tc.id, tc.want, data.Title, err)
		}
	}
}

// func ExampleSearchByDOI() {
// 	s, _ := inveniordm.SearchByDOI("https://doi.org/10.59350/k0746-rsc44", "rogue-scholar.org")
// 	fmt.Println(s)
// 	// Output:
// 	// [xm2mv-r7378]
// }

func ExampleSearchBySlug() {
	host := "rogue-scholar.org"
	rl := rate.NewLimiter(rate.Every(10*time.Second), 100)
	client := inveniordm.NewClient(rl, host)
	s, _ := inveniordm.SearchBySlug("naturalSciences", "subject", client)
	fmt.Println(s)
	// Output:
	// f04b2ef6-257d-4aa1-8fcb-83039a3a9471
}

func TestVocabularyValue(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ in, want string }{
		{in: `"Ghost"`, want: "Ghost"},
		{in: `{"id":"Ghost","title":{"en":"Ghost"}}`, want: "Ghost"},
	} {
		var got inveniordm.VocabularyValue
		if err := json.Unmarshal([]byte(tc.in), &got); err != nil || string(got) != tc.want {
			t.Errorf("Unmarshal(%s): want %q, got %q, error %v", tc.in, tc.want, got, err)
		}
	}
}

func TestSearchByType(t *testing.T) {
	t.Parallel()
	client := inveniordm.NewClient(nil, "rogue-scholar.org")
	blogs, err := inveniordm.SearchByType("blog", "", client)
	if err != nil || len(blogs) == 0 {
		t.Errorf("SearchByType(blog): got %d communities, error %v", len(blogs), err)
	}
}

func ExampleGetCommunityLogo() {
	client := inveniordm.NewClient(nil, "rogue-scholar.org")
	logo, _ := inveniordm.GetCommunityLogo("front_matter", client)
	fmt.Println(len(logo))
	// Output:
	// 4026
}
