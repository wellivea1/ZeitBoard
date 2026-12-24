package pairing

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestACodeIsForOneCertificate(t *testing.T) {
	mine, other := []byte("synthetic certificate"), []byte("another certificate")
	seen := map[Code]bool{}
	for range 200 {
		code, err := New(mine)
		if err != nil {
			t.Fatal(err)
		}
		if len(code) != 16 || seen[code] {
			t.Fatalf("code %q repeats or is not sixteen characters", code)
		}
		seen[code] = true
		if !code.MadeFor(mine) || code.MadeFor(other) || code.MadeFor(nil) {
			t.Fatal("the code does not tell its server from another")
		}
		// One wrong character anywhere makes it a code for nobody.
		for i := range code {
			changed := []byte(code)
			changed[i] = '0'
			if code[i] == '0' {
				changed[i] = '1'
			}
			if Code(changed).MadeFor(mine) {
				t.Fatalf("%s was accepted for %s", changed, code)
			}
		}
	}
}

func TestACodeIsReadAsPeopleTypeIt(t *testing.T) {
	code := from([]byte{0, 1, 2, 3, 0xff}, []byte("synthetic certificate"))
	grouped := code.Grouped()
	if len(strings.Fields(grouped)) != 4 {
		t.Fatalf("shown as %q", grouped)
	}
	for _, typed := range []string{grouped, strings.ToLower(grouped), strings.ReplaceAll(grouped, " ", "-"), "  " + string(code) + "\n",
		strings.NewReplacer("0", "O", "1", "l").Replace(string(code))} {
		if got, err := Parse(typed); err != nil || got != code {
			t.Errorf("%q read as %q, %v", typed, got, err)
		}
	}
	for _, typed := range []string{"", "K7QM", string(code) + "0", strings.Replace(string(code), string(code[3]), "U", 1), "https://example.test/"} {
		if _, err := Parse(typed); !errors.Is(err, ErrNotACode) {
			t.Errorf("%q was taken for a code", typed)
		}
	}
}

func TestAQRCodeSaysWhereTheServerIs(t *testing.T) {
	code := from([]byte{9, 8, 7, 6, 5}, []byte("synthetic certificate"))
	link := Link{Code: code, Port: 47115, Hosts: []string{"192.168.1.24", "home-pc.local"}}
	text := link.String()
	const packed = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:"
	for _, r := range text {
		if !strings.ContainsRune(packed, r) {
			t.Fatalf("%q would make the QR Code larger in %q", r, text)
		}
	}
	read, err := ParseLink(text)
	if err != nil || read.Code != code || read.Port != 47115 || strings.Join(read.Hosts, " ") != "192.168.1.24 home-pc.local" {
		t.Fatalf("%q read as %+v, %v", text, read, err)
	}
	if alone, err := ParseLink(code.Grouped()); err != nil || alone.Code != code || len(alone.Hosts) != 0 {
		t.Fatalf("a code alone read as %+v, %v", alone, err)
	}
	for _, scanned := range []string{"https://github.com/wellivea1/ZeitBoard", "ZEITBOARD:2/" + string(code) + "/1/A", "ZEITBOARD:1/" + string(code),
		"ZEITBOARD:1/" + string(code) + "/0/A", "ZEITBOARD:1/" + string(code) + "/99999/A", "ZEITBOARD:1/" + string(code) + "/1/A:B",
		"ZEITBOARD:1/" + string(code) + "/1/-A", "ZEITBOARD:1/" + string(code) + "/1/A/B/C/D/E"} {
		if got, err := ParseLink(scanned); err == nil {
			t.Errorf("%q read as %+v", scanned, got)
		}
	}
}

func TestAnAddressIsReadAsPeopleTypeIt(t *testing.T) {
	for typed, want := range map[string]struct {
		host string
		port int
	}{
		"192.168.1.40": {"192.168.1.40", 47115}, "https://ZeitBoard.example.com/": {"zeitboard.example.com", 47115},
		"zeitboard.example.com:443": {"zeitboard.example.com", 443}, " shelf.local ": {"shelf.local", 47115},
	} {
		if host, port, err := ParseAddress(typed); err != nil || host != want.host || port != want.port {
			t.Errorf("%q read as %s, %d, %v", typed, host, port, err)
		}
	}
	for _, typed := range []string{"", "http://shelf", "a b", "shelf/path", "shelf:0", "user@shelf", "[::1]"} {
		if host, _, err := ParseAddress(typed); err == nil {
			t.Errorf("%q read as %q", typed, host)
		}
	}
}

// The phone works codes out in Kotlin. Both sides read this file, so neither
// can drift from the other.
func TestThePhoneAndTheComputerAgreeOnCodes(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "pairing", "codes.json")
	type vector struct {
		Secret      string `json:"secretHex"`
		Certificate string `json:"certificate"`
		Code        string `json:"code"`
	}
	var file struct {
		Note    string   `json:"note"`
		Vectors []vector `json:"vectors"`
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Vectors) < 3 {
		t.Fatal("too few codes to compare")
	}
	for _, v := range file.Vectors {
		secret := make([]byte, 0, secretBytes)
		for i := 0; i+1 < len(v.Secret); i += 2 {
			secret = append(secret, unhex(v.Secret[i])<<4|unhex(v.Secret[i+1]))
		}
		if got := from(secret, []byte(v.Certificate)); string(got) != v.Code {
			t.Errorf("%s for %q is %s here, and %s in the file", v.Secret, v.Certificate, got, v.Code)
		}
		if !Code(v.Code).MadeFor([]byte(v.Certificate)) {
			t.Errorf("%s was not accepted for its own certificate", v.Code)
		}
	}
}

func unhex(c byte) byte { return byte(strings.IndexByte("0123456789abcdef", c)) }
