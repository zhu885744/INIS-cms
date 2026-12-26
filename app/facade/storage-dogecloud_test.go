package facade

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"io"
	"net/http"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go/middleware"
)

func TestDogeCloudDeleteObjectsSendsContentMD5(t *testing.T) {
	var gotMD5 string
	var gotBody []byte
	client := s3.New(s3.Options{
		Region:       "automatic",
		BaseEndpoint: aws.String("https://example.com"),
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: "ak", SecretAccessKey: "sk"}, nil
		}),
		HTTPClient: middlewareHTTPClientFunc(func(req *http.Request) (*http.Response, error) {
			gotMD5 = req.Header.Get("Content-MD5")
			gotBody, _ = io.ReadAll(req.Body)
			return &http.Response{
				StatusCode: 200,
				Header:     http.Header{},
				Body:       io.NopCloser(bytes.NewReader([]byte(`<DeleteResult></DeleteResult>`))),
			}, nil
		}),
		APIOptions: []func(*middleware.Stack) error{dogeCloudContentMD5Middleware},
	})

	_, err := client.DeleteObjects(context.Background(), &s3.DeleteObjectsInput{
		Bucket: aws.String("bucket"),
		Delete: &types.Delete{Objects: []types.ObjectIdentifier{{Key: aws.String("a/b.jpg")}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum(gotBody)
	want := base64.StdEncoding.EncodeToString(sum[:])
	if gotMD5 != want {
		t.Fatalf("Content-MD5 = %q, want %q (body %q)", gotMD5, want, string(gotBody))
	}
}

type middlewareHTTPClientFunc func(*http.Request) (*http.Response, error)

func (fn middlewareHTTPClientFunc) Do(req *http.Request) (*http.Response, error) { return fn(req) }
