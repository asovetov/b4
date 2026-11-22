package config

import (
	"testing"
	"time"
)

func stubLANIPv6(t *testing.T, present bool) {
	t.Helper()
	prev := lanIPv6Probe
	lanIPv6Probe = func() bool { return present }

	lanIPv6Mu.Lock()
	lanIPv6Known = false
	lanIPv6Mu.Unlock()

	ipv6UplinkMu.Lock()
	ipv6UplinkWarned = false
	ipv6UplinkAt = time.Time{}
	ipv6UplinkMu.Unlock()

	t.Cleanup(func() {
		lanIPv6Probe = prev
		lanIPv6Mu.Lock()
		lanIPv6Known = false
		lanIPv6Mu.Unlock()
		ipv6UplinkMu.Lock()
		ipv6UplinkWarned = false
		ipv6UplinkAt = time.Time{}
		ipv6UplinkMu.Unlock()
	})
}

func stubIPv6UplinkRoute(t *testing.T, present bool) {
	t.Helper()
	prev := hostIPv6RouteProbe
	hostIPv6RouteProbe = func() bool { return present }

	hostIPv6RouteMu.Lock()
	hostIPv6RouteKnown = false
	hostIPv6RouteMu.Unlock()

	t.Cleanup(func() {
		hostIPv6RouteProbe = prev
		hostIPv6RouteMu.Lock()
		hostIPv6RouteKnown = false
		hostIPv6RouteMu.Unlock()
	})
}

func TestIPv6AdvertisedWithoutUplinkMatrix(t *testing.T) {
	cases := []struct {
		name    string
		lanIPv6 bool
		route   bool
		want    bool
	}{
		{"addresses without a route is the broken case", true, false, true},
		{"addresses with a route are healthy", true, true, false},
		{"no addresses and no route is IPv6 off", false, false, false},
		{"no addresses but a route is harmless", false, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stubLANIPv6(t, tc.lanIPv6)
			stubIPv6UplinkRoute(t, tc.route)
			if got := IPv6AdvertisedWithoutUplink(); got != tc.want {
				t.Errorf("IPv6AdvertisedWithoutUplink() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestWarnIPv6AdvertisedWithoutUplinkRateLimits(t *testing.T) {
	stubLANIPv6(t, true)
	stubIPv6UplinkRoute(t, false)
	now := time.Now()
	stubIPv6Clock(t, &now)

	if !WarnIPv6AdvertisedWithoutUplink() {
		t.Fatal("the first warning must be logged")
	}
	if WarnIPv6AdvertisedWithoutUplink() {
		t.Errorf("a second tick inside the cooldown must not warn again")
	}

	now = now.Add(ipv6UplinkWarnCooldown + time.Second)
	if !WarnIPv6AdvertisedWithoutUplink() {
		t.Errorf("the warning must come back once the cooldown has passed")
	}
}

func TestWarnIPv6AdvertisedWithoutUplinkRearmsAfterFix(t *testing.T) {
	stubLANIPv6(t, true)
	stubIPv6UplinkRoute(t, false)
	now := time.Now()
	stubIPv6Clock(t, &now)

	if !WarnIPv6AdvertisedWithoutUplink() {
		t.Fatal("the first warning must be logged")
	}

	// The uplink is fixed: the state is healthy and the warning re-arms.
	stubIPv6UplinkRoute(t, true)
	if WarnIPv6AdvertisedWithoutUplink() {
		t.Errorf("a healthy IPv6 setup must never warn")
	}

	// The uplink breaks again: the warning is due immediately, not after the
	// cooldown, because the state changed in between.
	stubIPv6UplinkRoute(t, false)
	if !WarnIPv6AdvertisedWithoutUplink() {
		t.Errorf("a fresh breakage must warn immediately")
	}
}

func TestWarnIPv6AdvertisedWithoutUplinkSilentOnIPv4OnlyHost(t *testing.T) {
	stubLANIPv6(t, false)
	stubIPv6UplinkRoute(t, false)
	now := time.Now()
	stubIPv6Clock(t, &now)

	if WarnIPv6AdvertisedWithoutUplink() {
		t.Errorf("a host with no IPv6 addresses must never see the warning")
	}
}

func TestHostHasLANIPv6CachesTheProbe(t *testing.T) {
	stubLANIPv6(t, true)
	now := time.Now()
	stubIPv6Clock(t, &now)

	calls := 0
	lanIPv6Probe = func() bool {
		calls++
		return true
	}

	if !HostHasLANIPv6() {
		t.Fatal("expected the host to report a LAN IPv6 address")
	}
	if calls != 1 {
		t.Errorf("probe ran %d times inside the cache window, want 1", calls)
	}

	now = now.Add(hostIPv6ProbeTTL + time.Second)
	HostHasLANIPv6()
	if calls != 2 {
		t.Errorf("probe ran %d times after the cache expired, want 2", calls)
	}
}

func TestProbeLANIPv6DoesNotPanic(t *testing.T) {
	probeLANIPv6()
}
