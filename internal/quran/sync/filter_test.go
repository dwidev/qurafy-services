package sync

import "testing"

func TestBuildFilterIsDeterministic(t *testing.T) {
	// Urutan masukan berbeda, hash harus sama. Kalau tidak, worker akan
	// bootstrap ulang setiap kali urutan baris database berubah.
	a := BuildFilter([]Subscription{
		{ResourceGroup: "mushafs", ResourceID: "2"},
		{ResourceGroup: "quran_core", ResourceID: "1"},
	})
	b := BuildFilter([]Subscription{
		{ResourceGroup: "quran_core", ResourceID: "1"},
		{ResourceGroup: "mushafs", ResourceID: "2"},
	})

	if a.Hash != b.Hash {
		t.Fatalf("hash berbeda untuk daftar yang sama: %s vs %s", a.Hash, b.Hash)
	}
	if a.String() != b.String() {
		t.Fatalf("string berbeda: %s vs %s", a.String(), b.String())
	}
	if a.String() != "mushafs:2,quran_core:1" {
		t.Fatalf("urutan kanonik salah: %s", a.String())
	}
}

func TestBuildFilterDetectsChange(t *testing.T) {
	before := BuildFilter([]Subscription{{ResourceGroup: "quran_core", ResourceID: "1"}})
	after := BuildFilter([]Subscription{
		{ResourceGroup: "quran_core", ResourceID: "1"},
		{ResourceGroup: "mushafs", ResourceID: "2"},
	})

	if before.Hash == after.Hash {
		t.Fatal("hash harus berubah saat daftar resource berubah")
	}
}

func TestBuildFilterDoesNotMutateInput(t *testing.T) {
	input := []Subscription{
		{ResourceGroup: "z", ResourceID: "1"},
		{ResourceGroup: "a", ResourceID: "2"},
	}
	_ = BuildFilter(input)

	if input[0].ResourceGroup != "z" {
		t.Fatal("BuildFilter mengubah slice pemanggil")
	}
}

func TestNeedsBootstrap(t *testing.T) {
	filter := BuildFilter([]Subscription{{ResourceGroup: "quran_core", ResourceID: "1"}})
	token := "tok"

	cases := []struct {
		name  string
		state State
		want  bool
	}{
		{name: "belum pernah sync", state: State{}, want: true},
		{name: "token kosong", state: State{SyncToken: ptr(""), FilterHash: filter.Hash}, want: true},
		{name: "filter berubah", state: State{SyncToken: &token, FilterHash: "lain"}, want: true},
		{name: "lanjut inkremental", state: State{SyncToken: &token, FilterHash: filter.Hash}, want: false},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := NeedsBootstrap(testCase.state, filter); got != testCase.want {
				t.Fatalf("NeedsBootstrap = %v, mau %v", got, testCase.want)
			}
		})
	}
}

func TestParseSubscription(t *testing.T) {
	cases := []struct {
		spec    string
		wantErr bool
	}{
		{spec: "quran_core:1"},
		{spec: "word_by_word_translations:100"},
		{spec: "tanpa-titik-dua", wantErr: true},
		{spec: ":1", wantErr: true},
		{spec: "quran_core:", wantErr: true},
	}

	for _, testCase := range cases {
		t.Run(testCase.spec, func(t *testing.T) {
			_, err := ParseSubscription(testCase.spec)
			if (err != nil) != testCase.wantErr {
				t.Fatalf("err = %v, mauErr %v", err, testCase.wantErr)
			}
		})
	}
}

func TestParseSubscriptionSplitsOnLastColon(t *testing.T) {
	sub, err := ParseSubscription("group:with:colon:7")
	if err != nil {
		t.Fatal(err)
	}
	if sub.ResourceGroup != "group:with:colon" || sub.ResourceID != "7" {
		t.Fatalf("hasil salah: %+v", sub)
	}
}

func ptr(s string) *string { return &s }
