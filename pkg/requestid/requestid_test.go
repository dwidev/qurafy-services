package requestid

import (
	"testing"

	"github.com/google/uuid"
)

// TestResolve_ValidUUIDIsKept menutup janji utama: id yang sudah UUID diteruskan
// apa adanya, sehingga id yang klien pilih adalah id yang tersimpan.
func TestResolve_ValidUUIDIsKept(t *testing.T) {
	original := uuid.NewString()

	got := Resolve(&original)
	if got != original {
		t.Errorf("valid UUID harus dipertahankan: mau %s, dapat %s", original, got)
	}
}

// TestResolve_BlankYieldsFreshUUID: klien tidak meminta idempotensi, jadi tiap
// panggilan menghasilkan id baru yang berbeda.
func TestResolve_BlankYieldsFreshUUID(t *testing.T) {
	blank := "   "

	first := Resolve(&blank)
	second := Resolve(&blank)

	if first == second {
		t.Errorf("nilai kosong harus menghasilkan id baru tiap panggilan, dapat sama: %s", first)
	}
	if _, err := uuid.Parse(first); err != nil {
		t.Errorf("id yang dihasilkan harus UUID valid, dapat %s: %v", first, err)
	}
}

func TestResolve_NilYieldsFreshUUID(t *testing.T) {
	first := Resolve(nil)
	second := Resolve(nil)

	if first == second {
		t.Errorf("nil harus menghasilkan id baru tiap panggilan, dapat sama: %s", first)
	}
	if _, err := uuid.Parse(first); err != nil {
		t.Errorf("id yang dihasilkan harus UUID valid, dapat %s: %v", first, err)
	}
}

// TestResolve_NonUUIDIsHashedDeterministically adalah inti perbaikan: kunci non
// UUID (mis. timestamp epoch milidetik dari mobile) dipetakan ke UUID yang sama
// setiap kali, sehingga retry tetap idempoten alih-alih kehilangan idempotensi.
func TestResolve_NonUUIDIsHashedDeterministically(t *testing.T) {
	raw := "1789119030579" // 13-digit Unix millisecond, seperti yang dikirim mobile

	first := Resolve(&raw)
	second := Resolve(&raw)

	if first != second {
		t.Errorf("kunci non-UUID harus deterministik: %s != %s", first, second)
	}
	if _, err := uuid.Parse(first); err != nil {
		t.Errorf("hasil hash harus UUID valid, dapat %s: %v", first, err)
	}
}

// TestResolve_DifferentKeysDiffer: dua kunci berbeda tidak boleh bertabrakan.
func TestResolve_DifferentKeysDiffer(t *testing.T) {
	a := "retry-alpha"
	b := "retry-beta"

	if Resolve(&a) == Resolve(&b) {
		t.Error("kunci berbeda harus menghasilkan id berbeda")
	}
}

// TestCanonical menutup pertanyaan sisi penyimpanan: nilai kosong dilaporkan
// false (tak ada yang disimpan); nilai non-UUID di-hash, tidak pernah dibuang.
func TestCanonical(t *testing.T) {
	t.Run("blank reports false", func(t *testing.T) {
		if _, ok := Canonical("   "); ok {
			t.Error("nilai kosong harus melaporkan false")
		}
	})

	t.Run("valid UUID normalized and true", func(t *testing.T) {
		original := uuid.NewString()
		got, ok := Canonical(original)
		if !ok || got != original {
			t.Errorf("UUID valid: mau (%s, true), dapat (%s, %v)", original, got, ok)
		}
	})

	t.Run("non-UUID is hashed, never dropped", func(t *testing.T) {
		got, ok := Canonical("1789119030579")
		if !ok {
			t.Fatal("kunci non-UUID tidak boleh dilaporkan false; ia harus di-hash")
		}
		if _, err := uuid.Parse(got); err != nil {
			t.Errorf("hasil hash harus UUID valid, dapat %s: %v", got, err)
		}
	})
}
