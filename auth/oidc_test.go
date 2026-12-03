package auth

import "testing"

// isMicrosoftIssuer decides whether the profile photo is fetched from Microsoft Graph
// with the user's access token. It must match on the parsed host only.
func TestIsMicrosoftIssuer(t *testing.T) {
	tests := []struct {
		name   string
		issuer string
		want   bool
	}{
		// Real Microsoft issuers, across clouds.
		{"entra v2", "https://login.microsoftonline.com/9188040d-6c67-4c5b-b112-36a304b66dad/v2.0", true},
		{"entra v1", "https://sts.windows.net/9188040d-6c67-4c5b-b112-36a304b66dad/", true},
		{"us government", "https://login.microsoftonline.us/tenant-id/v2.0", true},
		{"china 21vianet", "https://login.partner.microsoftonline.cn/tenant-id/v2.0", true},
		{"germany legacy", "https://login.microsoftonline.de/tenant-id/v2.0", true},
		{"uppercase host", "https://LOGIN.MICROSOFTONLINE.COM/tenant-id/v2.0", true},

		// Non-Microsoft issuers.
		{"google", "https://accounts.google.com", false},
		{"keycloak", "https://auth.example.com/realms/main", false},
		{"empty", "", false},

		// A substring check would match all of these and send the user's access
		// token to an attacker-chosen host.
		{"microsoft in path", "https://evil.example.com/microsoft/v2.0", false},
		{"microsoft in domain", "https://microsoft.evil.example.com/v2.0", false},
		{"lookalike domain", "https://login.microsoftonline.com.evil.example.com/v2.0", false},
		{"microsoft in query", "https://evil.example.com/oidc?idp=microsoft", false},
		{"host as subdomain of real host", "https://evil.login.microsoftonline.com.co/v2.0", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isMicrosoftIssuer(tt.issuer); got != tt.want {
				t.Errorf("isMicrosoftIssuer(%q) = %v, want %v", tt.issuer, got, tt.want)
			}
		})
	}
}

// ID token signatures are always checked, whatever the issuer is called.
func TestVerifierConfigChecksSignatures(t *testing.T) {
	for _, issuer := range []string{"https://login.example.org", "https://login.microsoftonline.com/tenant/v2.0"} {
		c := verifierConfig("client", issuer)
		if c.InsecureSkipSignatureCheck {
			t.Errorf("%s: signature check skipped", issuer)
		}
		if c.ClientID != "client" {
			t.Errorf("%s: client id = %q", issuer, c.ClientID)
		}
	}
}
