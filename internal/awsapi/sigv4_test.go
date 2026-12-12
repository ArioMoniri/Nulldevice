package awsapi

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// The worked example from AWS's Signature Version 4 documentation.
func TestSignatureMatchesTheDocumentedExample(t *testing.T) {
	req, _ := http.NewRequest("GET", "https://iam.amazonaws.com/?Action=ListUsers&Version=2010-05-08", nil)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	c := Credentials{AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY"}
	Sign(req, nil, c, "us-east-1", "iam", time.Date(2015, 8, 30, 12, 36, 0, 0, time.UTC))
	got := req.Header.Get("Authorization")
	want := "Signature=5d672d79c15b13162d9279b0855cfba6789a8edb4c82c400e06b5924a6f2b5d7"
	if !strings.HasSuffix(got, want) {
		t.Errorf("authorization header\n got %s\nwant ...%s", got, want)
	}
	if !strings.Contains(got, "Credential=AKIDEXAMPLE/20150830/us-east-1/iam/aws4_request") || !strings.Contains(got, "SignedHeaders=content-type;host;x-amz-date") {
		t.Errorf("scope or signed headers wrong: %s", got)
	}
}

func TestSessionTokenIsSent(t *testing.T) {
	req, _ := http.NewRequest("POST", "https://ec2.us-east-2.amazonaws.com/", strings.NewReader("Action=X"))
	Sign(req, []byte("Action=X"), Credentials{AccessKeyID: "a", SecretAccessKey: "b", SessionToken: "tok"}, "us-east-2", "ec2", time.Now())
	if req.Header.Get("X-Amz-Security-Token") != "tok" || !strings.Contains(req.Header.Get("Authorization"), "x-amz-security-token") {
		t.Error("the session token must be sent and signed")
	}
}
