package config

import "testing"

func TestCacheKeyPrefixIncludesEnvironment(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		want string
	}{
		{"no environment keeps project prefix", Config{Project: "demo"}, "demo:cache:"},
		{"production is scoped", Config{Project: "demo", Environment: "production"}, "demo:production:cache:"},
		{"qa is scoped", Config{Project: "demo", Environment: "qa"}, "demo:qa:cache:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cfg.CacheKeyPrefix(); got != tt.want {
				t.Fatalf("CacheKeyPrefix() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEnvironmentsNeverShareCachePrefix(t *testing.T) {
	prod := Config{Project: "demo", Environment: "production"}
	qa := Config{Project: "demo", Environment: "qa"}
	if prod.CacheKeyPrefix() == qa.CacheKeyPrefix() {
		t.Fatalf("production and qa share %q", prod.CacheKeyPrefix())
	}
}

func TestAssetBaseURL(t *testing.T) {
	tests := []struct {
		name, adapter, publicURL, prefix, want string
	}{
		{"local storage", "local", "https://cdn.test", "prod", "/storage/uploads"},
		{"s3 without a public URL", "s3", " ", "prod", "/storage/uploads"},
		{"no prefix", "s3", "https://cdn.test/assets/", "", "https://cdn.test/assets"},
		{"prefix is added", "s3", "https://cdn.test", "prod", "https://cdn.test/prod"},
		{"slashes around the prefix", "s3", "https://cdn.test/", "/prod/", "https://cdn.test/prod"},
		{"nested prefix", "s3", "https://cdn.test", "aldu/prod", "https://cdn.test/aldu/prod"},
		{"public URL already has it", "s3", "https://cdn.test/prod/", "prod", "https://cdn.test/prod"},
		{"a longer folder is not the prefix", "s3", "https://cdn.test/preprod", "prod", "https://cdn.test/preprod/prod"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Config{StorageAdapter: tt.adapter, S3PublicURL: tt.publicURL, S3Prefix: tt.prefix}
			if got := c.AssetBaseURL(); got != tt.want {
				t.Fatalf("AssetBaseURL() = %q, want %q", got, tt.want)
			}
		})
	}
}
