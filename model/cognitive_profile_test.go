package model_test

import (
	"strings"
	"testing"

	"github.com/webitel/storage/model"
)

func TestIsValidCloudRegion(t *testing.T) {
	tests := []struct {
		name   string
		region string
		want   bool
	}{
		{"simple", "eastus", true},
		{"with dashes", "us-east-1", true},
		{"digits only", "123", true},
		{"max length", strings.Repeat("a", 64), true},
		{"empty", "", false},
		{"too long", strings.Repeat("a", 65), false},
		{"uppercase", "EastUS", false},
		{"leading dash", "-eastus", false},
		{"trailing dash", "eastus-", false},
		{"double dash", "us--east", false},
		{"dot", "eastus.evil.com", false},
		{"slash", "eastus/path", false},
		{"at sign", "user@evil.com", false},
		{"space", "east us", false},
		{"underscore", "east_us", false},
		{"newline", "eastus\n", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := model.IsValidCloudRegion(tc.region); got != tc.want {
				t.Fatalf("IsValidCloudRegion(%q) = %v, want %v", tc.region, got, tc.want)
			}
		})
	}
}

func TestValidateGoogleServiceAccount(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		wantErr bool
	}{
		{"valid", `{"type":"service_account","token_uri":"https://oauth2.googleapis.com/token"}`, false},
		{"valid without token_uri", `{"type":"service_account"}`, false},
		{"foreign token_uri", `{"type":"service_account","token_uri":"https://evil.example.com/token"}`, true},
		{"authorized_user type", `{"type":"authorized_user"}`, true},
		{"external_account type", `{"type":"external_account","token_uri":"https://oauth2.googleapis.com/token"}`, true},
		{"missing type", `{"token_uri":"https://oauth2.googleapis.com/token"}`, true},
		{"json string", `"service_account"`, true},
		{"json array", `[]`, true},
		{"not json", `not json`, true},
		{"empty", ``, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := model.ValidateGoogleServiceAccount([]byte(tc.data))
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateGoogleServiceAccount(%s) error = %v, wantErr %v", tc.data, err, tc.wantErr)
			}
		})
	}
}

func TestCognitiveProfileIsValidDropsKeyLocation(t *testing.T) {
	profile := &model.CognitiveProfile{
		Provider: "Polly",
		Service:  model.CognitiveServiceTTS,
		Properties: model.StringInterface{
			model.CognitiveProfileKeyLocationField: "/etc/keys/aws.json",
			model.CognitiveProfileRegionField:      "us-east-1",
		},
	}

	if err := profile.IsValid(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := profile.Properties[model.CognitiveProfileKeyLocationField]; ok {
		t.Fatalf("key_location must be removed from properties")
	}
	if got := profile.Properties.GetString(model.CognitiveProfileRegionField); got != "us-east-1" {
		t.Fatalf("region = %q, want %q", got, "us-east-1")
	}
}
