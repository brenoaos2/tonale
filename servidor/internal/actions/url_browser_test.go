package actions

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func browserCatalog() *AppCatalog {
	return NewAppCatalog(func() []AppEntry {
		return []AppEntry{
			{ID: "app:1", Name: "Chrome do trabalho", Argv: []string{`C:\x\chrome.exe`, "--profile-directory=1"}},
			{ID: "app:2", Name: "Google Chrome", Argv: []string{`C:\x\chrome.exe`}},
			{ID: "app:3", Name: "Firefox", Argv: []string{"/usr/bin/firefox"}},
			{ID: "app:4", Name: "Bloco de Notas", Argv: []string{`C:\x\notepad.exe`}},
		}
	}, time.Hour)
}

func TestCatalogListsBrowsersApartFromApps(t *testing.T) {
	var got []string
	for _, it := range browserCatalog().Items() {
		if it.Kind == KindBrowser {
			got = append(got, it.Item+" "+it.Label)
		}
	}
	want := []string{"browser:chrome Google Chrome", "browser:firefox Firefox"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestURLOpensInTheChosenBrowser(t *testing.T) {
	r := &fakeRunner{}
	x := URLExecutor{Runner: r, GOOS: "linux", Browsers: browserCatalog()}
	a := Action{Params: map[string]string{paramURL: "https://x.com", paramBrowser: "firefox"}}
	if err := x.Run(context.Background(), a, nil, false); err != nil {
		t.Fatal(err)
	}
	if want := []string{"/usr/bin/firefox", "https://x.com"}; !reflect.DeepEqual(r.starts[0].argv, want) {
		t.Fatalf("argv = %v", r.starts[0].argv)
	}
	a.Params[paramBrowser] = "opera"
	if err := x.Run(context.Background(), a, nil, false); err == nil {
		t.Fatal("navegador ausente deveria falhar")
	}
}

func TestFaviconPrefersTouchIconAndRejectsHTML(t *testing.T) {
	ico := []byte("\x00\x00\x01\x00\x01\x000000")
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		switch {
		case r.URL.Path == "/favicon.ico":
			w.Write(ico)
		case r.Host != "" && r.URL.Path == "/apple-touch-icon.png":
			w.Write([]byte("<html>não achei</html>"))
		}
	}))
	defer srv.Close()
	f := &Favicons{}
	for range 2 {
		if got := f.Get(srv.URL + "/pagina?q=1"); !reflect.DeepEqual(got, ico) {
			t.Fatalf("got %q", got)
		}
	}
	if hits != 2 {
		t.Fatalf("deveria usar o cache: %d pedidos", hits)
	}
	if fetchImage(srv.URL+"/nada") != nil || f.Get("::") != nil {
		t.Fatal("resposta vazia e URL ruim não são imagem")
	}
}
