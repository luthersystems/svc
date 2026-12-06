// Copyright © 2026 Luther Systems, Ltd. All right reserved.

package hbs

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/require"
)

// format-phone-gb runs inside substrate's chaincode, so what it returns is
// part of a transaction's result. Its answer comes from phonenumbers'
// numbering data, which changes in almost every release: from v1.0.75 (May
// 2022) to v1.8.1 (July 2026), 22 newly allocated UK number ranges went from
// printing as typed to printing formatted. No number that already printed
// formatted changed format. A version bump is therefore a chaincode change
// and is made by hand (Dependabot ignores phonenumbers, security updates
// included: the Security workflow's govulncheck reports an advisory, and the
// fix is made by hand too). These tests fail on any bump, so whoever makes
// one sees what changed and updates them on purpose. A bump that changes
// any output also bumps Version (version.go), which operators compare
// across peers. substrate, whose chaincode is where this matters, pins the
// same release in its own go.mod and checks it with its own test, since
// minimal version selection makes svc's requirement only a minimum there.

// phoneNumbersVersion is the phonenumbers release these golden values were
// taken from.
const phoneNumbersVersion = "v1.8.1"

// TestPhoneNumbersVersion fails first on a bump, with the reason, before the
// golden tests below report which outputs moved.
func TestPhoneNumbersVersion(t *testing.T) {
	bi, ok := debug.ReadBuildInfo()
	require.True(t, ok, "no build info in the test binary")
	for _, m := range bi.Deps {
		if m.Path != "github.com/nyaruka/phonenumbers" {
			continue
		}
		v := m.Version
		if r := m.Replace; r != nil {
			// A fork at the same tag can carry other data, and a local
			// directory has no version: neither is the pinned release.
			require.Equal(t, m.Path, r.Path,
				"phonenumbers is replaced by %s %s; pin the upstream release instead", r.Path, r.Version)
			v = r.Version
		}
		require.Equal(t, phoneNumbersVersion, v,
			"phonenumbers moved: format-phone-gb's output is consensus-visible in substrate. "+
				"Treat the bump as a chaincode change: check the golden tests in this file, "+
				"update phoneNumbersVersion and the golden values, and bump Version (version.go) "+
				"if any output changed.")
		return
	}
	t.Fatal("phonenumbers is not in the test binary's dependencies")
}

// TestFormatPhoneGBGolden holds the output for inputs of each shape a
// template passes: national and international forms, punctuation, tel:
// URIs, extensions, Crown Dependency numbers (they share +44, so a valid
// one prints in national form like a GB number), other countries, vanity
// letters, non-ASCII digits, and the ranges that became valid in past
// releases.
func TestFormatPhoneGBGolden(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"02079460958", "020 7946 0958"},
		{"+44 20 7946 0958", "020 7946 0958"},
		{"0044 20 7946 0958", "020 7946 0958"},
		{"(020) 7946-0958", "020 7946 0958"},
		{"020.7946.0958", "020 7946 0958"},
		{"07700900123", "07700900123"},
		{"+447700900123", "+447700900123"},
		{"07700 900123 ext 12", "07700 900123 ext 12"},
		{"07700900123 x12", "07700900123 x12"},
		{"07700900123#12", "07700900123#12"},
		{"tel:+44-20-7946-0958", "020 7946 0958"},
		{"tel:020-7946-0958;phone-context=+44", "020 7946 0958"},
		{"0800 123 4567", "0800 123 4567"},
		{"08001111", "0800 1111"},
		{"0845 4647", "0845 46 47"},
		{"0300 123 4567", "0300 123 4567"},
		{"09098790000", "0909 879 0000"},
		{"05512345678", "055 1234 5678"},
		{"07624 123456", "07624 123456"},
		{"01624 456789", "01624 456789"},
		{"07797 123456", "07797 123456"},
		{"01534 456789", "01534 456789"},
		{"07781 123456", "07781 123456"},
		{"01481 256789", "01481 256789"},
		{"+44 1534 456789", "01534 456789"},
		{"0161 496 0000", "0161 496 0000"},
		{"0113 496 0000", "0113 496 0000"},
		{"01144960000", "0114 496 0000"},
		{"01632 960000", "01632 960000"},
		{"013873 12345", "013873 12345"},
		{"016977 3456", "016977 3456"},
		{"0191 498 0000", "0191 498 0000"},
		{"028 9018 1234", "028 9018 1234"},
		{"01147012345", "0114 701 2345"}, // valid from v1.1.0
		{"01165112345", "0116 511 2345"}, // valid from v1.6.x
		{"+1 212 555 0100", "+1 212 555 0100"},
		{"+33 1 23 45 67 89", "+33 1 23 45 67 89"},
		{"001 212 555 0100", "001 212 555 0100"},
		{"+44", "+44"},
		{"0", "0"},
		{"00", "00"},
		{"abc", "abc"},
		{"+999 1", "+999 1"},
		{"0800 FLOWERS", "0800 356 9377"},
		{"020 7946 095", "020 7946 095"},
		{"020 7946 09588", "020 7946 09588"},
		{"０２０ ７９４６ ０９５８", "020 7946 0958"},
		{"٠٢٠٧٩٤٦٠٩٥٨", "020 7946 0958"},
		{"  020 7946 0958  ", "020 7946 0958"},
		{"+44 (0) 20 7946 0958", "020 7946 0958"},
		{"44 20 7946 0958", "020 7946 0958"},
		{"2079460958", "020 7946 0958"},
		{"7700900123", "7700900123"},
		{"+44 7700 900123 ext. 9", "+44 7700 900123 ext. 9"},
		{"020 7946 0958 extension 4", "020 7946 0958 x4"},
		{"ext 12", "ext 12"},
		{"--", "--"},
		{"+++44 20 7946 0958", "020 7946 0958"},
	} {
		require.Equal(t, c.want, formatPhoneGB(c.in), "format-phone-gb %q", c.in)
	}
}

// phoneSweepSHA256 is the SHA-256 of "<input>\t<output>\n" for every input
// of phoneSweep, at phoneNumbersVersion.
const phoneSweepSHA256 = "dd41ad8be8d95d130f2675579e026000229f4aae93a11fc4e8cd5946f73449b7"

// phoneSweep calls fn with each sweep input: "0", five digits, then
// "123", "1234" or "12345", so every six-digit UK prefix is tried at 9, 10
// and 11 digits (300,000 inputs). Over 2022-2026 the 10- and 11-digit
// inputs alone saw 21 of the 22 ranges whose output changed. It does not
// try shorter numbers, "+44" forms or other tails; the golden table holds
// examples of those.
func phoneSweep(fn func(in string)) {
	for p := range 100000 {
		pre := fmt.Sprintf("0%05d", p)
		fn(pre + "123")
		fn(pre + "1234")
		fn(pre + "12345")
	}
}

// TestFormatPhoneGBSweep catches a data change the golden table misses. On
// a mismatch, run it with HBS_PHONE_SWEEP_DUMP=1 and -v to print every
// formatted input, and diff that against the same run at the old version.
func TestFormatPhoneGBSweep(t *testing.T) {
	if testing.Short() || raceEnabled {
		t.Skip("300,000 calls; about 5 s, much longer under the race detector")
	}
	dump := os.Getenv("HBS_PHONE_SWEEP_DUMP") == "1"
	h := sha256.New()
	phoneSweep(func(in string) {
		out := formatPhoneGB(in)
		_, _ = fmt.Fprintf(h, "%s\t%s\n", in, out) // a hash.Hash write never fails
		if dump && out != in {
			t.Logf("%s\t%s", in, out)
		}
	})
	require.Equal(t, phoneSweepSHA256, hex.EncodeToString(h.Sum(nil)),
		"format-phone-gb's output moved on the sweep: see TestPhoneNumbersVersion")
}
