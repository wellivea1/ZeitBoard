package local

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"net"
	"net/netip"
	"os"
	"strings"
)

// routers gives the hardware address of the router behind each interface.
func routers() map[int]string {
	hardware := map[string]string{} // "interface address" to its number
	eachRow("/proc/net/arp", func(columns []string) {
		if len(columns) >= 6 && columns[3] != "00:00:00:00:00:00" {
			hardware[columns[5]+" "+columns[0]] = columns[3]
		}
	})
	found := map[int]string{}
	eachRow("/proc/net/route", func(columns []string) {
		if len(columns) < 3 || columns[1] != "00000000" {
			return
		}
		raw, err := hex.DecodeString(columns[2])
		if err != nil || len(raw) != 4 {
			return
		}
		var address [4]byte
		binary.BigEndian.PutUint32(address[:], binary.LittleEndian.Uint32(raw))
		each, err := net.InterfaceByName(columns[0])
		if err != nil {
			return
		}
		if router := hardware[columns[0]+" "+netip.AddrFrom4(address).String()]; router != "" {
			found[each.Index] = router
		}
	})
	return found
}

// eachRow reads one of the system's tables, without its heading.
func eachRow(path string, read func([]string)) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()
	rows := bufio.NewScanner(file)
	rows.Scan()
	for rows.Scan() {
		read(strings.Fields(rows.Text()))
	}
}
