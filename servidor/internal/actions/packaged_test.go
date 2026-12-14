package actions

import (
	"context"
	"reflect"
	"testing"
)

const spotifyID = "SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify"

func TestMergeAppsKeepsShortcutOverPackaged(t *testing.T) {
	got := mergeApps(
		[]AppEntry{{ID: "app:1", Name: "Chrome"}},
		[]AppEntry{packagedEntry("chrome", "x!y"), packagedEntry("Spotify", spotifyID)},
	)
	if len(got) != 2 || got[1].AUMID != spotifyID {
		t.Fatalf("got %+v", got)
	}
	if isPackagedID("Chrome") || isPackagedID("!x") || !isPackagedID(spotifyID) {
		t.Fatal("isPackagedID")
	}
}

func TestPackagedAppMatchesByIdentityAndLaunches(t *testing.T) {
	e := packagedEntry("Spotify", spotifyID)
	procs := []Proc{
		{PID: 10, Name: "Spotify.exe", AUMID: spotifyID},
		{PID: 11, Name: "Spotify.exe", AUMID: spotifyID},
		{PID: 12, Name: "spotify.exe", AUMID: "outro!app"},
	}
	if got := procNamesOf(procs, e); !reflect.DeepEqual(got, []string{"spotify"}) {
		t.Fatalf("nomes = %v", got)
	}
	var opened []string
	x := &AppExecutor{
		Index:    fakeIndex{e.ID: e},
		Procs:    fakeProcs{},
		Packaged: func(aumid string) error { opened = append(opened, aumid); return nil },
	}
	if err := x.Run(context.Background(), Action{Kind: KindApp, Item: e.ID}, nil, false); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(opened, []string{spotifyID}) {
		t.Fatalf("opened = %v", opened)
	}
}
