package sandbox_test

import (
	"context"
	"net"
	"testing"

	"aethium/pkg/sandbox"
)

func TestWildcardOnlyAllowsPublicNetworkAddresses(t *testing.T) {
	sb := sandbox.NewSandbox(&sandbox.SecurityPolicy{
		AllowNetwork: true,
		AllowedHosts: []string{"*"},
	})

	for _, host := range []string{
		"127.0.0.1",
		"169.254.169.254",
		"10.0.0.5",
		"172.16.0.1",
		"192.168.1.1",
		"100.64.0.1",
		"[fd00::1]",
		"[fe80::1]",
		"[::]",
		"[ff02::1]",
		"0.0.0.0",
		"255.255.255.255",
		"224.0.0.1",
		"::ffff:127.0.0.1",
		"::ffff:10.0.0.5",
		"::ffff:169.254.169.254",
		"2130706433",
		"0x7f000001",
		"0177.0.0.1",
	} {
		t.Run(host, func(t *testing.T) {
			if err := sb.CheckNetwork(host); err == nil {
				t.Errorf("wildcard allowed restricted address %q", host)
			}
		})
	}

	if err := sb.CheckNetwork("93.184.216.34"); err != nil {
		t.Fatalf("wildcard rejected a public IP: %v", err)
	}
	if err := sb.CheckNetwork("[2001:4860:4860::8888]"); err != nil {
		t.Fatalf("wildcard rejected a public IPv6 address: %v", err)
	}
	if err := sb.CheckNetwork("example.com"); err != nil {
		t.Fatalf("wildcard rejected a public hostname: %v", err)
	}
}

func TestRestrictedIPsRequireExactAllowlistEntry(t *testing.T) {
	privateIP := net.ParseIP("127.0.0.1")
	withoutIPOptIn := sandbox.NewSandbox(&sandbox.SecurityPolicy{
		AllowNetwork: true,
		AllowedHosts: []string{"api.example.test"},
	})
	if err := withoutIPOptIn.CheckNetworkResolvedIP("api.example.test", privateIP); err == nil {
		t.Fatal("hostname allowlisting alone allowed a restricted resolved IP")
	}

	withIPOptIn := sandbox.NewSandbox(&sandbox.SecurityPolicy{
		AllowNetwork: true,
		AllowedHosts: []string{"api.example.test", "127.0.0.1"},
	})
	if err := withIPOptIn.CheckNetworkResolvedIP("api.example.test", privateIP); err != nil {
		t.Fatalf("explicit IP allowlist entry was rejected: %v", err)
	}
	if err := withIPOptIn.CheckNetwork("10.0.0.1"); err == nil {
		t.Fatal("an explicit loopback opt-in allowed a different private IP")
	}
}

func TestDialContextValidatesResolvedAddressesAndPinsDial(t *testing.T) {
	localhostPolicy := sandbox.NewSandbox(&sandbox.SecurityPolicy{
		AllowNetwork: true,
		AllowedHosts: []string{"localhost"},
	})
	if _, err := localhostPolicy.DialContext(context.Background(), "tcp", "localhost:80"); err == nil {
		t.Fatal("hostname resolving to loopback was not blocked")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	sb := sandbox.NewSandbox(&sandbox.SecurityPolicy{
		AllowNetwork: true,
		AllowedHosts: []string{"127.0.0.1"},
	})
	conn, err := sb.DialContext(context.Background(), "tcp", listener.Addr().String())
	if err != nil {
		t.Fatalf("explicitly allowed loopback connection failed: %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Errorf("closing test connection: %v", err)
	}
}
