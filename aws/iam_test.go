package aws

import "testing"

func TestOidcProviderArn(t *testing.T) {
	cases := map[string]string{
		"https://token.actions.githubusercontent.com":     "arn:aws:iam::123456789012:oidc-provider/token.actions.githubusercontent.com",
		"https://oidc.eks.eu-west-1.amazonaws.com/id/ABC": "arn:aws:iam::123456789012:oidc-provider/oidc.eks.eu-west-1.amazonaws.com/id/ABC",
		"token.example.com":                               "arn:aws:iam::123456789012:oidc-provider/token.example.com",
	}
	for input, want := range cases {
		if got := oidcProviderArn("123456789012", input); got != want {
			t.Errorf("oidcProviderArn(%q) = %q, want %q", input, got, want)
		}
	}
}
