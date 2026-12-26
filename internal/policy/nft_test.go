package policy

import (
	"context"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func TestNftScriptExactGeneratedSyntax(t *testing.T) {
	b, f, _, _ := newTestBackend(t)
	plan := stageTestPlan(t, b, f, testDesired(1))
	want := `table inet vpnmanager {
	comment "vpnmanager:v1:owner:policy:gen:1"
	set always_direct {
		type ether_addr
		flags interval
		comment "vpnmanager:v1:set:always_direct:gen:1"
		elements = { aa:bb:cc:dd:ee:ff }
	}
	set proxy_clients {
		type ether_addr
		flags interval
		comment "vpnmanager:v1:set:proxy_clients:gen:1"
		elements = { 02:00:00:00:00:02 }
	}
	set udp_allow {
		type inet_service
		flags interval
		comment "vpnmanager:v1:set:udp_allow:gen:1"
		elements = { 443, 6000-6005 }
	}
	chain prerouting {
		type filter hook prerouting priority -145; policy accept;
		comment "vpnmanager:v1:chain:prerouting:gen:1"
		meta nfproto != ipv4 return
		iifname != "br-lan" return
		fib daddr type local return
		udp dport 53 return
		tcp dport 53 return
		ct state invalid drop
		ct state untracked drop
		ct mark & 0x30000000 == 0x10000000 return
		ct mark & 0x30000000 == 0x20000000 meta l4proto tcp goto tproxy_tcp
		ct mark & 0x30000000 == 0x20000000 meta l4proto udp goto tproxy_udp
		ct mark & 0x30000000 == 0x20000000 drop
		ct mark & 0x30000000 == 0x30000000 drop
		ct state established ct mark set ct mark & 0xcfffffff | 0x10000000 return
		ether saddr @always_direct ct mark set ct mark & 0xcfffffff | 0x10000000 return
		ether saddr != @proxy_clients ct mark set ct mark & 0xcfffffff | 0x10000000 return
		udp dport @udp_allow ct mark set ct mark & 0xcfffffff | 0x20000000 goto tproxy_udp
		meta l4proto udp ct mark set ct mark & 0xcfffffff | 0x10000000 return
		meta l4proto tcp ct mark set ct mark & 0xcfffffff | 0x20000000 goto tproxy_tcp
		return
	}
	chain tproxy_tcp {
		comment "vpnmanager:v1:chain:tproxy_tcp:gen:1"
		meta nfproto != ipv4 return
		meta l4proto tcp tproxy ip to 127.0.0.1:18080 meta mark set 0x1000 accept
		drop
	}
	chain tproxy_udp {
		comment "vpnmanager:v1:chain:tproxy_udp:gen:1"
		meta nfproto != ipv4 return
		meta l4proto udp tproxy ip to 127.0.0.1:18080 meta mark set 0x1000 accept
		drop
	}
}
`
	if plan.exec.script != want {
		t.Fatalf("generated nft script differs:\n--- got ---\n%s\n--- want ---\n%s", plan.exec.script, want)
	}
	if plan.Rules != 25 {
		t.Fatalf("rule count = %d, want 25", plan.Rules)
	}
}

func TestNftCheckInvocationAndNoShell(t *testing.T) {
	b, f, _, _ := newTestBackend(t)
	plan := stageTestPlan(t, b, f, testDesired(1))
	checkCalls := 0
	for _, c := range f.recorded() {
		if c.Name == "nft" && strings.Join(c.Args, " ") == "-c -f -" {
			checkCalls++
			if string(c.Stdin) != plan.exec.script {
				t.Fatal("nft check mode did not receive the exact plan script on stdin")
			}
		}
	}
	if checkCalls != 1 {
		t.Fatalf("nft check mode calls = %d, want 1", checkCalls)
	}

	if _, err := b.Apply(context.Background(), plan); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if _, err := b.Status(context.Background()); err != nil {
		t.Fatalf("Status: %v", err)
	}
	if err := b.Remove(context.Background()); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	for _, c := range f.recorded() {
		if c.Name != "nft" && c.Name != "ip" {
			t.Fatalf("unexpected executable %q", c.Name)
		}
		joined := strings.Join(c.Args, " ")
		for _, bad := range []string{"|", ">", "<", "`", "$(", "\n"} {
			if strings.Contains(joined, bad) {
				t.Fatalf("argument list contains shell metacharacter %q: %s %s", bad, c.Name, joined)
			}
		}
		for _, forbidden := range []string{"flush", "conntrack", "iptables", "nftables", "inet fw4", "sh ", "bash", "delete table inet fw4"} {
			if strings.Contains(joined, forbidden) {
				t.Fatalf("forbidden command content %q: %s %s", forbidden, c.Name, joined)
			}
		}
		if len(c.Stdin) > 0 {
			text := string(c.Stdin)
			if strings.Contains(text, "flush ruleset") || strings.Contains(text, "inet fw4") {
				t.Fatal("nft batch contains forbidden foreign/flush operation")
			}
			if strings.Contains(text, "delete table inet ") && !strings.Contains(text, "delete table inet vpnmanager") {
				t.Fatal("nft batch deletes a foreign table")
			}
		}
	}
}

func TestAtomicBatchAndLifecycleOrder(t *testing.T) {
	b, f, _, _ := newTestBackend(t)
	ctx := context.Background()
	p1 := stageTestPlan(t, b, f, testDesired(1))

	start := len(f.recorded())
	applyTestPlan(t, b, f, p1)
	var appliedOrder []string
	for _, c := range f.recorded()[start:] {
		joined := strings.Join(c.Args, " ")
		switch {
		case c.Name == "ip" && strings.HasPrefix(joined, "-4 route add"):
			appliedOrder = append(appliedOrder, "route_add")
		case c.Name == "ip" && strings.HasPrefix(joined, "-4 rule add"):
			appliedOrder = append(appliedOrder, "rule_add")
		case c.Name == "nft" && joined == "-f -":
			appliedOrder = append(appliedOrder, "nft_batch")
			if string(c.Stdin) != p1.exec.script {
				t.Fatal("initial apply batch should be the exact staged script without delete")
			}
		}
	}
	if strings.Join(appliedOrder, ",") != "route_add,rule_add,nft_batch" {
		t.Fatalf("apply order = %v", appliedOrder)
	}

	p2 := stageTestPlan(t, b, f, testDesired(2))
	start = len(f.recorded())
	applyTestPlan(t, b, f, p2)
	var replacementBatch string
	for _, c := range f.recorded()[start:] {
		if c.Name == "nft" && strings.Join(c.Args, " ") == "-f -" {
			replacementBatch = string(c.Stdin)
		}
	}
	if replacementBatch != "delete table inet vpnmanager\n"+p2.exec.script {
		t.Fatalf("replacement batch is not a single atomic delete+add:\n%s", replacementBatch)
	}

	start = len(f.recorded())
	if err := b.Remove(ctx); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	var removedOrder []string
	for _, c := range f.recorded()[start:] {
		joined := strings.Join(c.Args, " ")
		switch {
		case c.Name == "nft" && joined == "delete table inet vpnmanager":
			removedOrder = append(removedOrder, "nft_delete")
		case c.Name == "ip" && strings.HasPrefix(joined, "-4 rule del"):
			removedOrder = append(removedOrder, "rule_del")
		case c.Name == "ip" && strings.HasPrefix(joined, "-4 route del"):
			removedOrder = append(removedOrder, "route_del")
		}
	}
	if strings.Join(removedOrder, ",") != "nft_delete,rule_del,route_del" {
		t.Fatalf("remove order = %v", removedOrder)
	}
}

func TestNoShellInterpolationWithMaliciousInput(t *testing.T) {
	b, f, _, _ := newTestBackend(t)
	badInputs := []Desired{
		{Mode: ModeCapture, Generation: 1, TProxyPort: 18080, Ingress: `br-lan"; flush ruleset; #`},
		{Mode: ModeCapture, Generation: 1, TProxyPort: 18080, AlwaysDirect: []string{`aa:bb:cc:dd:ee:ff; rm -rf /`}},
		{Mode: ModeCapture, Generation: 1, TProxyPort: 18080, ProxyMACs: []string{`$(id)`}},
		{Mode: ModeCapture, Generation: 1, TProxyPort: 18080, Ingress: "br-lan\nflush ruleset"},
	}
	for _, d := range badInputs {
		_, err := b.Stage(context.Background(), d)
		requireCode(t, err, vmerrors.CodeValidation)
	}
	for _, c := range f.recorded() {
		joined := strings.Join(c.Args, " ")
		if strings.Contains(joined, "flush") || strings.Contains(joined, "rm ") {
			t.Fatalf("malicious input reached command arguments: %s %s", c.Name, joined)
		}
	}
}
