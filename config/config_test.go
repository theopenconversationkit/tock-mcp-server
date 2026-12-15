package config

import "testing"

func TestTockConfig_ResolveUserID(t *testing.T) {
	tests := []struct {
		name         string
		userID       string
		prefixUserID string
		conversation string
		want         string
	}{
		{
			name:         "prefix_user_id takes precedence",
			userID:       "legacy",
			prefixUserID: "prefixed",
			conversation: "abc123",
			want:         "prefixed-abc123",
		},
		{
			name:         "user_id used as prefix for backward compatibility",
			userID:       "legacy",
			prefixUserID: "",
			conversation: "abc123",
			want:         "legacy-abc123",
		},
		{
			name:         "empty prefix returns conversation id only",
			userID:       "",
			prefixUserID: "",
			conversation: "abc123",
			want:         "abc123",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := TockConfig{UserID: tt.userID, PrefixUserID: tt.prefixUserID}
			if got := cfg.ResolveUserID(tt.conversation); got != tt.want {
				t.Fatalf("ResolveUserID() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoad_NormalizesExtraHeaderKeysWithViper(t *testing.T) {
	cfg, err := Load("../config.yaml")
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.Tock.ExtraHeaders == nil {
		t.Fatalf("ExtraHeaders is nil")
	}

	if _, ok := cfg.Tock.ExtraHeaders["x-toki-origin"]; !ok {
		t.Fatalf("expected key x-toki-origin in ExtraHeaders, got: %#v", cfg.Tock.ExtraHeaders)
	}

	if _, ok := cfg.Tock.ExtraHeaders["x-toki-filter"]; !ok {
		t.Fatalf("expected key x-toki-filter in ExtraHeaders, got: %#v", cfg.Tock.ExtraHeaders)
	}
}
