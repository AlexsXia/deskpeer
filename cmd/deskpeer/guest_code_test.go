package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestGuestCodeGrouping(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "plain digits", in: "123456789", want: "123 456 789"},
		{name: "paste spaces", in: "123 456 789", want: "123 456 789"},
		{name: "paste hyphens", in: "123-456-789", want: "123 456 789"},
		{name: "partial first group", in: "12", want: "12"},
		{name: "partial second group", in: "1234", want: "123 4"},
		{name: "extra digits ignored", in: "1234567890", want: "123 456 789"},
		{name: "non digits ignored", in: "abc123 456 789xyz", want: "123 456 789"},
		{name: "empty", in: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatGuestCodeInput(tt.in); got != tt.want {
				t.Fatalf("formatGuestCodeInput(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
	if got := guestCodeDigits("123-456-7890"); got != "123456789" {
		t.Fatalf("guestCodeDigits() = %q", got)
	}
	if got := formatRemoteCode("123456789"); got != "123 456 789" {
		t.Fatalf("formatRemoteCode() = %q", got)
	}
}

func TestGuestCodeInputWithCaret(t *testing.T) {
	tests := []struct {
		raw       string
		caret     int
		want      string
		wantCaret int
	}{
		{"1234", 4, "123 4", 5},
		{"1234567", 7, "123 456 7", 9},
		{"123-456", 7, "123 456", 7},
		{"abc", 3, "", 0},
	}
	for _, tt := range tests {
		got, caret := formatGuestCodeInputWithCaret(tt.raw, tt.caret)
		if got != tt.want || caret != tt.wantCaret {
			t.Errorf("formatGuestCodeInputWithCaret(%q, %d) = %q, %d; want %q, %d", tt.raw, tt.caret, got, caret, tt.want, tt.wantCaret)
		}
	}
}

func TestGuestCodeInputKeepsCaretWhileTyping(t *testing.T) {
	value := ""
	selection := textInputSelection{}
	tt := ui.NewTester(func(c *ui.Context) {
		textInputField(c, palette{}, &value, textInputOptions{
			MaxLength: 11,
			Format:    formatGuestCodeInputWithCaret,
			Selection: &selection,
			AutoFocus: true,
		})
	}, 320, 80)
	if active, _ := tt.TextInputActive(); !active {
		t.Fatal("remote code input did not take focus")
	}
	want := []string{"1", "12", "123", "123 4", "123 45", "123 456", "123 456 7", "123 456 78", "123 456 789"}
	for i, digit := range "123456789" {
		tt.Type(string(digit))
		tt.Frame()
		if value != want[i] {
			t.Fatalf("after typing %d digits: %q, want %q", i+1, value, want[i])
		}
	}
}
