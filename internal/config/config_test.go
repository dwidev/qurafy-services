package config

import (
	"testing"
	"time"
)

func TestValidateReminderWindow(t *testing.T) {
	cases := []struct {
		name    string
		tick    time.Duration
		catchUp time.Duration
		wantErr bool
	}{
		{name: "a window larger than the tick passes", tick: 5 * time.Minute, catchUp: 2 * time.Hour},
		{name: "a window equal to the tick passes", tick: 5 * time.Minute, catchUp: 5 * time.Minute},
		{name: "a window smaller than the tick is rejected", tick: 5 * time.Minute, catchUp: time.Minute, wantErr: true},
		{name: "an unparsed tick is not judged", tick: 0, catchUp: time.Minute},
		{name: "an unparsed window is not judged", tick: 5 * time.Minute, catchUp: 0},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := validateReminderWindow(testCase.tick, testCase.catchUp)

			if testCase.wantErr && err == nil {
				t.Fatal("expected an error")
			}

			if !testCase.wantErr && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
		})
	}
}

func TestValidateIAPSecrets(t *testing.T) {
	secrets := map[string]string{
		"play_store": "play-secret",
		"app_store":  "",
	}

	cases := []struct {
		name     string
		required []string
		wantErr  bool
	}{
		{name: "no required providers is the not-yet-connected state", required: nil},
		{name: "a required provider with a secret passes", required: []string{"play_store"}},
		{name: "a required provider with a blank secret is rejected", required: []string{"app_store"}, wantErr: true},
		{name: "an unknown provider name is rejected", required: []string{"epic_games"}, wantErr: true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := validateIAPSecrets(testCase.required, true, secrets)

			if testCase.wantErr && err == nil {
				t.Fatal("expected an error")
			}

			if !testCase.wantErr && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
		})
	}
}

func TestValidateIAPSecrets_HMACDisabledSkipsSecret(t *testing.T) {
	// With OIDC/store-signed notifications there is no shared secret to demand.
	if err := validateIAPSecrets([]string{"play_store"}, false, map[string]string{}); err != nil {
		t.Fatalf("expected no secret requirement when HMAC is off, got %v", err)
	}

	if err := validateIAPSecrets([]string{"play_store"}, true, map[string]string{}); err == nil {
		t.Fatal("expected the HMAC secret to be required when HMAC is on")
	}
}

func TestOptionalList(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  int
	}{
		{name: "unset yields nil", value: "", want: 0},
		{name: "a single value yields one", value: "play_store", want: 1},
		{name: "whitespace and blanks are dropped", value: " play_store , , app_store ", want: 2},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv("IAP_REQUIRED_PROVIDERS", testCase.value)

			got := optionalList("IAP_REQUIRED_PROVIDERS")
			if len(got) != testCase.want {
				t.Fatalf("expected %d values, got %d (%v)", testCase.want, len(got), got)
			}
		})
	}
}

func TestValidateIAPCredentials(t *testing.T) {
	full := iapCredentials{
		playPackageName:          "com.qurafy.app",
		playServiceAccountJSON:   "{}",
		playPubSubAudience:       "https://example.com/webhook",
		playPubSubServiceAccount: "push@example.iam.gserviceaccount.com",
		appleBundleID:            "com.qurafy.app",
		appleIssuerID:            "issuer",
		appleKeyID:               "key",
		applePrivateKey:          "-----BEGIN PRIVATE KEY-----",
	}

	cases := []struct {
		name     string
		required []string
		creds    iapCredentials
		wantErr  bool
	}{
		{name: "no required providers", required: nil, creds: iapCredentials{}},
		{name: "play with full credentials", required: []string{"play_store"}, creds: full},
		{name: "apple with full credentials", required: []string{"app_store"}, creds: full},
		{
			name:     "play missing service account",
			required: []string{"play_store"},
			creds:    iapCredentials{playPackageName: "com.qurafy.app"},
			wantErr:  true,
		},
		{
			name:     "play missing pubsub audience",
			required: []string{"play_store"},
			creds: iapCredentials{
				playPackageName:          "com.qurafy.app",
				playServiceAccountJSON:   "{}",
				playPubSubServiceAccount: "push@example.iam.gserviceaccount.com",
			},
			wantErr: true,
		},
		{
			name:     "play missing pubsub service account",
			required: []string{"play_store"},
			creds: iapCredentials{
				playPackageName:        "com.qurafy.app",
				playServiceAccountJSON: "{}",
				playPubSubAudience:     "https://example.com/webhook",
			},
			wantErr: true,
		},
		{
			name:     "apple missing private key",
			required: []string{"app_store"},
			creds:    iapCredentials{appleBundleID: "x", appleIssuerID: "y", appleKeyID: "z"},
			wantErr:  true,
		},
		{name: "unknown provider", required: []string{"epic"}, creds: full, wantErr: true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := validateIAPCredentials(testCase.required, testCase.creds)

			if testCase.wantErr && err == nil {
				t.Fatal("expected an error")
			}

			if !testCase.wantErr && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
		})
	}
}

func TestValidateNoHMACInProduction(t *testing.T) {
	cases := []struct {
		name       string
		allowHMAC  bool
		appVersion string
		wantErr    bool
	}{
		{name: "HMAC off is always fine", allowHMAC: false, appVersion: "1.0.0"},
		{name: "HMAC on in a dev build is allowed", allowHMAC: true, appVersion: "dev"},
		{name: "HMAC on in a local build is allowed", allowHMAC: true, appVersion: "local-1"},
		{name: "HMAC on in production is refused", allowHMAC: true, appVersion: "1.2.3", wantErr: true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := validateNoHMACInProduction(testCase.allowHMAC, testCase.appVersion)

			if testCase.wantErr && err == nil {
				t.Fatal("expected an error")
			}

			if !testCase.wantErr && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
		})
	}
}

func TestValidateQuranEndpoints(t *testing.T) {
	cases := []struct {
		name    string
		baseURL string
		authURL string
		wantErr bool
	}{
		{
			name:    "production base with production auth passes",
			baseURL: "https://apis.quran.foundation/content/api/v4",
			authURL: "https://oauth2.quran.foundation",
		},
		{
			name:    "prelive base with prelive auth passes",
			baseURL: "https://apis-prelive.quran.foundation/content/api/v4",
			authURL: "https://prelive-oauth2.quran.foundation",
		},
		{
			name:    "production base with prelive auth is rejected",
			baseURL: "https://apis.quran.foundation/content/api/v4",
			authURL: "https://prelive-oauth2.quran.foundation",
			wantErr: true,
		},
		{
			name:    "prelive base with production auth is rejected",
			baseURL: "https://apis-prelive.quran.foundation/content/api/v4",
			authURL: "https://oauth2.quran.foundation",
			wantErr: true,
		},
		{
			name:    "base URL without the content path is rejected",
			baseURL: "https://apis.quran.foundation",
			authURL: "https://oauth2.quran.foundation",
			wantErr: true,
		},
		{
			name:    "an unknown base host is rejected",
			baseURL: "https://api.quran.com/content/api/v4",
			authURL: "https://oauth2.quran.foundation",
			wantErr: true,
		},
		{
			name:    "an unknown auth host is rejected",
			baseURL: "https://apis.quran.foundation/content/api/v4",
			authURL: "https://example.com",
			wantErr: true,
		},
		{
			name:    "unparsed values are left to the required-env check",
			baseURL: "",
			authURL: "",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := validateQuranEndpoints(testCase.baseURL, testCase.authURL)

			if testCase.wantErr && err == nil {
				t.Fatal("expected an error")
			}

			if !testCase.wantErr && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
		})
	}
}

func TestQuranEnvironment(t *testing.T) {
	cases := []struct {
		host string
		want string
		ok   bool
	}{
		{host: "apis.quran.foundation", want: "production", ok: true},
		{host: "oauth2.quran.foundation", want: "production", ok: true},
		{host: "apis-prelive.quran.foundation", want: "prelive", ok: true},
		{host: "prelive-oauth2.quran.foundation", want: "prelive", ok: true},
		{host: "api.quran.com", ok: false},
		{host: "quran.foundation", ok: false},
	}

	for _, testCase := range cases {
		t.Run(testCase.host, func(t *testing.T) {
			got, ok := quranEnvironment(testCase.host)

			if ok != testCase.ok {
				t.Fatalf("ok = %v, want %v", ok, testCase.ok)
			}

			if ok && got != testCase.want {
				t.Fatalf("environment = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestValidateAuthSecrets_RejectsWeakAndPlaceholder(t *testing.T) {
	strongJWT := "0123456789abcdef0123456789abcdef0123456789abcdef"
	strongBasic := "abcdef0123456789abcdef"

	cases := []struct {
		name    string
		appEnv  string
		jwt     string
		basic   string
		wantErr bool
	}{
		{name: "strong production secrets pass", appEnv: "production", jwt: strongJWT, basic: strongBasic},
		{name: "dev bypasses weak local example", appEnv: "dev", jwt: "local-development-secret-change-me", basic: "secret_secret"},
		{name: "non-dev weak jwt rejected", appEnv: "uat", jwt: "short", basic: strongBasic, wantErr: true},
		{name: "placeholder jwt rejected", appEnv: "production", jwt: "ISI_HASIL_OPENSSL_RAND_HEX_32_xxxxxxxxxxxxxxxx", basic: strongBasic, wantErr: true},
		{name: "weak basic password rejected", appEnv: "production", jwt: strongJWT, basic: "short", wantErr: true},
		{name: "placeholder basic password rejected", appEnv: "production", jwt: strongJWT, basic: "ISI_PASSWORD_BASIC_AUTH", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateAuthSecrets(tc.appEnv, tc.jwt, tc.basic)
			if tc.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestParseTrustedProxies(t *testing.T) {
	proxies, err := parseTrustedProxies("127.0.0.1/32, 172.16.0.0/12")
	if err != nil || len(proxies) != 2 {
		t.Fatalf("parse valid = %v err=%v", proxies, err)
	}
	if _, err := parseTrustedProxies("not-a-cidr"); err == nil {
		t.Fatal("expected invalid CIDR error")
	}
	if _, err := parseTrustedProxies(" , "); err == nil {
		t.Fatal("expected empty list error")
	}
}
