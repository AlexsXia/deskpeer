package server

import "testing"

func TestIsDisposableEmail(t *testing.T) {
	tests := []struct {
		email string
		want  bool
	}{
		{email: "user@mailinator.com", want: true},
		{email: "USER@MAILINATOR.COM", want: true},
		{email: "user@deep.sub.mailinator.com", want: true},
		{email: "user@yopmail.com", want: true},
		{email: "user@mail.tm", want: true},
		{email: "user@sharklasers.com", want: true},
		{email: "user@gmail.com", want: false},
		{email: "user@company.example", want: false},
		{email: "user@notmailinator.com", want: false},
		{email: "user@mailinator.com.evil.example", want: false},
		{email: "not-an-email", want: false},
		{email: "", want: false},
	}
	for _, test := range tests {
		if got := isDisposableEmail(test.email); got != test.want {
			t.Errorf("isDisposableEmail(%q) = %t, want %t", test.email, got, test.want)
		}
	}
}

func TestParseDisposableEmailDomains(t *testing.T) {
	domains := parseDisposableEmailDomains("# comment\nMailinator.COM\nfoo.test.\n\n")
	if _, ok := domains["mailinator.com"]; !ok {
		t.Fatal("mixed-case domain was not normalized")
	}
	if _, ok := domains["foo.test"]; !ok {
		t.Fatal("trailing dot was not removed")
	}
	if _, ok := domains["# comment"]; ok {
		t.Fatal("comment was parsed as a domain")
	}
}
