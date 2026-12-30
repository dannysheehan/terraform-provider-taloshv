package provider

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/siderolabs/talos/pkg/machinery/client"
)

type virtualMachine struct{}

var _ resource.ResourceWithModifyPlan = (*virtualMachine)(nil)
var _ resource.ResourceWithImportState = (*virtualMachine)(nil)

func (*virtualMachine) Metadata(_ context.Context, req resource.MetadataRequest, r *resource.MetadataResponse) {
	r.TypeName = req.ProviderTypeName + "_virtual_machine"
}

func (*virtualMachine) Schema(_ context.Context, _ resource.SchemaRequest, r *resource.SchemaResponse) {
	str := schema.StringAttribute{Required: true}
	num := schema.Int64Attribute{Required: true}
	observed := schema.StringAttribute{Computed: true}
	r.Schema = schema.Schema{Description: "Experimental Talos UEFI guest. Destroy retains the disk.", Attributes: map[string]schema.Attribute{
		"node": str, "expected_hostname": str, "name": str, "num_cpus": num, "memory_mib": num,
		"host_fingerprint": schema.StringAttribute{Computed: true, Sensitive: true, Description: "Fingerprint of the verified Talos system UUID, fixed during create planning."},
		"ipv4_address":     schema.StringAttribute{Computed: true, Description: "Single usable IPv4 reported by the running guest agent, otherwise null."},
		"id":               observed, "power_state": str, "observed_power_state": observed, "stage": observed,
		"disk": schema.SingleNestedAttribute{Required: true, Attributes: map[string]schema.Attribute{
			"pool": str, "size_gib": num, "library": str, "image": str, "digest": str,
		}},
		"data_disks":                    schema.ListNestedAttribute{Optional: true, Description: "Blank data disks in the root pool. Retained on destroy.", NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{"name": str, "size_gib": num}}},
		"additional_network_interfaces": schema.ListNestedAttribute{Optional: true, Description: "Additional named interfaces with parent links.", NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{"name": str, "link": str}}},
		"network_interface":             schema.SingleNestedAttribute{Required: true, Attributes: map[string]schema.Attribute{"link": str}},
		"initialization": schema.SingleNestedAttribute{Required: true, Attributes: map[string]schema.Attribute{
			"ssh_public_key": str,
			"username":       schema.StringAttribute{Optional: true, Description: "Replace the image default login with a locked-password user."},
			"packages":       schema.ListAttribute{Optional: true, ElementType: types.StringType, Description: "Package names to install on first boot."},
			"startup_script": schema.StringAttribute{Optional: true, Sensitive: true, Description: "First-boot /bin/sh script run as root. Never include secrets."},
		}},
	}}
}

type sessionMode uint8

const (
	observe sessionMode = iota
	planConfig
	writeConfig
)

func session(ctx context.Context, v vm, mode sessionMode, run func(context.Context, backend) error) error {
	if e := v.target(); e != nil {
		return e
	}
	path := os.Getenv("TALOSCONFIG")
	if !filepath.IsAbs(path) || len(filepath.SplitList(path)) != 1 {
		return errors.New("set TALOSCONFIG to one absolute path")
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	if mode != observe {
		unlock, e := lock(ctx, mode)
		if e != nil {
			return e
		}
		defer unlock()
	}
	c, e := client.New(ctx, client.WithConfigFromFile(path))
	if e != nil {
		return errors.New("cannot open the Talos client. Check the active context")
	}
	defer func() {
		if closeErr := c.Close(); closeErr != nil {
			tflog.Warn(ctx, "Talos client cleanup failed after operation")
		}
	}()
	return run(client.WithNode(ctx, v.Node), api{c: c})
}

func (*virtualMachine) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, r *resource.ModifyPlanResponse) {
	var v vm
	remove := req.Plan.Raw.IsNull()
	if remove {
		if req.State.Raw.IsNull() {
			return
		}
		r.Diagnostics.Append(req.State.Get(ctx, &v)...)
	} else {
		if !req.Config.Raw.IsFullyKnown() {
			if req.State.Raw.IsNull() {
				// Bind the target even when other inputs such as the SSH key are deferred.
				for key, field := range map[string]*string{"node": &v.Node, "expected_hostname": &v.Hostname, "name": &v.Name} {
					var value types.String
					r.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(key), &value)...)
					if r.Diagnostics.HasError() {
						return
					}
					if value.IsNull() || value.IsUnknown() {
						r.Diagnostics.AddError("Unknown VM target", "The node, expected hostname and VM name must be known before creating a saved plan.")
						return
					}
					*field = value.ValueString()
				}
				err := session(ctx, v, observe, func(ctx context.Context, b backend) error {
					s, e := b.snapshot(ctx, v)
					if e != nil {
						return e
					}
					if s.hostID == "" {
						return errOwnership
					}
					v.HostFingerprint = hostFingerprint(s.hostID)
					return nil
				})
				if err != nil {
					r.Diagnostics.AddError("Cannot bind VM target", err.Error())
					return
				}
				r.Diagnostics.Append(r.Plan.SetAttribute(ctx, path.Root("host_fingerprint"), v.HostFingerprint)...)
			}
			return
		}
		r.Diagnostics.Append(req.Plan.Get(ctx, &v)...)
	}
	if r.Diagnostics.HasError() {
		return
	}
	if err := v.validate(); err != nil {
		r.Diagnostics.AddError("Invalid VM", err.Error())
		return
	}
	if !remove && !req.State.Raw.IsNull() {
		var old vm
		r.Diagnostics.Append(req.State.Get(ctx, &old)...)
		if r.Diagnostics.HasError() {
			return
		}
		v.ID, v.Power, v.Stage = old.ID, old.Power, old.Stage
		v.HostFingerprint = old.HostFingerprint
		if !powerEdit(old, v) {
			r.Diagnostics.AddError("Unsupported VM edit", "Resize CPU or memory only in a separate apply with the guest stopped. Disks, network and initialization are immutable.")
			return
		}
		if v.Desired != old.Desired || resized(old, v) {
			e := session(ctx, v, planConfig, func(ctx context.Context, b backend) error { return transition(ctx, b, &v, &old, false, true) })
			if e != nil {
				r.Diagnostics.AddError("VM update preflight failed", e.Error())
			}
		}
		return
	}
	if !remove {
		v.ID = types.StringValue(v.prefix() + strings.Repeat("0", 32))
	}
	err := session(ctx, v, planConfig, func(ctx context.Context, b backend) error { return change(ctx, b, &v, remove, true) })
	if err != nil {
		r.Diagnostics.AddError("VM preflight failed", err.Error())
		return
	}
	if !remove {
		r.Diagnostics.Append(r.Plan.SetAttribute(ctx, path.Root("host_fingerprint"), v.HostFingerprint)...)
	}
}

func (*virtualMachine) Create(ctx context.Context, req resource.CreateRequest, r *resource.CreateResponse) {
	var v vm
	r.Diagnostics.Append(req.Plan.Get(ctx, &v)...)
	if r.Diagnostics.HasError() {
		return
	}
	var token [16]byte
	rand.Read(token[:])
	v.ID = types.StringValue(v.prefix() + hex.EncodeToString(token[:]))
	err := session(ctx, v, writeConfig, func(ctx context.Context, b backend) error { return change(ctx, b, &v, false, false) })
	if err != nil {
		r.Diagnostics.AddError("VM creation incomplete", err.Error()+". If the definition was persisted, recover with import ID "+v.ID.ValueString())
		return
	}
	r.Diagnostics.Append(r.State.Set(ctx, &v)...)
}

func (*virtualMachine) Read(ctx context.Context, req resource.ReadRequest, r *resource.ReadResponse) {
	var v vm
	r.Diagnostics.Append(req.State.Get(ctx, &v)...)
	if r.Diagnostics.HasError() {
		return
	}
	e := session(ctx, v, observe, func(ctx context.Context, b backend) error { return refresh(ctx, b, &v, false) })
	if e != nil {
		r.Diagnostics.AddError("Cannot verify managed VM", e.Error())
		return
	}
	r.Diagnostics.Append(r.State.Set(ctx, &v)...)
}

func (*virtualMachine) Update(ctx context.Context, req resource.UpdateRequest, r *resource.UpdateResponse) {
	var v, old vm
	r.Diagnostics.Append(req.State.Get(ctx, &old)...)
	r.Diagnostics.Append(req.Plan.Get(ctx, &v)...)
	if r.Diagnostics.HasError() {
		return
	}
	v.ID = old.ID
	v.HostFingerprint = old.HostFingerprint
	e := session(ctx, v, writeConfig, func(ctx context.Context, b backend) error { return transition(ctx, b, &v, &old, false, false) })
	if e != nil {
		r.Diagnostics.AddError("VM update incomplete", e.Error())
		return
	}
	r.Diagnostics.Append(r.State.Set(ctx, &v)...)
}

func (*virtualMachine) Delete(ctx context.Context, req resource.DeleteRequest, r *resource.DeleteResponse) {
	var v vm
	r.Diagnostics.Append(req.State.Get(ctx, &v)...)
	if r.Diagnostics.HasError() {
		return
	}
	e := session(ctx, v, writeConfig, func(ctx context.Context, b backend) error { return change(ctx, b, &v, true, false) })
	if e != nil {
		r.Diagnostics.AddError("Retirement incomplete", e.Error())
		return
	}
	r.Diagnostics.AddWarning("Guest disk retained", "Inspect "+v.Disk.Pool+"/"+v.Name+"__* before reusing this name.")
}

func (*virtualMachine) ImportState(ctx context.Context, req resource.ImportStateRequest, r *resource.ImportStateResponse) {
	fields := strings.Split(req.ID, "/")
	if len(fields) != 4 || !ownerPattern.MatchString(fields[3]) {
		r.Diagnostics.AddError("Invalid import", "Use the original node/hostname/name/generation ID.")
		return
	}
	v := vm{Node: fields[0], Hostname: fields[1], Name: fields[2], ID: types.StringValue(req.ID)}
	e := session(ctx, v, observe, func(ctx context.Context, b backend) error { return refresh(ctx, b, &v, true) })
	if e != nil {
		r.Diagnostics.AddError("Cannot import VM", e.Error())
		return
	}
	r.Diagnostics.Append(r.State.Set(ctx, &v)...)
}
