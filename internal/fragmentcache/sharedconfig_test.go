package fragmentcache

import (
	"testing"
	"time"
)

func TestSharedConfigNormalize(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   SharedOptions
		want SharedOptions
	}{
		{"local", SharedOptions{}, SharedOptions{ReadTimeout: DefaultSharedReadTimeout}},
		{"read only", SharedOptions{ReadBase: "https://CDN.example.com:443/project/./views///"}, SharedOptions{ReadBase: "https://cdn.example.com/project/views/", ReadTimeout: DefaultSharedReadTimeout}},
		{"upload only", SharedOptions{UploadBucket: "test-prepared-views", UploadPrefix: "project/views/", UploadRegion: "us-west-2"}, SharedOptions{UploadBucket: "test-prepared-views", UploadPrefix: "project/views", UploadRegion: "us-west-2", ReadTimeout: DefaultSharedReadTimeout}},
		{"independent", SharedOptions{ReadBase: "https://cdn.example.com/read/", UploadBucket: "unrelated-writes", UploadPrefix: "write", ReadTimeout: time.Second}, SharedOptions{ReadBase: "https://cdn.example.com/read/", UploadBucket: "unrelated-writes", UploadPrefix: "write", ReadTimeout: time.Second}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeSharedOptions(tc.in)
			if err != nil || got != tc.want {
				t.Fatalf("got %#v, %v; want %#v", got, err, tc.want)
			}
			again, err := NormalizeSharedOptions(got)
			if err != nil || again != got {
				t.Fatalf("not idempotent: %#v, %v", again, err)
			}
		})
	}
}

func TestSharedConfigInvalid(t *testing.T) {
	for _, base := range []string{"http://cdn.example.com/project", "https://user:secret@cdn.example.com/", "https://cdn.example.com/?token=secret", "https://cdn.example.com/?", "https://cdn.example.com/#", "https://cdn.example.com/#private", "https:///project", "https://localhost/project", "https://127.0.0.1/", "https://[::1]/", "https://10.0.0.1/", "https://cdn.example.com/a%5Cb"} {
		if _, err := NormalizeSharedOptions(SharedOptions{ReadBase: base}); err == nil {
			t.Errorf("accepted read base %q", base)
		}
	}
	for _, prefix := range []string{"/absolute", "../parent", "a/../b", "./local", "a//b", "a\\b", "a/%2e%2e", "a?query", "/", "a\nb"} {
		if _, err := NormalizeSharedOptions(SharedOptions{UploadBucket: "test-bucket", UploadPrefix: prefix}); err == nil {
			t.Errorf("accepted prefix %q", prefix)
		}
	}
	for _, value := range []SharedOptions{{UploadPrefix: "orphan"}, {UploadRegion: "us-west-2"}, {UploadBucket: "bucket/path"}, {UploadBucket: " "}, {UploadBucket: "127.0.0.1"}, {UploadBucket: "test-bucket", UploadRegion: "us west 2"}, {ReadTimeout: -time.Millisecond}} {
		if _, err := NormalizeSharedOptions(value); err == nil {
			t.Errorf("accepted %#v", value)
		}
	}
}
