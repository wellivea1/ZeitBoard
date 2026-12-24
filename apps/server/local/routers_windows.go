package local

import (
	"encoding/hex"
	"errors"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

var sendARP = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("SendARP")

// routers gives the hardware address of the router behind each interface.
func routers() map[int]string {
	const flags = windows.GAA_FLAG_INCLUDE_GATEWAYS | windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST | windows.GAA_FLAG_SKIP_DNS_SERVER
	size := uint32(16 << 10)
	var adapters *windows.IpAdapterAddresses
	for {
		// Words, so that the structures in it are aligned.
		buffer := make([]uint64, (size+7)/8)
		adapters = (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0]))
		err := windows.GetAdaptersAddresses(windows.AF_INET, flags, 0, adapters, &size)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) || size > 4<<20 {
			return nil
		}
	}
	found := map[int]string{}
	for adapter := adapters; adapter != nil; adapter = adapter.Next {
		for gateway := adapter.FirstGatewayAddress; gateway != nil; gateway = gateway.Next {
			address, valid := netip.AddrFromSlice(gateway.Address.IP().To4())
			if !valid || adapter.OperStatus != windows.IfOperStatusUp {
				continue
			}
			if router := hardwareAddress(address); router != "" {
				found[int(adapter.IfIndex)] = router
				break
			}
		}
	}
	return found
}

func hardwareAddress(of netip.Addr) string {
	target := of.As4()
	var answer [8]byte
	length := uint32(len(answer))
	result, _, _ := sendARP.Call(uintptr(*(*uint32)(unsafe.Pointer(&target[0]))), 0, uintptr(unsafe.Pointer(&answer[0])), uintptr(unsafe.Pointer(&length)))
	if result != 0 || length == 0 || int(length) > len(answer) {
		return ""
	}
	return hex.EncodeToString(answer[:length])
}
