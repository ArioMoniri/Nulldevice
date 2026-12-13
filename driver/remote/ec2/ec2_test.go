package ec2

import (
	"context"
	"encoding/base64"
	"encoding/xml"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ArioMoniri/Nulldevice/driver"
	"github.com/ArioMoniri/Nulldevice/internal/awsapi"
)

// fakeAPI records calls and answers like EC2.
type fakeAPI struct {
	calls []url.Values
	fail  map[string]error
}

func (f *fakeAPI) Call(_ context.Context, action string, p url.Values, out any) error {
	if p == nil {
		p = url.Values{}
	}
	p.Set("Action", action)
	f.calls = append(f.calls, p)
	if err := f.fail[action]; err != nil {
		return err
	}
	answers := map[string]string{
		"RunInstances":      `<r><instancesSet><item><instanceId>i-0abc</instanceId><privateIpAddress>10.64.1.5</privateIpAddress></item></instancesSet></r>`,
		"DescribeImages":    `<r><imagesSet><item><imageId>ami-old</imageId><name>al2023-ami-2023.1-kernel-6.1-arm64</name><creationDate>2026-01-01</creationDate></item><item><imageId>ami-new</imageId><name>al2023-ami-2023.9-kernel-6.12-arm64</name><creationDate>2026-12-01</creationDate></item><item><imageId>ami-min</imageId><name>al2023-ami-minimal-2023.9-kernel-6.12-arm64</name><creationDate>2026-12-05</creationDate></item></imagesSet></r>`,
		"DescribeInstances": `<r><reservationSet><item><instancesSet><item><instanceId>i-1</instanceId></item></instancesSet></item><item><instancesSet><item><instanceId>i-2</instanceId></item></instancesSet></item></reservationSet></r>`,
	}
	if out != nil && answers[action] != "" {
		return xml.Unmarshal([]byte(answers[action]), out)
	}
	return nil
}

func newTest(t *testing.T, api API) *Provisioner {
	t.Helper()
	p, err := New(Config{API: api, Installation: "inst-1", SubnetIDs: []string{"subnet-a"}, SecurityGroupID: "sg-1",
		Tags:     map[string]string{"Project": "nulldevice", "Env": "dev", "Owner": "fleet"},
		UserData: func(token string, port int, ttl time.Duration) string { return "token=" + token },
	})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLaunchRequest(t *testing.T) {
	api := &fakeAPI{}
	p := newTest(t, api)
	m, err := p.Provision(context.Background(), driver.Spec{Tenant: "acct_a", TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != "i-0abc" || m.URL != "http://10.64.1.5:7070" || len(m.Token) < 24 {
		t.Errorf("machine: %+v", m)
	}
	run := api.calls[len(api.calls)-1]
	want := map[string]string{
		"ImageId": "ami-new", "SubnetId": "subnet-a", "SecurityGroupId.1": "sg-1",
		"InstanceInitiatedShutdownBehavior": "terminate",
		"MetadataOptions.HttpTokens":        "required", "MetadataOptions.HttpPutResponseHopLimit": "1",
		"MinCount": "1", "MaxCount": "1",
	}
	for k, v := range want {
		if run.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, run.Get(k), v)
		}
	}
	if run.Get("IamInstanceProfile.Name") != "" || run.Get("IamInstanceProfile.Arn") != "" {
		t.Error("a device must not get an instance role")
	}
	ud, _ := base64.StdEncoding.DecodeString(run.Get("UserData"))
	if string(ud) != "token="+m.Token {
		t.Error("the agent token in user data is not the one the driver will use")
	}
	// Instance, volume and network interface each carry the project tag
	// and the tenant.
	enc := run.Encode()
	for _, rt := range []string{"instance", "volume", "network-interface"} {
		if !strings.Contains(enc, "ResourceType="+rt) {
			t.Errorf("no tags for %s", rt)
		}
	}
	for i := 1; i <= 3; i++ {
		found := map[string]string{}
		for j := 1; j <= 10; j++ {
			k := run.Get("TagSpecification." + string(rune('0'+i)) + ".Tag." + string(rune('0'+j)) + ".Key")
			if k != "" {
				found[k] = run.Get("TagSpecification." + string(rune('0'+i)) + ".Tag." + string(rune('0'+j)) + ".Value")
			}
		}
		if found["Project"] != "nulldevice" || found["nulldevice:tenant"] != "acct_a" || found[installationTag] != "inst-1" {
			t.Errorf("tag set %d: %v", i, found)
		}
	}
}

func TestReleaseAndSweep(t *testing.T) {
	api := &fakeAPI{fail: map[string]error{}}
	p := newTest(t, api)
	if err := p.Release(context.Background(), "i-0abc"); err != nil {
		t.Fatal(err)
	}
	if last := api.calls[len(api.calls)-1]; last.Get("Action") != "TerminateInstances" || last.Get("InstanceId.1") != "i-0abc" {
		t.Errorf("release call: %v", last)
	}
	api.fail["TerminateInstances"] = &awsapi.APIError{Code: "InvalidInstanceID.NotFound"}
	if err := p.Release(context.Background(), "i-gone"); err != nil {
		t.Errorf("releasing a machine that is gone must not fail: %v", err)
	}
	delete(api.fail, "TerminateInstances")
	n, err := p.Sweep(context.Background())
	if err != nil || n != 2 {
		t.Errorf("sweep: %d %v", n, err)
	}
	var describe url.Values
	for _, c := range api.calls {
		if c.Get("Action") == "DescribeInstances" {
			describe = c
		}
	}
	if describe.Get("Filter.1.Name") != "tag:"+installationTag || describe.Get("Filter.1.Value.1") != "inst-1" {
		t.Error("sweep must only look at this installation's instances")
	}
}

// TestLive launches one real instance and terminates it. It runs only
// when asked for, with the subnet and security group in the environment.
func TestLive(t *testing.T) {
	subnet, sg := os.Getenv("NULLDEVICE_TEST_SUBNET"), os.Getenv("NULLDEVICE_TEST_SG")
	if os.Getenv("NULLDEVICE_EC2_LIVE") != "1" || subnet == "" || sg == "" {
		t.Skip("set NULLDEVICE_EC2_LIVE=1, NULLDEVICE_TEST_SUBNET and NULLDEVICE_TEST_SG to launch a real instance")
	}
	ctx := context.Background()
	api := &awsapi.EC2{Region: "us-east-2", Creds: awsapi.FromEnv}
	p, err := New(Config{API: api, Installation: "live-test-" + randomHex(3), SubnetIDs: []string{subnet}, SecurityGroupID: sg,
		InstanceType: "t4g.nano",
		Tags:         map[string]string{"Project": "nulldevice", "Env": "dev", "Owner": "fleet"},
		UserData:     func(string, int, time.Duration) string { return "#!/bin/sh\nshutdown -h +10\n" },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Sweep(ctx) })
	m, err := p.Provision(ctx, driver.Spec{Tenant: "acct_live", TTL: time.Minute})
	if err != nil {
		t.Fatalf("launch refused: %v", err)
	}
	t.Logf("launched; agent address is private: %v", strings.HasPrefix(m.URL, "http://10."))
	ids, err := p.List(ctx)
	if err != nil || len(ids) != 1 {
		t.Errorf("list: %v %v", ids, err)
	}
	if err := p.Release(ctx, m.ID); err != nil {
		t.Fatalf("terminate refused: %v", err)
	}
	time.Sleep(5 * time.Second)
	if n, _ := p.Sweep(ctx); n != 0 {
		// shutting-down instances are no longer listed
		t.Logf("sweep found %d (still shutting down is acceptable)", n)
	}
}

func TestLinuxUserData(t *testing.T) {
	const sum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	ud := LinuxUserData(func() (string, error) { return "https://bucket.example.com/agent?sig=1", nil }, sum)
	s := ud(strings.Repeat("ab", 24), 7070, 10*time.Minute)
	for _, want := range []string{"shutdown -h +13", "https://bucket.example.com/agent?sig=1", sum + "  /opt/nulldevice/nulldevice", "sha256sum -c", "0.0.0.0:7070", strings.Repeat("ab", 24)} {
		if !strings.Contains(s, want) {
			t.Errorf("user data lacks %q", want)
		}
	}
	// Anything that is not a plain hex token or checksum never reaches
	// the script: it would be a way to inject commands.
	for _, bad := range []string{"tok'; rm -rf / #", ""} {
		if out := ud(bad, 7070, time.Minute); strings.Contains(out, "curl") {
			t.Errorf("a bad token %q produced a normal script", bad)
		}
	}
	if out := LinuxUserData(func() (string, error) { return "https://x", nil }, "not-a-checksum")(strings.Repeat("ab", 24), 7070, time.Minute); strings.Contains(out, "curl") {
		t.Error("a bad checksum produced a normal script")
	}
}

func TestWindowsUserData(t *testing.T) {
	const sum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	ud := WindowsUserData(func() (string, error) { return "https://bucket.example.com/agent.exe?sig=1", nil }, sum)
	s := ud(strings.Repeat("ab", 24), 7070, 10*time.Minute)
	for _, want := range []string{"<powershell>", "</powershell>", "shutdown /s /t 780", "https://bucket.example.com/agent.exe?sig=1", sum, "Get-FileHash", "7070", strings.Repeat("ab", 24)} {
		if !strings.Contains(s, want) {
			t.Errorf("user data lacks %q", want)
		}
	}
	if out := ud("tok'; Remove-Item C:\\ #", 7070, time.Minute); strings.Contains(out, "Invoke-WebRequest") {
		t.Error("a bad token produced a normal script")
	}
	if got := WindowsExtend(10 * time.Minute); len(got) == 0 || !strings.Contains(strings.Join(got, " "), "780") {
		t.Errorf("extend command: %v", got)
	}
}
