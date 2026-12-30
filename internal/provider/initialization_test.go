package provider

import (
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestGuestIPv4(t *testing.T) {
	for _, tc := range []struct {
		power     string
		addresses []string
		want      string
	}{
		{"running", nil, ""},
		{"running", []string{"bad", "127.0.0.1/8", "fe80::1/64", "169.254.5.1/16", "0.0.0.0/0", "224.0.0.1/8", "::ffff:10.0.0.1/128"}, ""},
		{"running", []string{"2001:db8::1/64", "10.0.0.7/24", "10.0.0.7/32"}, "10.0.0.7"},
		{"running", []string{"192.0.2.1/24", "192.0.2.2/24"}, ""},
		{"stopped", []string{"10.0.0.7/24"}, ""},
	} {
		got := guestIPv4(tc.power, tc.addresses)
		if got.ValueString() != tc.want || got.IsNull() != (tc.want == "") {
			t.Fatalf("%v: %v", tc, got)
		}
	}
}

func TestInitializationLifecycle(t *testing.T) {
	for _, mode := range []string{"legacy", "packages", "custom"} {
		t.Run(mode, func(t *testing.T) {
			f, v := sim(t), sample(t)
			if mode != "legacy" {
				v.Init.Packages = []string{"qemu-guest-agent", "curl"}
			}
			if mode == "custom" {
				v.Init.User = types.StringValue("labguest")
				v.Init.Script = types.StringValue("echo 'hello: world'\n# ---\necho \"$USER\" > /var/tmp/check\n")
			}
			data, err := v.Init.userData()
			if err != nil {
				t.Fatal(err)
			}
			if mode == "legacy" && data != keyPrefix+v.Init.Key+"\n" {
				t.Fatal("legacy initialization changed")
			}
			f.s.addresses = []string{"192.0.2.5/24"}
			if err = change(t.Context(), f, &v, false, false); err != nil {
				t.Fatal(err)
			}
			if v.IP.ValueString() != "192.0.2.5" {
				t.Fatal("missing create address")
			}
			imported := vm{Node: v.Node, Hostname: v.Hostname, Name: v.Name, ID: v.ID}
			if err = refresh(t.Context(), f, &imported, true); err != nil || !reflect.DeepEqual(imported, v) {
				t.Fatal("import mismatch", err)
			}
			edited := v
			edited.Init.Script = types.StringValue("echo changed")
			if powerEdit(v, edited) {
				t.Fatal("accepted script edit")
			}
			f.s.addresses = nil
			if err = refresh(t.Context(), f, &v, false); err != nil || !v.IP.IsNull() {
				t.Fatal("stale address", err)
			}
			stopped := v
			stopped.Desired = "stopped"
			stopped.IP = types.StringUnknown()
			if err = transition(t.Context(), f, &stopped, &v, false, false); err != nil || !stopped.IP.IsNull() {
				t.Fatal("stop", err)
			}
		})
	}
}

func TestRejectInvalidInitialization(t *testing.T) {
	for _, init := range []seed{
		{User: types.StringValue("root")}, {User: types.StringValue("guest\nusers: []")},
		{Packages: []string{}}, {Packages: []string{"--help"}}, {Packages: []string{"curl", "curl"}},
		{Packages: []string{"https://example.org/pkg"}}, {Packages: []string{"a;id"}},
		{Script: types.StringValue("echo secret\x00")}, {Script: types.StringValue(strings.Repeat("x", 16385))},
	} {
		if err := init.validate(); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("unsafe initialization or diagnostic")
		}
	}
	for _, data := range []string{"#cloud-config\n{}", "#cloud-config\n{\"users\":[{}]}", "#cloud-config\n{\"ssh_authorized_keys\":[\"key\"],\"runcmd\":[[]]}"} {
		if _, err := decodeSeed(data); err == nil {
			t.Fatal("invalid import accepted")
		}
	}
}

func TestAddressWaitIsBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, v := sim(t), sample(t)
		v.Init.Packages = []string{"qemu-guest-agent"}
		start := time.Now()
		if err := change(t.Context(), f, &v, false, false); err != nil {
			t.Fatal(err)
		}
		if elapsed := time.Since(start); elapsed != 90*time.Second || !v.IP.IsNull() || f.writes != 1 {
			t.Fatalf("missing agent waited %v with %d writes", elapsed, f.writes)
		}
		f.s.addresses = []string{"192.0.2.15/24"}
		if err := refresh(t.Context(), f, &v, false); err != nil || v.IP.ValueString() != "192.0.2.15" {
			t.Fatal("late agent", err)
		}
	})
}
