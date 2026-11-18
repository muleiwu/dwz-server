package controller

import (
	"bytes"
	"html/template"
	"os"
	"strings"
	"testing"
)

func TestInstallPageIncludesCommunityLicense(t *testing.T) {
	license, err := os.ReadFile("../../LICENSE")
	if err != nil {
		t.Fatal(err)
	}
	tpl := template.Must(template.ParseGlob("../../templates/*.html"))
	var page bytes.Buffer
	if err := tpl.ExecuteTemplate(&page, "install.html", installPageData{}); err != nil {
		t.Fatal(err)
	}
	for _, paragraph := range strings.Split(strings.TrimSpace(string(license)), "\n\n") {
		if !strings.Contains(page.String(), strings.Join(strings.Fields(paragraph), " ")) {
			t.Fatalf("installer is missing license text: %s", paragraph)
		}
	}
}

func TestInstallPageDataSupportsHeaderLogoURL(t *testing.T) {
	tpl := template.Must(template.New("header").Parse(`
{{define "icon_logo"}}default-logo{{end}}
{{define "header"}}
{{if .LogoURL}}<img src="{{.LogoURL}}" alt="">{{else}}{{template "icon_logo" .}}{{end}}
{{end}}
`))

	var buf bytes.Buffer
	err := tpl.ExecuteTemplate(&buf, "header", installPageData{
		SiteName: "DWZ",
		LogoURL:  "/uploads/branding/logo.png",
	})
	if err != nil {
		t.Fatalf("execute header template: %v", err)
	}

	got := buf.String()
	if !strings.Contains(got, `/uploads/branding/logo.png`) {
		t.Fatalf("expected rendered logo URL, got %q", got)
	}
}
