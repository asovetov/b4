package config

import (
	"net"
	"sync"
	"time"

	"github.com/daniellavrushin/b4/log"
)

// IPv6 advertised on the LAN without an IPv6 uplink is a state that breaks
// clients in a way that is hard to diagnose from the client side: the device
// gets an IPv6 address (usually a ULA prefix handed out by the router) and AAAA
// answers from DNS, so it prefers IPv6 for its connectivity probe, and the probe
// has nowhere to go. Apple devices (iPhone, iPad, Mac) react by marking the
// Wi-Fi network as "No Internet Connection" and keep that state until the
// network is reconnected, which makes the symptom look like a flapping Wi-Fi
// link rather than a routing problem. The same configuration is easy to create
// on any router: enable IPv6 on the LAN for a ULA prefix and leave the uplink
// without IPv6.

const ipv6UplinkWarnCooldown = 10 * time.Minute

var (
	lanIPv6Probe = probeLANIPv6

	lanIPv6Mu      sync.Mutex
	lanIPv6Known   bool
	lanIPv6Present bool
	lanIPv6At      time.Time

	ipv6UplinkMu     sync.Mutex
	ipv6UplinkWarned bool
	ipv6UplinkAt     time.Time
)

// probeLANIPv6 reports whether this host holds a non-link-local IPv6 address on
// an interface that is up. On a router this is the LAN bridge, so a ULA prefix
// alone is enough: it is exactly the address clients receive over RA.
func probeLANIPv6() bool {
	ifaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP == nil || ipNet.IP.To4() != nil {
				continue
			}
			ip := ipNet.IP
			if ip.IsLinkLocalUnicast() || ip.IsLoopback() || ip.IsUnspecified() {
				continue
			}
			return true
		}
	}
	return false
}

// HostHasLANIPv6 is probeLANIPv6 behind the same short-lived cache as the other
// IPv6 probes, so a monitor tick does not walk the interface list every time.
func HostHasLANIPv6() bool {
	lanIPv6Mu.Lock()
	defer lanIPv6Mu.Unlock()

	now := ipv6Now()
	if lanIPv6Known && now.Sub(lanIPv6At) < hostIPv6ProbeTTL {
		return lanIPv6Present
	}
	lanIPv6Present = lanIPv6Probe()
	lanIPv6Known = true
	lanIPv6At = now
	return lanIPv6Present
}

// IPv6AdvertisedWithoutUplink reports the broken combination: the host has IPv6
// addresses to hand out, but no IPv6 default route to send them anywhere.
func IPv6AdvertisedWithoutUplink() bool {
	if !HostHasLANIPv6() {
		return false
	}
	return !HostHasIPv6DefaultRoute()
}

// WarnIPv6AdvertisedWithoutUplink logs the state once per cooldown, so a monitor
// tick does not fill the log while the configuration stays wrong.
func WarnIPv6AdvertisedWithoutUplink() bool {
	if !IPv6AdvertisedWithoutUplink() {
		ipv6UplinkMu.Lock()
		ipv6UplinkWarned = false
		ipv6UplinkMu.Unlock()
		return false
	}

	ipv6UplinkMu.Lock()
	now := ipv6Now()
	if ipv6UplinkWarned && now.Sub(ipv6UplinkAt) < ipv6UplinkWarnCooldown {
		ipv6UplinkMu.Unlock()
		return false
	}
	ipv6UplinkWarned = true
	ipv6UplinkAt = now
	ipv6UplinkMu.Unlock()

	log.Warnf("IPv6 is advertised on the LAN but this host has no IPv6 default route: devices get IPv6 addresses and AAAA answers that lead nowhere. Apple devices treat such a network as \"No Internet Connection\" and keep it until the Wi-Fi is reconnected, which looks like a flapping link. Disable IPv6 on the LAN when there is no IPv6 uplink, or fix the uplink.")
	return true
}
