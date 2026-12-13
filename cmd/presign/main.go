// Command presign prints a time-limited S3 link. It is a helper for the
// test scripts, so they need no tools beyond Go and the AWS CLI.
//
//	presign GET|PUT bucket key region seconds
//
// Credentials come from the usual AWS_* environment variables.
package main

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/ArioMoniri/Nulldevice/internal/awsapi"
)

func main() {
	if len(os.Args) != 6 || (os.Args[1] != "GET" && os.Args[1] != "PUT") {
		fmt.Fprintln(os.Stderr, "usage: presign GET|PUT bucket key region seconds")
		os.Exit(2)
	}
	secs, err := strconv.Atoi(os.Args[5])
	if err != nil || secs < 1 || secs > 3600 {
		fmt.Fprintln(os.Stderr, "seconds must be between 1 and 3600")
		os.Exit(2)
	}
	creds, err := awsapi.FromEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	region := os.Args[4]
	fmt.Println(awsapi.PresignS3(os.Args[1], os.Args[2], os.Args[3], creds, region, time.Duration(secs)*time.Second, time.Now(), "s3."+region+".amazonaws.com"))
}
