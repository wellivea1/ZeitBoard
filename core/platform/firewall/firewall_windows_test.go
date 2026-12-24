package firewall

import (
	"os"
	"testing"
)

const (
	program   = `C:\Users\someone\AppData\Local\Programs\ZeitBoard\ZeitBoard.exe`
	letsIn    = `v2.33|Action=Allow|Active=TRUE|Dir=In|Protocol=6|LPort2_10=47115-47117|RA4=LocalSubnet|App=` + program + `|Name=ZeitBoard|`
	finds     = `v2.33|Action=Allow|Active=TRUE|Dir=In|Protocol=17|LPort2_10=47115-47117|RA4=LocalSubnet|App=` + program + `|Name=ZeitBoard|`
	saidNo    = `v2.33|Action=Block|Active=TRUE|Dir=In|Protocol=6|Profile=Public|App=c:\users\someone\appdata\local\programs\zeitboard\zeitboard.exe|Name=zeitboard.exe|Defer=User|`
	turnedOff = `v2.33|Action=Allow|Active=FALSE|Dir=In|Protocol=6|App=` + program + `|Name=ZeitBoard|`
	outwards  = `v2.33|Action=Allow|Active=TRUE|Dir=Out|Protocol=6|App=` + program + `|Name=ZeitBoard|`
	another   = `v2.33|Action=Allow|Active=TRUE|Dir=In|Protocol=6|App=C:\elsewhere\ZeitBoard.exe|Name=ZeitBoard|`
)

func TestTheFirewallsRulesAreRead(t *testing.T) {
	for name, each := range map[string]struct {
		rules []string
		open  bool
	}{
		"nothing said yet":            {nil, false},
		"let in":                      {[]string{another, letsIn, finds}, true},
		"told No":                     {[]string{saidNo}, false},
		"told No beside being let in": {[]string{letsIn, saidNo}, false},
		"a rule that is switched off": {[]string{turnedOff}, false},
		"a rule for the way out":      {[]string{outwards}, false},
		"another copy let in":         {[]string{another}, false},
		"only its searches let in":    {[]string{finds}, false},
	} {
		if got := opens(each.rules, program); got != each.open {
			t.Errorf("%s: open is %v", name, got)
		}
	}
	if !named([]string{another, saidNo}, program) || named([]string{another}, program) {
		t.Error("a rule is taken for another program's")
	}
}

func TestReadingTheRealRulesNeedsNoRights(t *testing.T) {
	if len(rules()) == 0 && !switchedOff() {
		t.Fatal("this Windows shows no rules")
	}
	if open(`C:\nowhere\zeitboard-test-that-does-not-exist.exe`) && !switchedOff() {
		t.Fatal("a program nobody was asked about is let in")
	}
}

// The real thing changes the computer's firewall, so it runs only where that is
// asked for: on a throwaway Windows, as an administrator.
func TestLettingDevicesInForReal(t *testing.T) {
	if os.Getenv("ZEITBOARD_TEST_REAL_FIREWALL") != "1" {
		t.Skip("changes the firewall; set ZEITBOARD_TEST_REAL_FIREWALL=1 on a throwaway computer")
	}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Forget(program) })
	for range 2 { // Asked twice, it stays one answer.
		if err := Allow(program); err != nil {
			t.Fatal(err)
		}
		if !Open(program) {
			t.Fatal("devices are not let in")
		}
	}
	if err := Forget(program); err != nil {
		t.Fatal(err)
	}
	if Open(program) && !switchedOff() {
		t.Fatal("devices are still let in")
	}
}
