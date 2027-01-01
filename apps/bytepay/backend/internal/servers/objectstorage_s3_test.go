package servers

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type captureTransport struct{ req *http.Request }

func (c *captureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.req = r
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
}

func awsExampleClient(t *captureTransport) *S3Client {
	c := NewS3Client("https://examplebucket.s3.amazonaws.com", "AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", "us-east-1", &http.Client{Transport: t})
	c.now = func() time.Time { return time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC) }
	return c
}

func TestPresignMatchesAWSExample(t *testing.T) {
	c := awsExampleClient(&captureTransport{})
	got := c.Presign(http.MethodGet, "/test.txt", 86400, nil)
	if !strings.HasSuffix(got, "&X-Amz-Signature=aeeed9bbccd4d02ee5c0109b86d86835f995330da4c265957d157751f604d404") {
		t.Fatalf("presigned url %s", got)
	}
}

func TestHeaderSigningMatchesAWSExample(t *testing.T) {
	capture := &captureTransport{}
	c := awsExampleClient(capture)
	if _, err := c.send(t.Context(), http.MethodGet, "/test.txt", nil, nil, "", map[string]string{"range": "bytes=0-9"}, nil); err != nil {
		t.Fatal(err)
	}
	auth := capture.req.Header.Get("Authorization")
	want := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request, SignedHeaders=host;range;x-amz-content-sha256;x-amz-date, Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"
	if auth != want {
		t.Fatalf("authorization\n got %s\nwant %s", auth, want)
	}
}

func TestObjectPathEncodesSegments(t *testing.T) {
	c := NewS3Client("https://s3.example", "a", "b", "us-east-1", nil)
	if got := c.ObjectPath("bkt", "a b/ü+x~.txt"); got != "/bkt/a%20b/%C3%BC%2Bx~.txt" {
		t.Fatalf("got %s", got)
	}
}
