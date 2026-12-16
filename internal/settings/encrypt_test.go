package settings

import "testing"

func TestSetEncryptOn(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "adds a line after format's where there is none",
			text: "format = 4\nowner = \"Lee\"\n",
			want: "format = 4\nencrypt = true\nowner = \"Lee\"\n",
		},
		{
			name: "adds it before a table, where it stays a setting",
			text: "format = 4\nowner = \"Lee\"\n\n[page_limits]\n\".ledger/now.md\" = 60\n",
			want: "format = 4\nencrypt = true\nowner = \"Lee\"\n\n[page_limits]\n\".ledger/now.md\" = 60\n",
		},
		{
			name: "adds it after a format line with no newline",
			text: "owner = \"Lee\"\nformat = 4",
			want: "owner = \"Lee\"\nformat = 4\nencrypt = true\n",
		},
		{
			name: "rewrites its line in place, keeping its comment",
			text: "format = 4\nowner = \"Lee\"\nencrypt = false   # off for now\n",
			want: "format = 4\nowner = \"Lee\"\nencrypt = true   # off for now\n",
		},
		{
			name: "leaves it on",
			text: "format = 4\nencrypt = true\nowner = \"Lee\"\n",
			want: "format = 4\nencrypt = true\nowner = \"Lee\"\n",
		},
		{
			name: "keeps every comment and setting as written",
			text: specExample,
			want: "format = 1                       # the record's format; migrate moves it on\nencrypt = true\n" +
				specExample[len("format = 1                       # the record's format; migrate moves it on\n"):],
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SetEncryptOn([]byte(tt.text))

			if err != nil || string(got) != tt.want {
				t.Errorf("SetEncryptOn(%q) = %q, %v; want %q", tt.text, got, err, tt.want)
			}
		})
	}
}

func TestSetEncryptOnRefusesTextWithNoOneFormatLineToAddItAfter(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{"no format", "owner = \"Lee\"\n"},
		{"format given twice", "format = 1\nformat = 1\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := SetEncryptOn([]byte(tt.text)); err == nil {
				t.Errorf("SetEncryptOn(%q) = %q, want refused", tt.text, got)
			}
		})
	}
}

func TestSetEncryptOff(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "rewrites its line in place, keeping its comment",
			text: "format = 4\nencrypt = true   # on since December\nowner = \"Lee\"\n",
			want: "format = 4\nencrypt = false   # on since December\nowner = \"Lee\"\n",
		},
		{
			name: "rewrites a last line with no newline",
			text: "format = 4\nowner = \"Lee\"\nencrypt = true",
			want: "format = 4\nowner = \"Lee\"\nencrypt = false",
		},
		{
			name: "leaves it off",
			text: "format = 4\nencrypt = false\n",
			want: "format = 4\nencrypt = false\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SetEncryptOff([]byte(tt.text))

			if err != nil || string(got) != tt.want {
				t.Errorf("SetEncryptOff(%q) = %q, %v; want %q", tt.text, got, err, tt.want)
			}
		})
	}
}

func TestSetEncryptOffRefusesTextWithNoOneLineSettingIt(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{"no encrypt", "format = 4\nowner = \"Lee\"\n"},
		{"encrypt given twice", "format = 4\nencrypt = true\nencrypt = true\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := SetEncryptOff([]byte(tt.text)); err == nil {
				t.Errorf("SetEncryptOff(%q) = %q, want refused", tt.text, got)
			}
		})
	}
}

func TestEncryptOf(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		on, set  bool
		parseErr bool
	}{
		{name: "on", text: "format = 4\nencrypt = true\n", on: true, set: true},
		{name: "off", text: "format = 4\nencrypt = false\n", set: true},
		{name: "not set", text: "format = 4\n"},
		{name: "set in a table, not alone", text: "format = 4\n[pages]\nencrypt = true\n"},
		{name: "text that doesn't parse", text: "format = 4\nencrypt = true\nencrypt = true\n", parseErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			on, set, err := EncryptOf([]byte(tt.text))

			if on != tt.on || set != tt.set || (err != nil) != tt.parseErr {
				t.Errorf("EncryptOf(%q) = %t, %t, %v; want %t, %t, and an error %t", tt.text, on, set, err, tt.on, tt.set, tt.parseErr)
			}
		})
	}
}
