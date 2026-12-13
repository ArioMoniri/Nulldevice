// Package ec2 supplies machine devices as EC2 instances: one instance per
// device, in a private subnet, with no cloud credentials inside.
package ec2

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/ArioMoniri/Nulldevice/driver"
	"github.com/ArioMoniri/Nulldevice/driver/remote"
	"github.com/ArioMoniri/Nulldevice/internal/awsapi"
)

// API is the part of the EC2 client the provisioner uses.
type API interface {
	Call(ctx context.Context, action string, params url.Values, out any) error
}

type Config struct {
	API             API
	Installation    string            // names this control plane; only its instances are swept
	SubnetIDs       []string          // private subnets to launch into
	SecurityGroupID string            // the devices group
	ImageID         string            // machine image; empty picks the newest one matching ImageName
	ImageName       string            // name pattern of Amazon's images; default is Amazon Linux 2023 for Architecture
	Architecture    string            // "arm64" (default) or "x86_64", for picking the image
	InstanceType    string            // default t4g.small
	AgentPort       int               // default 7070
	Tags            map[string]string // added to everything; must include the project tags the account requires
	// UserData builds the start-up script that installs and starts the
	// guest agent with the given token on the given port.
	UserData func(token string, port int, ttl time.Duration) string
}

type Provisioner struct {
	cfg Config
}

func New(cfg Config) (*Provisioner, error) {
	if cfg.API == nil || cfg.Installation == "" || len(cfg.SubnetIDs) == 0 || cfg.SecurityGroupID == "" || cfg.UserData == nil {
		return nil, errors.New("ec2: API, Installation, SubnetIDs, SecurityGroupID and UserData are required")
	}
	if cfg.InstanceType == "" {
		cfg.InstanceType = "t4g.small"
	}
	if cfg.Architecture == "" {
		cfg.Architecture = "arm64"
	}
	if cfg.AgentPort == 0 {
		cfg.AgentPort = 7070
	}
	return &Provisioner{cfg: cfg}, nil
}

const installationTag = "nulldevice:installation"

// tagSpecs tags the instance and everything created with it. The account's
// permissions boundary refuses a launch that leaves any of them untagged.
func (p *Provisioner) tagSpecs(v url.Values, name, tenant string) {
	tags := map[string]string{"Name": name, installationTag: p.cfg.Installation, "nulldevice:tenant": tenant}
	for k, val := range p.cfg.Tags {
		tags[k] = val
	}
	keys := make([]string, 0, len(tags))
	for k := range tags {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, rt := range []string{"instance", "volume", "network-interface"} {
		v.Set(fmt.Sprintf("TagSpecification.%d.ResourceType", i+1), rt)
		for j, k := range keys {
			v.Set(fmt.Sprintf("TagSpecification.%d.Tag.%d.Key", i+1, j+1), k)
			v.Set(fmt.Sprintf("TagSpecification.%d.Tag.%d.Value", i+1, j+1), tags[k])
		}
	}
}

func (p *Provisioner) image(ctx context.Context) (string, error) {
	if p.cfg.ImageID != "" {
		return p.cfg.ImageID, nil
	}
	v := url.Values{}
	v.Set("Owner.1", "amazon")
	v.Set("Filter.1.Name", "name")
	name := p.cfg.ImageName
	if name == "" {
		name = "al2023-ami-2023.*-kernel-*-" + p.cfg.Architecture
	}
	v.Set("Filter.1.Value.1", name)
	v.Set("Filter.2.Name", "state")
	v.Set("Filter.2.Value.1", "available")
	var out struct {
		Images []struct {
			ID   string `xml:"imageId"`
			Name string `xml:"name"`
			Date string `xml:"creationDate"`
		} `xml:"imagesSet>item"`
	}
	if err := p.cfg.API.Call(ctx, "DescribeImages", v, &out); err != nil {
		return "", err
	}
	best, id := "", ""
	for _, im := range out.Images {
		if strings.Contains(im.Name, "minimal") {
			continue
		}
		if im.Date > best {
			best, id = im.Date, im.ID
		}
	}
	if id == "" {
		return "", errors.New("ec2: no machine image found")
	}
	return id, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func (p *Provisioner) Provision(ctx context.Context, spec driver.Spec) (remote.Machine, error) {
	img, err := p.image(ctx)
	if err != nil {
		return remote.Machine{}, err
	}
	token := randomHex(24)
	subnet := p.cfg.SubnetIDs[int(time.Now().UnixNano())%len(p.cfg.SubnetIDs)]
	v := url.Values{}
	v.Set("ImageId", img)
	v.Set("InstanceType", p.cfg.InstanceType)
	v.Set("MinCount", "1")
	v.Set("MaxCount", "1")
	v.Set("SubnetId", subnet)
	v.Set("SecurityGroupId.1", p.cfg.SecurityGroupID)
	// When the machine shuts itself down (its own deadline), it is gone,
	// not merely stopped and still costing storage.
	v.Set("InstanceInitiatedShutdownBehavior", "terminate")
	// No credentials inside: no instance profile is attached, and the
	// metadata service takes version 2 requests from the machine only.
	v.Set("MetadataOptions.HttpTokens", "required")
	v.Set("MetadataOptions.HttpPutResponseHopLimit", "1")
	v.Set("MetadataOptions.HttpEndpoint", "enabled")
	v.Set("UserData", base64.StdEncoding.EncodeToString([]byte(p.cfg.UserData(token, p.cfg.AgentPort, spec.TTL))))
	v.Set("ClientToken", randomHex(16)) // a retried launch does not start a second machine
	p.tagSpecs(v, "nulldevice-device-"+randomHex(4), spec.Tenant)

	var out struct {
		Instances []struct {
			ID        string `xml:"instanceId"`
			PrivateIP string `xml:"privateIpAddress"`
		} `xml:"instancesSet>item"`
	}
	if err := p.cfg.API.Call(ctx, "RunInstances", v, &out); err != nil {
		return remote.Machine{}, err
	}
	if len(out.Instances) != 1 || out.Instances[0].ID == "" || out.Instances[0].PrivateIP == "" {
		if len(out.Instances) > 0 && out.Instances[0].ID != "" {
			p.Release(context.WithoutCancel(ctx), out.Instances[0].ID)
		}
		return remote.Machine{}, errors.New("ec2: the launch answer named no instance or address")
	}
	in := out.Instances[0]
	return remote.Machine{ID: in.ID, URL: fmt.Sprintf("http://%s:%d", in.PrivateIP, p.cfg.AgentPort), Token: token}, nil
}

// Release terminates the instance. A machine that is already gone is fine.
func (p *Provisioner) Release(ctx context.Context, id string) error {
	v := url.Values{}
	v.Set("InstanceId.1", id)
	err := p.cfg.API.Call(ctx, "TerminateInstances", v, nil)
	var ae *awsapi.APIError
	if errors.As(err, &ae) && strings.HasPrefix(ae.Code, "InvalidInstanceID") {
		return nil
	}
	return err
}

// List returns the instances of this installation that are not yet gone.
func (p *Provisioner) List(ctx context.Context) ([]string, error) {
	v := url.Values{}
	v.Set("Filter.1.Name", "tag:"+installationTag)
	v.Set("Filter.1.Value.1", p.cfg.Installation)
	v.Set("Filter.2.Name", "instance-state-name")
	for i, s := range []string{"pending", "running", "stopping", "stopped"} {
		v.Set(fmt.Sprintf("Filter.2.Value.%d", i+1), s)
	}
	var out struct {
		IDs []string `xml:"reservationSet>item>instancesSet>item>instanceId"`
	}
	if err := p.cfg.API.Call(ctx, "DescribeInstances", v, &out); err != nil {
		return nil, err
	}
	return out.IDs, nil
}

// Sweep terminates every instance this installation left behind.
func (p *Provisioner) Sweep(ctx context.Context) (int, error) {
	ids, err := p.List(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	var failed error
	for _, id := range ids {
		if err := p.Release(ctx, id); err != nil {
			failed = err
			continue
		}
		n++
	}
	return n, failed
}
